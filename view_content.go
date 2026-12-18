package openui

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/netimage"
)

// contentViews draws text and media.
var contentViews = map[string]renderer{
	"TextContent":      {view: renderTextContent},
	"CardHeader":       {view: renderCardHeader},
	"MarkDownRenderer": {view: renderMarkdown},
	"Callout":          {view: renderCallout, project: projectCallout},
	"Image":            {view: renderImage},
	"CodeBlock":        {view: renderCodeBlock},
}

// renderTextContent shows plain text: the model's markup is never parsed.
func renderTextContent(c *ui.Context, p Props) {
	t := c.Theme()
	text := p.place(ui.Text(c.Key(p.Key()), p.String("text"))).MinWidth(0).Shrink(1)
	switch p.String("size") {
	case "small":
		text.FontSize(t.FontSize * .875)
	case "small-heavy":
		text.FontSize(t.FontSize * .875).FontWeight(600)
	case "large":
		text.FontSize(t.FontSize * 1.4)
	case "large-heavy":
		text.FontSize(t.FontSize * 1.7).FontWeight(600).Role(ui.RoleHeading).Level(1)
	}
}

// renderCardHeader titles a card: a heading above a muted subtitle, either
// of which may be left out.
func renderCardHeader(c *ui.Context, p Props) {
	title, subtitle := p.String("title"), p.String("subtitle")
	if title == "" && subtitle == "" {
		return
	}
	t := c.Theme()
	p.place(ui.Column(c.Key(p.Key()))).Gap(t.Space(1)).FillWidth().MinWidth(0).Children(func() {
		if title != "" {
			ui.Text(c, title).FontSize(t.FontSize * 1.15).FontWeight(600).Role(ui.RoleHeading).Level(2).MinWidth(0)
		}
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(t.FontSize * .875).TextColor(t.TextMuted).MinWidth(0)
		}
	})
}

// renderMarkdown shows Markdown in a Card's frame of the same variant.
func renderMarkdown(c *ui.Context, p Props) {
	t := c.Theme()
	box := surface(t, p.place(ui.Column(c.Key(p.Key()))).FillWidth().MinWidth(0), p.String("variant"))
	box.Children(func() { p.s.prose(c, box, p.String("textMarkdown"), t.FontSize, t.Text) })
}

// proseKey keeps a view's Markdown options on the element hosting it.
type proseKey struct{}

// instant shows Markdown as the program streams in: the program arrives at
// its own pace, which a second, paced reveal would only lag behind.
var instant = markdown.Reveal{Unit: markdown.AtOnce, Fade: -1}

// prose shows Markdown in host, which the caller is building the children
// of, at a size and in a color of its own. Half-written syntax shows as what
// it will become while the response streams. Links ask the host to open
// them, as @OpenUrl does, rather than opening by themselves; images show
// their descriptions, as the view loads nothing by itself.
func (s *Session) prose(c *ui.Context, host ui.Element, src string, size float32, color ui.Color) {
	o := *ui.Local(host, proseKey{}, func() *markdown.Options {
		return &markdown.Options{Theme: &markdown.Theme{CodeColors: &editor.Theme{}}, OnLink: s.openLink, Reveal: &instant}
	})
	dressProse(o.Theme, c.Theme(), size, color)
	if s.phase == Streaming {
		markdown.Stream(c, src, o).FillWidth()
	} else {
		markdown.View(c, src, o).FillWidth()
	}
}

