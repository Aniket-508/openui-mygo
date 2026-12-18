package main

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// wide is the narrowest window that shows the editor and the preview side
// by side; narrower ones stack them.
const wide = 930

func indexOf(slug string) int {
	for i := range samples {
		if samples[i].slug == slug {
			return i
		}
	}
	return 0
}

// view builds the window in the components' own theme, shadcn/ui's zinc,
// light or dark as the system is (a page in a browser chooses light).
func (p *playground) view(c *ui.Context) {
	if c.Theme().Dark {
		c.SetTheme(p.dark)
	} else {
		c.SetTheme(p.light)
	}
	// In a browser the router follows the URL's fragment, as #/tickets.
	p.router.View(c, func(r *ui.Route) {
		i := 0
		if r.Match("/{example}") {
			i = indexOf(r.Param("example"))
		}
		r.Title(samples[i].name)
		if i != p.active {
			p.open(i)
		}
		p.tick(c)
		p.page(c)
	}).Fill()
}

func (p *playground) page(c *ui.Context) {
	w, _ := c.Size()
	pad := max(min(w*.04, 48), 16)
	if w >= wide {
		ui.Column(c).Fill().Padding(28, pad, 20, pad).Gap(16).Children(func() {
			p.heading(c, true)
			ui.Row(c).Grow(1).Height(0).Gap(16).AlignItems(ui.Stretch).Children(func() {
				p.source(c).Grow(104).Width(0)
				p.output(c).Grow(100).Width(0)
			})
			p.footer(c)
		})
		return
	}
	ui.Scroll(c).Fill().Padding(20, pad).Gap(16).Children(func() {
		p.heading(c, false)
		p.source(c).Height(430).Shrink(0)
		p.output(c).Height(640).Shrink(0)
		p.footer(c)
	})
}

func (p *playground) heading(c *ui.Context, row bool) {
	t := c.Theme()
	box := ui.Column(c).Gap(16)
	if row {
		box = ui.Row(c).Justify(ui.SpaceBetween).AlignItems(ui.End).Gap(16)
	}
	box.Shrink(0).Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, "Playground").Role(ui.RoleHeading).FontSize(30).FontWeight(600).TextColor(t.Text)
			where := "on your machine"
			if runtime.GOOS == "js" {
				where = "in your browser, compiled to WebAssembly"
			}
			ui.Text(c, "Edit the source or replay it line by line. Everything runs "+where+".").TextColor(t.TextMuted)
		})
		p.presets(c)
	})
}

// presets switch examples; the chosen one replays its stream.
func (p *playground) presets(c *ui.Context) {
	t := c.Theme()
	index := p.active
	seg := ui.SegmentedBase(c, &index, len(samples))
	seg.Track.Label("Examples").Padding(3).Radius(10).Background(t.SurfaceHover).Children(func() {
		for i := range samples {
			s := &samples[i]
			b := seg.Segment(i).Label(s.name).Height(30).MinWidth(84).PaddingX(12).Center().Radius(7)
			ink := t.TextMuted
			switch {
			case i == p.active:
				b.Background(t.Background).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, .1))
				ink = t.Text
			case b.Hovered():
				ink = t.Text
			}
			b.Children(func() { ui.Text(c, s.name).FontSize(13).FontWeight(500).TextColor(ink) })
			b.OnClick(func() {
				if i == p.active {
					p.open(i)
				} else {
					p.router.Replace("/" + s.slug)
				}
			})
		}
	})
}

// card is a shadcn/ui Card: a hairline frame, 12 DIP corners and shadow-sm.
func card(c *ui.Context) ui.Element {
	t := c.Theme()
	return ui.Column(c).Background(t.Background).Border(1, t.Border).Radius(12).Clip().
		Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, .1))
}

// bar is a card's title bar, with controls on the right.
func bar(c *ui.Context, title string, right func()) {
	t := c.Theme()
	ui.Row(c).Height(56).Shrink(0).PaddingX(16).Gap(8).Justify(ui.SpaceBetween).
		BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		ui.Text(c, title).Role(ui.RoleHeading).FontSize(14).FontWeight(600).TextColor(t.Text)
		ui.Row(c).Gap(8).Children(right)
	})
}

// button is shadcn/ui's small outline button, or its primary one.
func button(c *ui.Context, label string, primary bool, onClick func()) {
	t := c.Theme()
	b := ui.ButtonBase(c).Label(label).Height(32).PaddingX(12).Radius(8).Center().OnClick(onClick).
		Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, .05))
	ink := t.Text
	switch {
	case primary:
		fill := t.Accent
		if b.Hovered() {
			fill = t.AccentHover
		}
		b.Background(fill)
		ink = t.AccentText
	case b.Hovered():
		b.Background(t.SurfaceHover).Border(1, t.Border)
	default:
		b.Background(t.Background).Border(1, t.Border)
	}
	b.Children(func() { ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(ink) })
}

