package main

import (
	"math"
	"strings"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

var (
	violet = ui.Hex("#5e4ce5")
	ink    = ui.Hex("#171a32")
	muted  = ui.Hex("#636981")
	white  = ui.Hex("#ffffff")
	light  = ui.LightTheme().WithAccent(violet)
	dark   = ui.DarkTheme()
)

func (a *chat) view(c *ui.Context) {
	if a.rest != "" && c.Shortcut(0, ui.KeyEscape) {
		a.stop()
	}
	// The frame that takes the last line still follows it into view.
	streaming := a.rest != ""
	a.stream(c)
	c.SetTheme(light)
	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		ui.Column(c).WidthPercent(54).Background(ui.Hex("#f5f6fb")).Children(func() {
			a.header(c)
			a.transcript(c, streaming)
			a.composer(c)
		})
		a.inspector(c)
	})
}

func mark(c *ui.Context) {
	ui.Row(c).Size(32, 32).Center().Gap(2).Radius(10).Background(violet).Children(func() {
		for _, h := range [...]float32{9, 19, 13} {
			ui.Box(c).Size(4, h).Radius(2).Background(white)
		}
	})
}

func (a *chat) header(c *ui.Context) {
	ui.Row(c).Height(76).PaddingX(24).Gap(10).Background(white).Children(func() {
		mark(c)
		ui.Text(c, "OpenUI").FontSize(21).Bold().TextColor(ink)
		ui.Text(c, "/").FontSize(20).TextColor(ui.Hex("#acaec0"))
		ui.Text(c, "MyGo").FontSize(21).FontWeight(600).TextColor(violet)
		ui.Spacer(c)
		ui.Row(c).Padding(4).Radius(12).Gap(2).Background(ui.Hex("#edeff6")).Children(func() {
			for i := range samples {
				s := &samples[i]
				active := a.selected == s
				b := ui.ButtonBase(c.Key(s.name)).Label(s.name).AccessSelected(active).
					Height(32).PaddingX(14).Center().Radius(9).TextColor(muted)
				if active {
					b.Background(white).TextColor(violet)
				} else if b.Hovered() {
					b.Background(ui.Hex("#f8f9ff"))
				}
				b.Children(func() { ui.Text(c, s.name).FontWeight(600).FontSize(14) })
				b.OnClick(func() { a.open(s, s.prompt) })
			}
		})
	})
}

func (a *chat) transcript(c *ui.Context, streaming bool) {
	// Follow the growing reply until the reader scrolls away.
	if streaming && a.transcriptScroll.Y >= a.transcriptScroll.MaxY {
		a.transcriptScroll.Y = math.MaxFloat32
	}
	ui.Scroll(c.Key(a.id)).TrackScroll(&a.transcriptScroll).Grow(1).Padding(20, 28).Gap(14).Children(func() {
		ui.Column(c).AlignSelf(ui.End).MaxWidthPercent(88).Padding(12, 18).
			Radius(16).Background(ui.Hex("#e7e5ff")).Children(func() {
			ui.Text(c, a.question).FontSize(15).FontWeight(500).TextColor(ui.Hex("#362b81")).Selectable()
		})
		ui.Row(c).Gap(10).Children(func() {
			mark(c)
			ui.Text(c, "MyGo").FontSize(16).FontWeight(600).TextColor(ink)
		})
		ui.Column(c).Padding(20).Gap(8).Background(white).Radius(16).
			Border(1, ui.Hex("#e1e3ef")).Busy(a.rest != "").Children(func() {
			a.session.Render(c)
			if a.rest == "" {
				issues := a.session.Diagnostics()
				for i := range issues {
					ui.Textf(c, "%s: %s", issues[i].Code, issues[i].Message).TextColor(c.Theme().Danger)
				}
			}
		})
		if events := a.session.DrainEvents(); len(events) != 0 {
			a.lastEvent = &events[len(events)-1]
		}
		if a.lastEvent != nil {
			ui.Text(c, "Received locally: "+a.lastEvent.HumanFriendlyMessage).Role(ui.RoleStatus).FontWeight(600).TextColor(ui.Hex("#087466"))
		}
		if a.session.Phase() == openui.Cancelled {
			ui.Button(c, "Replay response").AlignSelf(ui.Start).OnClick(func() { a.open(a.selected, a.question) })
		}
	})
}

func (a *chat) composer(c *ui.Context) {
	ui.Column(c).Padding(0, 28, 18, 28).Gap(9).Children(func() {
		box := ui.Row(c).Background(white).Radius(16).Gap(8).Padding(8).Border(1, ui.Hex("#d6d8e9"))
		box.Children(func() {
			input := ui.TextInputBase(c, &a.draft).Label("Message").Grow(1).Height(40).PaddingX(10).
				FontSize(15).TextColor(ink).Placeholder("Ask about orders, sign up, tickets or the launch...").
				PlaceholderColor(muted).OnSubmit(a.send)
			if input.Focused() {
				box.BorderColor(violet)
			}
			if input.Changed() {
				a.hint = false
			}
			empty := strings.TrimSpace(a.draft) == ""
			if a.rest != "" && empty {
				ui.Button(c, "Stop").Height(38).PaddingX(20).Radius(10).FontWeight(600).OnClick(a.stop)
			} else {
				ui.PrimaryButton(c, "Send").Height(38).PaddingX(20).Radius(10).FontWeight(600).
					Disabled(empty).OnClick(a.send)
			}
		})
		if a.hint {
			ui.Text(c, "Try one of the four local topics: orders, sign up, tickets or the launch brief.").
				Role(ui.RoleStatus).FontSize(13).TextColor(violet)
		} else {
			ui.Text(c, "Local demo   /   Each prompt replays a sample response.").FontSize(13).TextColor(muted)
		}
	})
}