// dressProse dresses Markdown in t's colours, as the components are: links
// in the text colour, code on the muted fill with its tokens in the text
// colour, bold where they name something and muted where they are
// literals, comments or punctuation, as the demo's inspector tints them.
// Only what is wrong, a deletion, an invalid token or a caution, is red.
// It keeps m's CodeColors, which it fills.
func dressProse(m *markdown.Theme, t *ui.Theme, size float32, color ui.Color) {
	code := m.CodeColors
	*m = markdown.Theme{
		FontSize: size, Text: color, Muted: t.TextMuted, Link: t.Text, LinkWeight: 500, Strong: t.Text,
		Code: t.Text, CodeBackground: muted(t), CodeBlockBackground: muted(t).Alpha(.5), CodeBlockBorder: t.Border,
		QuoteBar: t.Border, QuoteText: t.TextMuted, Rule: t.Border,
		TableBorder: t.Border, TableHeader: muted(t).Alpha(.5), Mark: muted(t), Checkbox: t.Accent,
		Alerts:     [5]ui.Color{t.Text, t.Success, t.Text, t.Warning, t.Danger},
		CodeColors: code,
	}
	strong := editor.TokenStyle{Color: t.Text, Bold: true}
	plain := editor.TokenStyle{Color: t.Text}
	quiet := editor.TokenStyle{Color: t.TextMuted}
	wrong := editor.TokenStyle{Color: t.Danger}
	*code = editor.Theme{Text: t.Text}
	k := &code.Tokens
	k[editor.TokenKeyword], k[editor.TokenType], k[editor.TokenFunction] = strong, strong, strong
	k[editor.TokenTag], k[editor.TokenHeading], k[editor.TokenStrong] = strong, strong, strong
	k[editor.TokenString], k[editor.TokenEscape], k[editor.TokenRegexp] = quiet, quiet, quiet
	k[editor.TokenOperator], k[editor.TokenPunctuation] = quiet, quiet
	k[editor.TokenMeta], k[editor.TokenAttribute] = quiet, quiet
	k[editor.TokenComment] = editor.TokenStyle{Color: t.TextMuted, Italic: true}
	k[editor.TokenNumber], k[editor.TokenConstant], k[editor.TokenInserted] = plain, plain, plain
	k[editor.TokenDeleted], k[editor.TokenInvalid] = wrong, wrong
}

// openLink turns a click on a Markdown link into an open_url event for the
// host, under the same rules as @OpenUrl's. Links to a heading of the text
// stay inside it.
func (s *Session) openLink(link string) {
	if s.phase != Ready || strings.HasPrefix(link, "#") {
		return
	}
	s.actionIssue = nil
	params := openuilang.NewMap(1)
	params.Set("url", openuilang.String(link))
	s.emit(openuilang.Event{Type: "open_url", Params: params, FormState: s.runtime.State()})
	s.refresh()
}

// projectCallout drops a Callout whose visible prop is false. A bound one
// shows only while its $variable is true, as upstream's: an undeclared one,
// or one still streaming in, keeps it hidden.
func projectCallout(p *projector, e *element, _ string) bool {
	visible, _ := e.props.Get("visible")
	if b, ok := visible.(openuilang.Binding); ok {
		visible, _ = p.state.Get(string(b))
		return visible == openuilang.Bool(true)
	}
	return visible != openuilang.Bool(false)
}

// renderCallout draws shadcn's Alert: a bordered row with its variant's
// icon, a title and a muted Markdown description. Only an error takes
// colour, the theme's danger colour; the other statuses take theirs, which
// the package's Theme keeps grey. A Callout bound to a
// $variable has a dismiss button, which sets it to false once the response
// is ready; upstream dismisses it on a timer instead, which takes a message
// away before the user has read it.
func renderCallout(c *ui.Context, p Props) {
	t := c.Theme()
	var icon *ui.SVG
	accent, border, body := t.Text, t.Border, t.TextMuted
	icons := calloutIcons()
	switch p.String("variant") {
	case "info":
		icon = icons.info
	case "warning":
		icon, accent = icons.warning, t.Warning
	case "error":
		icon, accent, border, body = icons.danger, t.Danger, t.Danger.Alpha(.5), t.Danger.Alpha(.9)
	case "success":
		icon, accent = icons.success, t.Success
	}
	title := p.String("title")
	binding, _ := p.Value("visible").(openuilang.Binding)
	box := p.place(ui.Row(c.Key(p.Key()))).Gap(t.Space(3)).FillWidth().MinWidth(0).AlignItems(ui.Start).
		Padding(t.Space(3), t.Space(4)).Radius(radiusLG(t)).Background(t.Background).Border(1, border).
		Role(ui.RoleGroup).Label(title)
	box.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(t.FontSize*1.15, t.FontSize*1.15).TextColor(accent).Shrink(0).MarginTop(t.FontSize * .15)
		}
		content := ui.Column(c).Gap(t.Space(.5)).Grow(1).Shrink(1).MinWidth(0)
		content.Children(func() {
			if title != "" {
				ui.Text(c, title).FontWeight(500).TextColor(accent).MinWidth(0)
			}
			if description := p.String("description"); description != "" {
				p.s.prose(c, content, description, t.FontSize*.875, body)
			}
		})
		if binding == "" || p.s.phase != Ready {
			return
		}
		dismiss := ui.Button(c, "").Label("Dismiss").Tooltip("Dismiss").Padding(t.Space(1)).
			Border(0, t.Border).Shadow(0, 0, 0, 0, ui.Transparent).Shrink(0).MarginTop(-t.Space(1)).MarginRight(-t.Space(2))
		if dismiss.Hovered() {
			dismiss.Background(t.SurfaceHover)
		} else {
			dismiss.Background(ui.Transparent)
		}
		dismiss.Children(func() { ui.Icon(c, icons.close).TextColor(t.TextMuted) })
		if dismiss.Clicked() {
			p.s.dismiss(string(binding))
			c.Invalidate()
		}
	})
}

