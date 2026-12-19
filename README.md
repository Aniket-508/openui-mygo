<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="media/logo-dark.png">
    <img src="media/logo-light.png" alt="OpenUI for MyGo" width="440">
  </picture>
</p>

<p align="center">
  <b>A native Go renderer for <a href="https://www.openui.com/docs/openui-lang/syntax">OpenUI Lang</a>.</b><br>
  It streams a model's answer into real <a href="https://github.com/egoist/mygo">MyGo</a> widgets, with no browser, webview or JavaScript engine.
</p>

<p align="center">
  <a href="https://github.com/Aniket-508/openui-mygo/actions/workflows/ci.yml"><img src="https://github.com/Aniket-508/openui-mygo/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/Aniket-508/openui-mygo"><img src="https://pkg.go.dev/badge/github.com/Aniket-508/openui-mygo.svg" alt="Go Reference"></a>
  <a href="https://github.com/Aniket-508/openui-mygo/releases/latest"><img src="https://img.shields.io/github/v/release/Aniket-508/openui-mygo?label=release" alt="Latest release"></a>
  <img src="https://img.shields.io/badge/go-1.27.3%2B-00add8?logo=go" alt="Go 1.27.3+">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="License: MIT"></a>
</p>

<p align="center">
  <a href="https://openui-mygo.vercel.app/playground/"><b>Playground</b></a> ·
  <a href="https://openui-mygo.vercel.app/">Docs</a> ·
  <a href="media/demo.mp4?raw=true"><b>Demo video</b></a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="examples/showcase.oui">Showcase</a>
</p>

<p align="center">
  <a href="media/demo.mp4?raw=true"><img src="media/preview.gif" alt="Native MyGo chat demo: the weekly orders chart streams in, switches to East coast, then shows the same data as a table, beside the streamed OpenUI source and its live region binding." width="820"></a>
</p>

---

## Why OpenUI for MyGo

It works like `@openuidev/react-lang`, but for MyGo desktop apps written in Go.

- ⚡ **Streams for real.** Each chunk re-renders the parsed prefix. Widget keys hold still as the program grows, so focus, typed text and the selected tab survive every update.
- 🧩 **Official components.** All 42 components of the official library, by their official names and positional signatures. `TestOfficialABI` checks every one against `@openuidev/react-ui` 0.20.6, so output written for the official prompt renders unchanged.
- 🎨 **shadcn/ui look.** The components draw in shadcn/ui's neutral zinc theme, light or dark. `openui.Theme` hands the same theme to the rest of your app, or a theme of your own restyles every component.
- 🐹 **Your own components.** Register a Go view with a typed signature on a `Library`. The parser, the LibrarySpec and the system prompt all pick it up.
- 🛡️ **Safe on untrusted output.** Programs, field values and tool results are capped at 1 MiB, a rendered tree at 4096 components and 64 levels, and undrained events and unanswered tool calls are bounded too. Links reach the host only as HTTP(S) URLs without credentials. A custom view that panics shows an error in its place and adds a diagnostic; the rest of the response keeps working.
- 📦 **Just Go.** MyGo loads the system's libraries at run time: there is no cgo, Node or JavaScript runtime to ship.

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
	light, dark := openui.Theme(false), openui.Theme(true)
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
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

Keep one `Session` per response. In your host:

- `s.Push(id, delta)` feeds each UTF-8 chunk after `id := s.Begin()`, and `s.Finish(id)` ends the stream. `s.Replace(source)` renders a complete program in one call.
- `s.DrainEvents()` returns `@ToAssistant` messages with the form's state, URLs to open and custom actions.
- `s.Diagnostics()` returns parser, validation and runtime problems for the host to show.
- `s.Err()` explains a rejected operation. `s.PushBatch(id, deltas...)` applies a frame's decoded deltas in one pass.
- Images and list thumbnails load only in `Ready`. For untrusted replies, restrict image sources with `s.SetImagePolicy`; `func(string) bool { return false }` blocks all pictures.

The components draw with the theme of the context they render in: apply `openui.Theme` to the window with `c.SetTheme`, to the response's part of it with `ui.Themed`, or start from it and change what you need.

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
		badge.Background(t.Success).TextColor(t.Background)
	case "danger":
		badge.Background(t.Danger).TextColor(t.Background)
	}
})
if err != nil {
	log.Fatal(err)
}

session := library.NewSession() // freezes the library
session.Replace(`root = Stack([TextContent("Release"), Badge("Ready", "success")])`)
prompt := library.SystemPrompt(openui.PromptOptions{}) // teaches Badge too
```

The model sees `Badge(label: string, tone?: "neutral" | "success" | "danger")`, and a `Badge` can go wherever content goes: in a `Stack`, `Card`, `TabItem` or `AccordionItem`. Register before the first `NewSession`; a library in use refuses changes with `ErrFrozen` and is then safe to share between sessions and goroutines. Key stateful widgets with `p.Key()` so their state survives streaming, and take colours from `c.Theme()` so they follow the theme.

<details>
<summary><b>All 42 components</b>, matching the official <code>openuiLibrary</code></summary>

<br>

| Group | Components |
| --- | --- |
| Layout | `Stack` `Card` `Tabs` `TabItem` `Accordion` `AccordionItem` `Steps` `StepsItem` `Separator` |
| Content | `CardHeader` `TextContent` `MarkDownRenderer` `Callout` `Image` `CodeBlock` |
| Data | `Table` `Col` `TagBlock` `Tag` `ListBlock` `ListItem` `FollowUpBlock` `FollowUpItem` |
| Charts | `BarChart` `LineChart` `HorizontalBarChart` `Series` `PieChart` |
| Forms | `Form` `FormControl` `Input` `TextArea` `Select` `SelectItem` `CheckBoxGroup` `CheckBoxItem` `RadioGroup` `RadioItem` `SwitchGroup` `SwitchItem` |
| Buttons | `Buttons` `Button` |

All 42 match `@openuidev/react-ui` 0.20.6. `Image` loads HTTP(S) pictures through MyGo's image cache, under the same rules as links, and absolute local paths.

</details>

## How streaming works

```mermaid
flowchart LR
  model[Model deltas] --> push[Session.Push]
  push --> parser[openui-lang stream<br/>completed statements cached]
  parser --> eval[openui-lang runtime<br/>evaluate with state]
  eval --> project[Project the tree<br/>path-stable keys]
  project --> view[Native MyGo widgets<br/>Session.Render]
  view -->|edits, clicks| state[(Runtime state)]
  state --> eval
  view -->|events, tool calls| host[Your host]
