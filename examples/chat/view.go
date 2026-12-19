package main

import (
	"bytes"
	_ "embed"
	"math"
	"strings"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

// markSVG is OpenUI's dog, cut from the official wordmark (MIT): its outline
// is currentColor, taking the colour of the text around it, and its face is
// paper white. The header shows it and -logo renders media/logo-*.png from it.
//
//go:embed mark.svg
var markSVG []byte

var mark = ui.MustParseSVG(markSVG)

// markAspect is the mark's width over its height, from its viewBox.
const markAspect = 206.0 / 166

// markOn returns the mark with its face filled with paper: the page colour,
// so that the dog reads the same on light and dark pages.
func markOn(paper string) *ui.SVG {
	return ui.MustParseSVG(bytes.ReplaceAll(markSVG, []byte(`fill="#fff"`), []byte(`fill="`+paper+`"`)))
}

// view draws the chat panel in the components' own theme beside the
// inspector, which is always dark.
func (a *chat) view(c *ui.Context) {
	if a.rest != "" && c.Shortcut(0, ui.KeyEscape) {
		a.stop()
	}
	// The frame that takes the last line still follows it into view.
	streaming := a.rest != ""
	a.stream(c)
	// Before SetTheme, the context's theme is the system's appearance.
	if a.dark || c.Theme().Dark {
		c.SetTheme(a.night)
	} else {
		c.SetTheme(a.light)
	}
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).Grow(55).Width(0).MinWidth(0).Children(func() {
			a.header(c)
			a.transcript(c, streaming)
			a.composer(c)
		})
		a.inspector(c)
	})
}

// keyed records where a keyed widget of the chrome is, for input scripts.
func (a *chat) keyed(key string, e ui.Element) ui.Element {
	a.boxes[key] = e.Bounds()
	return e
}

// shadowXS is shadcn's shadow-xs, the one quiet drop shadow under controls.
func shadowXS(c *ui.Context, e ui.Element) ui.Element {
	alpha := float32(.05)
	if c.Theme().Dark {
		alpha = .2
	}
	return e.Shadow(0, 1, 2, 0, ui.RGBA(0, 0, 0, alpha))
}

// avatar is the mark in a small bordered circle: the assistant's.
func avatar(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Size(32, 32).Shrink(0).Center().Radius(16).Background(t.Background).Border(1, t.Border).Children(func() {
		ui.Image(c, mark).Size(18*markAspect, 18).TextColor(t.Text)
	})
}

func (a *chat) header(c *ui.Context) {
	t := c.Theme()
	ui.Row(c).Height(76).Shrink(0).PaddingX(26).Gap(10).Justify(ui.SpaceBetween).
		Background(t.Background).BorderWidth(0, 0, 1, 0).BorderColor(t.Border).Children(func() {
		ui.Row(c).Gap(10).Children(func() {
			ui.Image(c, mark).Size(30*markAspect, 30).TextColor(t.Text)
			ui.Text(c, "OpenUI for MyGo").FontSize(17).FontWeight(600).TextColor(t.Text)
		})
		index := 0
		for i := range samples {
			if a.selected == &samples[i] {
				index = i
			}
		}
		seg := ui.SegmentedBase(c, &index, len(samples))
		seg.Track.Label("Example").Padding(3).Radius(10).Background(t.SurfaceHover).Children(func() {
			for i := range samples {
				s := &samples[i]
				b := a.keyed(s.key, seg.Segment(i).Label(s.name).Height(30).PaddingX(14).Center().Radius(7))
				ink := t.TextMuted
				switch {
				case i == index:
					shadowXS(c, b.Background(t.Background))
					ink = t.Text
				case b.Hovered():
					ink = t.Text
				}
				b.Children(func() { ui.Text(c, s.name).FontSize(14).FontWeight(500).TextColor(ink) })
				// A click on the segment already chosen replays its response.
				b.OnClick(func() { a.open(s, s.prompt) })
			}
		})
	})
}

