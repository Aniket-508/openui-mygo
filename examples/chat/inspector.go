package main

import (
	"encoding/json"
	"math"
	"regexp"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

// The inspector is dark whatever the chat panel's appearance: the zinc
// scale of shadcn/ui's neutral theme, which the components' theme uses too.
var (
	zinc50  = ui.Hex("#fafafa")
	zinc200 = ui.Hex("#e4e4e7")
	zinc300 = ui.Hex("#d4d4d8")
	zinc400 = ui.Hex("#a1a1aa")
	zinc500 = ui.Hex("#71717a")
	zinc600 = ui.Hex("#52525b")
	zinc800 = ui.Hex("#27272a")
	zinc900 = ui.Hex("#18181b")
	zinc950 = ui.Hex("#09090b")
)

// tokens are what the inspector tints: strings, $variables and @actions,
// component names, numbers and the names statements assign. Everything
// else, punctuation and the arguments between, stays dim.
var tokens = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|[@$]\w+|\b[A-Z]\w+|\b\d+\b|\b\w+ =`)

// highlight tints one line of source. The text shown is the parser's input,
// byte for byte.
func highlight(line string) []ui.Span {
	var out []ui.Span
	start := 0
	for _, match := range tokens.FindAllStringIndex(line, -1) {
		if start < match[0] {
			out = append(out, ui.Span{Text: line[start:match[0]]})
		}
		span := ui.Span{Text: line[match[0]:match[1]], Color: zinc50, Weight: 600}
		switch ch := span.Text[0]; {
		case ch == '"':
			span.Color, span.Weight = zinc400, 0
		case ch == '$' || ch == '@':
			span.Color = zinc200
		case ch >= '0' && ch <= '9':
			span.Color, span.Weight = zinc300, 0
		}
		out = append(out, span)
		start = match[1]
	}
	if start < len(line) {
		out = append(out, ui.Span{Text: line[start:]})
	}
	return out
}

func label(c *ui.Context, text string, size float32, weight int, color ui.Color) ui.Element {
	return ui.Text(c, text).FontSize(size).FontWeight(weight).TextColor(color)
}

// source shows tinted code, wrapping, in the inspector's monospace.
func source(c *ui.Context, line []ui.Span) {
	ui.RichText(c, line...).FillWidth().Font("monospace").FontSize(13).FixedLineHeight(22).
		TextColor(zinc500).Selectable()
}

func (a *chat) inspector(c *ui.Context) {
	ui.Column(c).Grow(45).Width(0).MinWidth(0).Background(zinc950).Padding(0, 26, 24, 26).Children(func() {
		ui.Row(c).Height(76).Shrink(0).Gap(14).Children(func() {
			label(c, "OpenUI Lang", 15, 600, zinc50)
			copySource := ui.ButtonBase(c).Label("Copy source").Height(28).PaddingX(10).Radius(6).Center().
				Background(zinc950).Border(1, zinc800)
			if copySource.Hovered() {
				copySource.Background(zinc800)
			}
			a.keyed("copy", copySource).Children(func() { label(c, "Copy source", 12, 500, zinc50) })
			if copySource.Clicked() {
				c.WriteClipboardThen(a.session.Source(), func(err error) {
					if err != nil {
						c.Toast("Could not copy source: " + err.Error())
					} else {
						c.Toast("Source copied")
					}
				})
			}
			ui.Spacer(c)
			status := "Complete"
			dot := ui.Box(c).Size(8, 8).Radius(4).Background(zinc600)
			switch {
			case a.rest != "":
				status = "Streaming"
				dot.Background(zinc50).Shadow(0, 0, 0, 3, zinc50.Alpha(.15))
			case a.session.Phase() == openui.Cancelled:
				status = "Stopped"
			}
			label(c, status, 13, 500, zinc400).Role(ui.RoleStatus)
		})
		ui.Box(c).Height(1).Shrink(0).Background(zinc800)
		if a.scroll.Y >= a.scroll.MaxY {
			a.scroll.Y = math.MaxFloat32
		}
		ui.Scroll(c).TrackScroll(&a.scroll).Grow(1).PaddingY(20).Children(func() {
			for _, line := range a.code {
				source(c, line)
			}
		})
		a.status(c)
	})
}

func formatJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return err.Error()
	}
	return string(data)
}

// status shows what the host received last, and the sample's live binding
// or else the page's form state.
func (a *chat) status(c *ui.Context) {
	state := a.session.State()
	card := ui.Scroll(c.Key(a.id)).Shrink(0).MaxHeightPercent(36).Padding(16).Gap(6).Radius(12).
		Background(zinc900).Border(1, zinc800)
	card.Children(func() {
		if event := a.lastEvent; event != nil {
			label(c, "Host event · "+event.Type, 13, 600, zinc50)
			source(c, highlight(formatJSON(event.FormState)))
		}
		if name := a.selected.binding; name != "" {
			label(c, "Live binding", 12, 500, zinc400)
			if value, ok := state[name]; ok {
				source(c, highlight(name+" = "+formatJSON(value)))
			}
			return
		}
		switch {
		case a.lastEvent != nil:
		case len(state) > 0:
			label(c, "Form state", 12, 500, zinc400)
			source(c, highlight(formatJSON(state)))
		default:
			label(c, "Host events", 12, 500, zinc400)
			label(c, "Waiting for a form action", 14, 400, zinc300)
		}
	})
}
