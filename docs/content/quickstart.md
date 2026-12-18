---
title: Quickstart
description: Create a Go module and a MyGo window that renders OpenUI Lang in shadcn/ui's theme.
sidebar:
  icon: terminal
---

You need [Go 1.27.3 or later](https://go.dev/dl/). No cgo, Node or API key. On Linux, MyGo draws text with Pango and Cairo; desktop distributions have them, and a container needs `libpangocairo-1.0-0` and a font.

## Create the module

```sh
mkdir guests
cd guests
go mod init example.com/guests
go get github.com/Aniket-508/openui-mygo@v0.2.0
```

## Write the app

Create `main.go`:

```go main.go
package main

import (
	"log"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const reply = `root = Stack([title, add])
$count = 0
title = TextContent("Guests: " + $count)
add = Button("Add guest", @Set($count, $count + 1))`

func main() {
	session := openui.NewSession()
	session.Replace(reply)
	light, dark := openui.Theme(false), openui.Theme(true)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "Guests", Width: 420, Height: 260,
			Content: ui.View(func(c *ui.Context) {
				// shadcn/ui's neutral theme, light or dark as the system is.
				if c.Theme().Dark {
					c.SetTheme(dark)
				} else {
					c.SetTheme(light)
				}
				ui.Scroll(c).Fill().Padding(24).Children(func() { session.Render(c) })
			}),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

`openui.Theme` is the look the components are designed in. Before `SetTheme`, the context's theme is the system's, so the view picks light or dark from it. See [Theme](/theme).

## Run it

```sh
go mod tidy
go run .
```

A window opens. Press **Add guest** and the count goes from 0 to 1, with no network request. `Replace` mounts a complete reply in one call; to show one as it generates, [stream it](/streaming).

## Try the examples

The <a href="/playground/" data-astro-reload>playground</a> is a MyGo app compiled to WebAssembly: the editor, the preview and the event log are all native widgets on a canvas.

| Example | Do this | You should see |
| --- | --- | --- |
| <a href="/playground/#/insights" data-astro-reload>Orders</a> | Pick **East coast**, then **Table**. | The total drops from 421 to 245. The chart and table share the data. |
| <a href="/playground/#/signup" data-astro-reload>Sign up</a> | Submit empty, then fill in a name and an email. | The first submit fails validation. The second sends an event. |
| <a href="/playground/#/tickets" data-astro-reload>Tickets</a> | Add two guests, then confirm. | The total reaches \$96. The source still says `$guests = 2`; the event carries `"$guests": 4`. |
| <a href="/playground/#/showcase" data-astro-reload>Showcase</a> | Open the tabs and the accordion. | 38 of the 42 components in one launch brief. |

The same examples run natively from the repository:

```sh
git clone https://github.com/Aniket-508/openui-mygo.git
cd openui-mygo
go run ./examples/playground
```

`go run ./examples/chat` streams the four replies line by line into a chat, offline. To open one program on its own:

```sh
OPENUI_FILE=examples/tickets.oui go run ./examples/renderer
```

The file is read once at startup. Without `OPENUI_FILE` you get the sign-up form.