func (a *chat) transcript(c *ui.Context, streaming bool) {
	t := c.Theme()
	// Follow the growing reply until the reader scrolls away.
	if streaming && a.transcriptScroll.Y >= a.transcriptScroll.MaxY {
		a.transcriptScroll.Y = math.MaxFloat32
	}
	scroll := ui.Scroll(c.Key(a.id)).TrackScroll(&a.transcriptScroll).Grow(1).Padding(22, 30).Gap(18)
	a.keyed("transcript", scroll).Children(func() {
		ui.Column(c).AlignSelf(ui.End).MaxWidthPercent(88).Padding(12, 18).
			Radius(14).Background(t.SurfaceHover).Children(func() {
			ui.Text(c, a.question).FontSize(15).TextColor(t.Text).Selectable()
		})
		ui.Column(c).Gap(12).FillWidth().Children(func() {
			ui.Row(c).Gap(10).Children(func() {
				avatar(c)
				ui.Text(c, "MyGo").FontSize(14).FontWeight(600).TextColor(t.Text)
			})
			// shadcn's Card: a hairline frame and shadow-sm.
			ui.Column(c).Padding(20).Gap(8).FillWidth().Background(t.Background).Radius(14).
				Border(1, t.Border).Shadow(0, 1, 3, 0, ui.RGBA(0, 0, 0, .06)).Busy(a.rest != "").Children(func() {
				a.session.Render(c)
				if a.rest == "" {
					issues := a.session.Diagnostics()
					for i := range issues {
						ui.Textf(c, "%s: %s", issues[i].Code, issues[i].Message).TextColor(t.Danger)
					}
				}
			})
		})
		if events := a.session.DrainEvents(); len(events) != 0 {
			a.lastEvent = &events[len(events)-1]
		}
		if a.lastEvent != nil {
			ui.Text(c, "Received locally: "+a.lastEvent.HumanFriendlyMessage).Role(ui.RoleStatus).
				FontSize(14).FontWeight(500).TextColor(t.TextMuted)
		}
		if a.session.Phase() == openui.Cancelled {
			ui.Button(c, "Replay response").AlignSelf(ui.Start).Height(36).PaddingX(16).FontWeight(500).
				OnClick(func() { a.open(a.selected, a.question) })
		}
	})
}

func (a *chat) composer(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Padding(0, 30, 20, 30).Gap(9).Children(func() {
		box := shadowXS(c, ui.Row(c).Background(t.Background).Radius(12).Gap(8).Padding(8).Border(1, t.Border))
		box.Children(func() {
			input := a.keyed("composer", ui.TextInputBase(c, &a.draft).Label("Message").Grow(1).Height(42).PaddingX(11).
				FontSize(15).TextColor(t.Text).Placeholder("Ask about orders, sign up, tickets or the launch...").
				PlaceholderColor(t.TextMuted).OnSubmit(a.send))
			if input.Focused() {
				box.BorderColor(t.TextMuted)
			}
			if input.Changed() {
				a.hint = false
			}
			empty := strings.TrimSpace(a.draft) == ""
			if a.rest != "" && empty {
				shadowXS(c, a.keyed("stop", ui.Button(c, "Stop").Height(36).PaddingX(16).FontWeight(500).OnClick(a.stop)))
				return
			}
			send := ui.ButtonBase(c).Label("Send").Disabled(empty).Height(36).PaddingX(16).Radius(8).Center().OnClick(a.send)
			fill := t.Accent
			switch {
			case empty:
				fill = fill.Alpha(.5)
			case send.Pressed():
				fill = t.AccentPressed
			case send.Hovered():
				fill = t.AccentHover
			}
			shadowXS(c, a.keyed("send", send.Background(fill))).Children(func() {
				ui.Text(c, "Send").FontSize(14).FontWeight(500).TextColor(t.AccentText)
			})
		})
		note, ink := "Local demo · Each prompt replays a sample response.", t.TextMuted
		if a.hint {
			note, ink = "Try one of the four local topics: orders, sign up, tickets or the launch.", t.Text
		}
		ui.Text(c, note).Role(ui.RoleStatus).FontSize(12).TextColor(ink)
	})
}