```

- **Incremental.** Completed statements are parsed once. The unfinished tail renders as far as it is valid. A reference to a statement that hasn't arrived yet renders nothing until it arrives.
- **Stable identity.** Widget keys come from the component's path and the statement it was written as, never from the parse revision. Caret, focus, selected tab and typed values survive every re-parse.
- **Timed actions.** Buttons act and queries run only after `Finish`. `Cancel` leaves a partial reply on screen, read-only.

## Run the demo

From the repository root:

```sh
go run ./examples/chat
```

The first build downloads dependencies. After that, the [chat example](examples/chat) runs offline with no API key. It matches prompts to four bundled programs and streams them one line at a time; the controls and calculations are live. The chat panel follows the system's light or dark appearance (`-dark` forces dark), beside an inspector showing the streamed source and the live bindings or host events.

The [playground](https://openui-mygo.vercel.app/playground/) edits the four programs beside their rendering, in your browser: it is [a MyGo app](examples/playground) compiled to WebAssembly, and `go run ./examples/playground` opens it natively.

| [Orders](examples/insights.oui) | [Sign up](examples/signup.oui) | [Tickets](examples/tickets.oui) | [Showcase](examples/showcase.oui) |
| :---: | :---: | :---: | :---: |
| [![East coast orders: 245, shown as a daily table](media/orders.png)](media/orders.png) | [![Completed sign-up form with the structured host event](media/signup.png)](media/signup.png) | [![Four demo night passes with a calculated total of $96](media/tickets.png)](media/tickets.png) | [![A launch brief with a line chart and a feedback form with both topics ticked](media/showcase.png)](media/showcase.png) |
| Choose a region: the data updates with no model call | Validation, then a typed host event | `$guests` and the total stay in sync | 38 of the 42 components in one brief |

**Stop** or **Esc** interrupts a reply, and **Replay response** starts it again. Open any `.oui` file in the [standalone renderer](examples/renderer/main.go), such as the [showcase](examples/showcase.oui):

```sh
OPENUI_FILE=examples/showcase.oui go run ./examples/renderer
```

<details>
<summary><b>Runtime and host responsibilities</b></summary>

<br>

The language itself, parsing, streaming, state, actions, queries and mutations, comes from [openui-go](https://github.com/Aniket-508/openui-go), a pure Go implementation of OpenUI Lang. This module adds the catalog, the native widgets, the theme and the safety rules a desktop host needs around model output.

- Call `s.Render(c)` in a MyGo view on the UI thread. The host owns scrolling and any loading or error indicators.
- Tools are disabled unless the host authorizes them. Name them per kind with `s.ConfigureTools(queries, mutations)`, read proposed calls with `s.DrainTools()`, run them yourself and answer each with `s.CompleteTool(id, result, err)`. Call `s.Tick(time.Now())` from a timer for queries that refresh.
- Save a response with `s.StoredMessage()` and restore it, edits included, with `s.LoadMessage(raw)`. Check for an empty result before overwriting history: `s.Err()` explains failures such as exceeding the 4 MiB storage limit.
- Apply a model's edit with `s.Update(source)` for a whole program or `s.ApplyPatch(patch)` for the changed statements; typed values and bindings are kept.
- `s.Bounds(key)` tells where the last render drew a component, by its widget key, to anchor your own interface to it.
- `go run ./examples/prompt` prints the system prompt for the built-in components, and `go run ./examples/spec` their ordered LibrarySpec. For a library with your own components, call `library.SystemPrompt(openui.PromptOptions{...})` and `library.Spec()`; `PromptOptions` adds the tools a program may call and the edit mode that answers with changed statements only.

The host owns model requests, authorization, storage and real-world effects.

</details>

<details>
<summary><b>Contributing and recording the demo</b></summary>

<br>

CI runs `go vet`, the race-enabled tests and golangci-lint (with gofumpt) on macOS, Linux and Windows. [Knope](https://knope.tech) handles versioning from the change files in `.changeset/`. See [CONTRIBUTING.md](CONTRIBUTING.md).

The [input script](examples/chat-demo.json) plays the demo through MyGo's headless tester, and the same command renders the [logos](examples/chat/mark.svg). It needs FFmpeg with libx264:

```sh
go run ./examples/chat \
  -script examples/chat-demo.json -size 1200x800 -scale 1.5 \
  -fps 24 -duration 34.5 -pointer -video media/demo.mp4 -gif media/preview.gif \
  -snap media/orders.png=6 -snap media/signup.png=16.6 \
  -snap media/tickets.png=23.7 -snap media/showcase.png=34 -logo media
```

</details>

## License

[MIT](LICENSE)
