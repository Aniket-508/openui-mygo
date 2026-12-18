// Command playground edits an OpenUI program beside its live rendering: the
// four bundled examples, switchable and streamed in a line at a time, with the
// diagnostics and the host events of the response under it.
//
// It runs as a desktop window (go run ./examples/playground) and, built for
// js/wasm, in a browser: the docs site's /playground/ is this program. There
// the example follows the page's URL fragment, as #/tickets.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	p := newPlayground()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "Playground · OpenUI for MyGo", Content: ui.View(p.view),
			Width: 1280, Height: 820, MinWidth: 420, MinHeight: 480,
			UseContentSize: true,
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
