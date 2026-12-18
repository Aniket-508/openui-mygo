// Command renderer displays OPENUI_FILE, or a bundled sign-up form.
package main

import (
	"encoding/json"
	"log"
	"os"

	"github.com/Aniket-508/openui-mygo"
	"github.com/Aniket-508/openui-mygo/examples"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	source := examples.Signup
	if path := os.Getenv("OPENUI_FILE"); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			log.Fatal(err)
		}
		source = string(data)
	}
	session := openui.NewSession()
	session.Replace(source)
	var receipt string
	light, dark := openui.Theme(false), openui.Theme(true)
	view := func(c *ui.Context) {
		// Before SetTheme, the context's theme follows the system's appearance.
		t := light
		if c.Theme().Dark {
			t = dark
		}
		c.SetTheme(t)
		ui.Scroll(c).Fill().Padding(24).Gap(16).Children(func() {
			session.Render(c)
			issues := session.Diagnostics()
			for i := range issues {
				ui.Textf(c, "%s: %s", issues[i].Code, issues[i].Message).TextColor(t.Danger).Selectable()
			}
			if events := session.DrainEvents(); len(events) != 0 {
				data, err := json.MarshalIndent(events[len(events)-1], "", "  ")
				if err != nil {
					receipt = err.Error()
				} else {
					receipt = string(data)
				}
			}
			if receipt != "" {
				ui.Column(c).Gap(8).Padding(16).Radius(10).Background(t.SurfaceHover).Children(func() {
					ui.Text(c, "Last local event").FontWeight(600).TextColor(t.TextMuted)
					ui.Text(c, receipt).Font("monospace").FontSize(13).Selectable()
				})
			}
		})
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "OpenUI / MyGo", Width: 520, Height: 540,
			Content: ui.View(view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