// source is the editor's card: OpenUI Lang, dark, with its line count and
// the stream's progress under it.
func (p *playground) source(c *ui.Context) ui.Element {
	return card(c).Children(func() {
		bar(c, "OpenUI Lang", func() {
			button(c, "Reset", false, p.reset)
			button(c, "Copy", false, func() {
				c.WriteClipboardThen(p.code.Buffer.String(), func(err error) {
					if err != nil {
						c.Toast("Could not copy: " + err.Error())
					} else {
						c.Toast("Source copied")
					}
				})
			})
			label := "Replay stream"
			if p.rest != "" {
				label = "Skip to end"
			}
			button(c, label, true, func() {
				if p.rest != "" {
					p.render()
				} else {
					p.stream()
				}
			})
		})
		ui.Themed(c, p.dark).Grow(1).Height(0).Background(zinc950).PaddingY(12).Children(func() {
			editor.View(c, p.code).Fill()
		})
		ui.Row(c).Shrink(0).Padding(12, 20).Gap(12).Justify(ui.SpaceBetween).Background(zinc950).
			BorderWidth(1, 0, 0, 0).BorderColor(zinc800).Children(func() {
			lines := fmt.Sprintf("%d lines", p.code.Buffer.LineCount())
			if p.code.Buffer.LineCount() == 1 {
				lines = "1 line"
			}
			mono(c, lines, zinc500)
			status := ""
			switch {
			case p.rest != "":
				status = fmt.Sprintf("Streaming %d / %d", p.sent, p.lines)
			case !p.due.IsZero():
				status = "Editing…"
			}
			mono(c, status, zinc500).Role(ui.RoleStatus)
		})
	})
}

func mono(c *ui.Context, text string, color ui.Color) ui.Element {
	return ui.Text(c, text).Font("monospace").FontSize(12).TextColor(color)
}

// output is the preview's card: the response in the components' theme, then
// its diagnostics and the last event it sent the host.
func (p *playground) output(c *ui.Context) ui.Element {
	t := c.Theme()
	return card(c).Children(func() {
		bar(c, "MyGo preview", func() {
			pill := ui.Row(c).Height(22).PaddingX(8).Gap(6).Border(1, t.Border).Radius(6).Role(ui.RoleStatus)
			pill.Children(func() {
				label, ink := "Live", t.Text
				if p.rest != "" {
					label, ink = "Streaming", t.TextMuted
				} else {
					ui.Box(c).Size(6, 6).Radius(3).Background(t.Accent)
				}
				ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(ink)
			})
		})
		ui.Scroll(c.Key(p.active)).Grow(1).Height(0).Padding(20).Gap(8).Children(func() {
			p.session.Render(c)
		})
		p.collect()
		if len(p.diagnostics) != 0 {
			ui.Column(c).Shrink(0).Padding(16).Gap(8).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
				ui.Text(c, "Diagnostics").Role(ui.RoleHeading).FontSize(14).FontWeight(600).TextColor(t.Danger)
				ui.Scroll(c).MaxHeight(96).Gap(4).Children(func() {
					for i := range p.diagnostics {
						d := &p.diagnostics[i]
						text := d.Code + ": " + d.Message
						if d.StatementID != "" {
							text = d.StatementID + " · " + text
						}
						if d.Hint != "" {
							text += " · " + d.Hint
						}
						ui.Text(c, text).FontSize(13).TextColor(t.Danger).Selectable()
					}
				})
			})
		}
		ui.Column(c).Shrink(0).Padding(16).Gap(8).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
			ui.Text(c, "Host events").Role(ui.RoleHeading).FontSize(14).FontWeight(600).TextColor(t.Text)
			ui.Scroll(c).MaxHeight(128).Padding(10, 12).Radius(8).Border(1, t.Border).Background(t.SurfaceHover.Alpha(.4).Over(t.Background)).
				Children(func() {
					mono(c, p.event, t.TextMuted).FillWidth().Selectable().Role(ui.RoleStatus)
				})
		})
	})
}

func (p *playground) footer(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Shrink(0).Gap(12).Justify(ui.SpaceBetween).Wrap().Children(func() {
		note := "Local examples · No model or network tools"
		if runtime.GOOS == "js" {
			// Browsers fetch pictures for the page: a server that does not
			// allow cross-origin requests, as the showcase's, gives none.
			note += " · Images load only from servers that allow cross-origin requests (CORS)"
		}
		ui.Text(c, note).FontSize(13).TextColor(t.TextMuted)
		ui.Link(c, "View examples on GitHub ↗", "https://github.com/Aniket-508/openui-mygo/tree/main/examples").
			FontSize(13).TextColor(t.TextMuted)
	})
}