// dismiss sets a Callout's visible $variable to false, through the runtime
// so that everything else reading it follows, and projects the tree again.
func (s *Session) dismiss(binding string) {
	if s.phase != Ready {
		return
	}
	s.apply(s.runtime.SetState(binding, openuilang.Bool(false)))
	s.refresh()
}

// calloutIcons are Lucide's info, triangle-alert, circle-check, circle-x and
// x (https://lucide.dev, ISC License, Copyright (c) Lucide Contributors),
// parsed the first time a Callout shows.
var calloutIcons = sync.OnceValue(func() (icons struct{ info, warning, success, danger, close *ui.SVG }) {
	parse := func(shapes string) *ui.SVG {
		return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" ` +
			`stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + shapes + `</svg>`))
	}
	const circle = `<circle cx="12" cy="12" r="10"/>`
	icons.info = parse(circle + `<path d="M12 16v-4"/><path d="M12 8h.01"/>`)
	icons.warning = parse(`<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/>` +
		`<path d="M12 9v4"/><path d="M12 17h.01"/>`)
	icons.success = parse(circle + `<path d="m9 12 2 2 4-4"/>`)
	icons.danger = parse(circle + `<path d="m15 9-6 6"/><path d="m9 9 6 6"/>`)
	icons.close = parse(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	return icons
})

// Images are framed at upstream's 3:2, filled edge to edge, and no wider
// than maxImageWidth DIPs, so a wide window does not blow one up. Bitmaps
// are kept at most maxImageSide pixels on a side: the frame's width on a
// screen of three pixels per DIP.
const (
	maxImageWidth = 640
	maxImageSide  = 3 * maxImageWidth
	// maxImageFile and maxImagePixels bound what one local picture may ask
	// of memory, as netimage bounds a download.
	maxImageFile   = 64 << 20
	maxImagePixels = 64 << 20
)

// renderImage shows the picture at src, a web address or a local file,
// named by its alt text. Until it shows, or when it cannot, its frame
// shows the alt text instead. A picture loads only once the response has
// finished, as src may still be streaming in: half an address would
// fetch from a host the model never named.
func renderImage(c *ui.Context, p Props) {
	t := c.Theme()
	alt := p.String("alt")
	frame := p.place(ui.Box(c.Key(p.Key()))).FillWidth().MaxWidth(maxImageWidth).AspectRatio(1.5).Radius(radiusXL(t)).
		Background(muted(t)).Border(1, t.Border).Clip().Role(ui.RoleImage).Label(alt)
	var src ui.ImageSource
	if p.s.phase != Streaming {
		src = loadImage(c, frame, p.String("src"))
	}
	frame.Children(func() {
		if src != nil {
			ui.Image(c, src).Fit(ui.Cover).Fill()
			return
		}
		ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Padding(t.Space(3)).AccessHidden(true).Children(func() {
			ui.Text(c, alt).TextColor(t.TextMuted).TextAlign(ui.Center).MinWidth(0)
		})
	})
}

// loadImage returns the picture at src, nil while it comes or when it
// cannot show. Web addresses follow the rules of links: HTTP(S) without
// credentials, through netimage's cache. A local file is an absolute path
// or a file: URL; a relative path is not loaded, as nothing says what it
// is relative to. Other schemes never load.
func loadImage(c *ui.Context, frame ui.Element, src string) ui.ImageSource {
	if safeURL(src) {
		pic, _ := netimage.Load(c, src, netimage.Options{MaxSide: maxImageSide})
		return pic
	}
	path := localPath(src)
	if path == "" {
		return nil
	}
	l := *ui.Local(frame, localImageKey{}, func() *localImage { return &localImage{} })
	return l.load(c, path)
}

// localPath returns the file src names, or "".
func localPath(src string) string {
	if filepath.IsAbs(src) {
		return filepath.Clean(src)
	}
	u, err := url.Parse(src)
	if err != nil || u.Scheme != "file" || u.Host != "" && u.Host != "localhost" || u.User != nil {
		return ""
	}
	if path := filepath.FromSlash(u.Path); filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return ""
}

// localImageKey keeps an Image's local picture on its frame, which lets it
// go with the frame.
type localImageKey struct{}

// localImage is the picture of one local file, decoded off the UI thread.
type localImage struct {
	mu   sync.Mutex
	path string
	src  ui.ImageSource
}

// load returns the picture at path once decoded, and starts decoding it
// when path is new to l.
func (l *localImage) load(c *ui.Context, path string) ui.ImageSource {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.path != path {
		l.path, l.src = path, nil
		go func() {
			// A file that is not a picture shows the alt text, as a broken
			// link does in a browser.
			src, _ := decodeFile(path)
			l.mu.Lock()
			if l.path == path {
				l.src = src
			}
			l.mu.Unlock()
			c.Invalidate()
		}()
	}
	return l.src
}

var errNotPicture = errors.New("not a picture file")

// decodeFile reads a picture from a regular file only: a device or a pipe
// could hand out data without end, or never answer. A decoder that panics
// on a corrupt file is contained, and a small file claiming a vast number
// of pixels is refused before it is decoded.
func decodeFile(path string) (src ui.ImageSource, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxImageFile {
		return nil, errNotPicture
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(f, maxImageFile+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	if len(data) > maxImageFile {
		return nil, errNotPicture
	}
	defer func() {
		if r := recover(); r != nil {
			src, err = nil, fmt.Errorf("decoding %s: %v", path, r)
		}
	}()
	if config, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		if int64(config.Width)*int64(config.Height) > maxImagePixels {
			return nil, errNotPicture
		}
		return ui.DecodeBitmapScaled(data, maxImageSide)
	}
	svg, err := ui.ParseSVG(data)
	if err != nil {
		return nil, err
	}
	if w, h := ui.ImageSize(svg); w <= 0 || h <= 0 {
		return nil, errNotPicture
	}
	return svg, nil
}

// renderCodeBlock shows code as a Markdown code block: highlighted in its
// language with the code editor's tokenizers, scrolling sideways, under
// its language and a Copy button. The fence is longer than any run of
// tildes in the code, so the code can never close it early.
func renderCodeBlock(c *ui.Context, p Props) {
	t := c.Theme()
	code := p.String("codeString")
	language := strings.Fields(p.String("language"))
	fence := strings.Repeat("~", max(3, longestRun(code, '~')+1))
	var b strings.Builder
	b.Grow(2*len(fence) + len(code) + 16)
	b.WriteString(fence)
	if len(language) > 0 {
		b.WriteString(language[0])
	}
	b.WriteByte('\n')
	b.WriteString(code)
	if !strings.HasSuffix(code, "\n") {
		b.WriteByte('\n')
	}
	b.WriteString(fence)
	box := p.place(ui.Column(c.Key(p.Key()))).FillWidth().MinWidth(0)
	box.Children(func() { p.s.prose(c, box, b.String(), t.FontSize, t.Text) })
}

// longestRun returns the length of the longest run of r in s.
func longestRun(s string, r byte) int {
	longest, run := 0, 0
	for i := range len(s) {
		if s[i] == r {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return longest
}
