# OpenUI for MyGo

A native Go renderer for [OpenUI Lang](https://www.openui.com/docs/openui-lang/syntax). It streams a model's answer into real [MyGo](https://github.com/egoist/mygo) widgets, with no browser, webview or JavaScript engine.

[![CI](https://github.com/Aniket-508/openui-mygo/actions/workflows/ci.yml/badge.svg)](https://github.com/Aniket-508/openui-mygo/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/Aniket-508/openui-mygo.svg)](https://pkg.go.dev/github.com/Aniket-508/openui-mygo)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

[**Watch the 34-second demo (MP4)**](media/demo.mp4?raw=true) · [Quick start](#quick-start) · [Run the demo](#run-the-demo)

[![The native MyGo chat streams an orders chart, filters it to the East coast and switches to the daily table. The inspector shows the OpenUI source and live region binding.](media/preview.gif)](media/demo.mp4?raw=true)

## Why OpenUI for MyGo

- **Native widgets.** Form fields, tabs, accordions, tables and charts are MyGo's own widgets, drawn by your Go app. Everything is Go: there is no cgo, Node or JavaScript runtime to ship.
- **Streams for real.** Each chunk re-renders the parsed prefix. Widget keys hold still as the program grows, so focus, typed text and the selected tab survive every update.
- **Official components.** All 42 components of the official library, by their official names and positional signatures. `TestOfficialABI` checks every one against `@openuidev/react-ui` 0.20.6, so output written for the official prompt renders unchanged.
- **Your own components.** Register a Go view with a typed signature on a `Library`. The parser, the LibrarySpec and the system prompt all pick it up.
- **Safe on untrusted output.** Programs, field values and tool results are capped at 1 MiB, a rendered tree at 4096 components and 64 levels, and undrained events and unanswered tool calls are bounded too. Links reach the host only as HTTP(S) URLs without credentials. A custom view that panics shows an error in its place and adds a diagnostic; the rest of the response keeps working.

## Quick start

With [Go 1.27.3 or later](https://go.dev/dl/):

```sh
go get github.com/Aniket-508/openui-mygo
```

```go
package main

import (
	"log"
	"time"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	session := openui.NewSession()
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title: "Guests", Width: 420, Height: 260,
			Content: ui.View(func(c *ui.Context) {
				ui.Scroll(c).Fill().Padding(24).Children(func() { session.Render(c) })
			}),
		})
		go stream(win, session, session.Begin())
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// stream stands in for a model: it hands the session one delta at a time,
// on the UI thread, and the window redraws after each.
func stream(win *mygo.Window, session *openui.Session, id uint64) {
	deltas := []string{
		"root = Stack([title, add])\n$count = 0\n",
		`title = TextContent("Guests: " + $count)` + "\n",
		`add = Button("Add guest", @Set($count, $count + 1))`,
	}
	for _, delta := range deltas {
		time.Sleep(400 * time.Millisecond)
		win.Update(func() { session.Push(id, delta) })
	}
	win.Update(func() { session.Finish(id) })
}
```

MyGo loads the system's libraries at run time. On Linux it draws text with Pango and Cairo, which desktop distributions have; macOS and Windows need nothing extra.

## Embed it in a MyGo app

- Create one `openui.NewSession()` per response. Call `s.Replace(source)` for a complete program, or `id := s.Begin()`, `s.Push(id, delta)` for each UTF-8 chunk, then `s.Finish(id)`. Buttons act and queries run only after `Finish`; `s.Cancel(id)` leaves a partial reply on screen, read-only.
- Call `s.Render(c)` in a MyGo view on the UI thread. The host owns scrolling and displays `s.Diagnostics()`.
- Read `s.DrainEvents()` after interactions: `@ToAssistant` messages with the form's state, URLs to open and custom actions. The host decides which data to send or URLs to open.
- Tools are disabled unless the host authorizes them. Name them per kind with `s.ConfigureTools(queries, mutations)`, read proposed calls with `s.DrainTools()`, run them yourself and answer each with `s.CompleteTool(id, result, err)`. Call `s.Tick(time.Now())` from a timer for queries that refresh.
- Save a response with `s.StoredMessage()` and restore it, edits included, with `s.LoadMessage(raw)`.
- Apply a model's edit with `s.Update(source)` for a whole program or `s.ApplyPatch(patch)` for the changed statements; typed values and bindings are kept.

## Custom components

```go
library := openui.NewLibrary()
err := library.Register(openui.ComponentDef{
	Name:        "Badge",
	Description: "A short status label.",
	Params: []openui.Param{
		openui.Required("label", openui.String()),
		openui.Optional("tone", openui.Enum("neutral", "success", "danger")).Default("neutral"),
	},
}, func(c *ui.Context, p openui.Props) {
	t := c.Theme()
	badge := ui.Badge(c, p.String("label"))
	switch p.String("tone") {
	case "success":
		badge.Background(t.Success).TextColor(t.AccentText)
	case "danger":
		badge.Background(t.Danger).TextColor(t.AccentText)
	}
})
if err != nil {
	log.Fatal(err)
}

session := library.NewSession() // freezes the library
session.Replace(`root = Stack([TextContent("Release"), Badge("Ready", "success")])`)
prompt := library.SystemPrompt(openui.PromptOptions{}) // teaches Badge too
```

The model sees `Badge(label: string, tone?: "neutral" | "success" | "danger")`, and a `Badge` can go wherever content goes: in a `Stack`, `Card`, `TabItem` or `AccordionItem`. Register before the first `NewSession`; a library in use refuses changes with `ErrFrozen` and is then safe to share between sessions and goroutines. Key stateful widgets with `p.Key()` so their state survives streaming.

## Components

All 42 match the official `openuiLibrary` of `@openuidev/react-ui` 0.20.6.

| Group | Components |
| --- | --- |
| Layout | `Stack` `Card` `Tabs` `TabItem` `Accordion` `AccordionItem` `Steps` `StepsItem` `Separator` |
| Content | `CardHeader` `TextContent` `MarkDownRenderer` `Callout` `Image` `CodeBlock` |
| Data | `Table` `Col` `TagBlock` `Tag` `ListBlock` `ListItem` `FollowUpBlock` `FollowUpItem` |
| Charts | `BarChart` `LineChart` `HorizontalBarChart` `Series` `PieChart` |
| Forms | `Form` `FormControl` `Input` `TextArea` `Select` `SelectItem` `CheckBoxGroup` `CheckBoxItem` `RadioGroup` `RadioItem` `SwitchGroup` `SwitchItem` |
| Buttons | `Buttons` `Button` |

`Image` loads HTTP(S) pictures through MyGo's image cache, under the same rules as links, and absolute local paths.

## System prompt

`go run ./examples/prompt` prints the system prompt that teaches a model the built-in components, and `go run ./examples/spec` their ordered LibrarySpec. For a library with your own components, call `library.SystemPrompt(openui.PromptOptions{...})` and `library.Spec()`. `PromptOptions` adds the tools a program may call and the edit mode that answers with changed statements only.

The language itself, parsing, streaming, state, actions, queries and mutations, comes from [openui-go](https://github.com/Aniket-508/openui-go), a pure Go implementation of OpenUI Lang. This module adds the catalog, the native widgets and the safety rules a desktop host needs around model output.

## Run the demo

From the repository root:

```sh
go run ./examples/chat
```

The first build downloads dependencies. After that, the [chat example](examples/chat) runs offline with no API key. It matches prompts to four bundled programs and streams them one line at a time. The controls and calculations are live. No model, registration service or checkout is connected.

| [Orders](examples/insights.oui) | [Sign up](examples/signup.oui) | [Tickets](examples/tickets.oui) | [Showcase](examples/showcase.oui) |
| --- | --- | --- | --- |
| [![East coast selected, with 245 orders and a five-day bar chart](media/orders.png)](media/orders.png) | [![Completed sign-up form and the structured event received by the host](media/signup.png)](media/signup.png) | [![Four demo night passes at $24 each, with the total and live guest count](media/tickets.png)](media/tickets.png) | [![A launch brief with a line chart, five tabs and a feedback form with both topics ticked](media/showcase.png)](media/showcase.png) |
| **0:00** · Choose **East coast**. The total changes from 421 to 245. Choose **Table** to see the daily counts. | **0:08** · Type “Make a signup form.” Submit it empty, then fill it in. The inspector shows the submitted fields. | **0:18** · Choose **Tickets**, add two guests and confirm. Watch `$guests` reach 4 and the total reach $96. | **0:24** · Choose **Showcase**. Open a note in the accordion, then tick a topic in the feedback form. |

Click a screenshot to enlarge it or a heading to read the program. **Stop** or **Esc** interrupts a reply. **Replay response** starts it again.

The showcase uses 38 of the 42 components. Open it, or any `.oui` file, in the [standalone renderer](examples/renderer/main.go):

```sh
OPENUI_FILE=examples/showcase.oui go run ./examples/renderer
```

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) for checks, regenerating the official golden and the media, and releases.

## License

[MIT](LICENSE)
