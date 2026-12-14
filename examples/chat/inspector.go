package main

import (
	"encoding/json"
	"math"
	"regexp"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

var (
	mint  = ui.Hex("#68e7cd")
	pale  = ui.Hex("#e9ebfe")
	amber = ui.Hex("#ffc48d")
	// Color tokens without changing the source between them.
	tokens = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|[@$]\w+|\b[A-Z]\w+|\b\d+\b|\b\w+ =`)
)

func highlight(line string) []ui.Span {
	var out []ui.Span
	start := 0
	for _, match := range tokens.FindAllStringIndex(line, -1) {
		if start < match[0] {
			out = append(out, ui.Span{Text: line[start:match[0]]})
		}
		word := line[match[0]:match[1]]
		color := ui.Hex("#8cbfff")
		switch ch := word[0]; {
		case ch == '"':
			color = mint
		case ch == '$' || ch == '@':
			color = amber
		case ch >= 'A' && ch <= 'Z':
			color = ui.Hex("#bda7ff")
		case ch >= '0' && ch <= '9':
			color = ui.Hex("#ffd088")
		}
		out = append(out, ui.Span{Text: word, Color: color})
		start = match[1]
	}
	if start < len(line) {
		out = append(out, ui.Span{Text: line[start:]})
	}
	return out
}

func (a *chat) inspector(c *ui.Context) {
	ui.Themed(c, dark).Grow(1).Background(ui.Hex("#17192c")).Padding(0, 24, 22, 24).Children(func() {
		ui.Row(c).Height(76).Gap(10).Children(func() {
			ui.Text(c, "OpenUI Lang").FontSize(17).FontWeight(600).TextColor(white)
			if ui.Button(c, "Copy source").FontSize(12).Height(30).Radius(7).Clicked() {
				c.WriteClipboardThen(a.session.Source(), func(err error) {
					if err != nil {
						c.Toast("Could not copy source: " + err.Error())
					} else {
						c.Toast("Source copied")
					}
				})
			}
			ui.Spacer(c)
			status, dot := "Complete", mint
			switch a.session.Phase() {
			case openui.Streaming:
				status, dot = "Streaming", amber
			case openui.Cancelled:
				status, dot = "Stopped", amber
			}
			ui.Box(c).Size(8, 8).Radius(4).Background(dot)
			ui.Text(c, status).Role(ui.RoleStatus).FontSize(13).FontWeight(500).TextColor(pale)
		})
		ui.Box(c).Height(1).Background(ui.Hex("#373a52"))
		if a.scroll.Y >= a.scroll.MaxY {
			a.scroll.Y = math.MaxFloat32
		}
		ui.Scroll(c).TrackScroll(&a.scroll).Grow(1).PaddingY(18).Children(func() {
			for _, line := range a.code {
				ui.RichText(c, line...).FillWidth().Font("monospace").FontSize(14).FixedLineHeight(22).TextColor(pale).Selectable()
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

func (a *chat) status(c *ui.Context) {
	state := a.session.State()
	ui.Scroll(c.Key(a.id)).MaxHeightPercent(36).Padding(16).Gap(8).Radius(12).Background(ui.Hex("#262a42")).Children(func() {
		if event := a.lastEvent; event != nil {
			ui.Text(c, "Host event   /   "+event.Type).FontWeight(600).FontSize(13).TextColor(mint)
			ui.Text(c, formatJSON(event.FormState)).Font("monospace").FontSize(14).FixedLineHeight(21).Selectable().TextColor(pale)
		}
		bound := false
		for name, value := range state {
			if len(name) != 0 && name[0] == '$' {
				bound = true
				ui.Text(c, "Live binding").FontWeight(600).FontSize(13).TextColor(ui.Hex("#abb2cf"))
				ui.Text(c, name+" = "+formatJSON(value)).Font("monospace").FontSize(15).Selectable().TextColor(amber)
			}
		}
		if a.lastEvent == nil && len(state) > 0 && !bound {
			ui.Text(c, "Form state").FontWeight(600).FontSize(13).TextColor(mint)
			ui.Text(c, formatJSON(state)).Font("monospace").FontSize(14).Selectable().TextColor(pale)
		} else if a.lastEvent == nil && len(state) == 0 {
			ui.Text(c, "Host events").FontWeight(600).FontSize(13).TextColor(ui.Hex("#abb2cf"))
			ui.Text(c, "Waiting for an interaction").TextColor(pale)
		}
	})
}
