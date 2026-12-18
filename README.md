# OpenUI for MyGo

Stream [OpenUI Lang](https://www.openui.com/docs/openui-lang/syntax) into a Go desktop app. [MyGo](https://github.com/egoist/mygo) draws the form fields, buttons, tables and charts as native widgets. Change the region in the chat and the chart updates locally, without a second model call.

[**Watch the 25-second demo (MP4)**](media/demo.mp4?raw=true) · [Run it locally](#run-it-locally) · [Record the walkthrough](#record-the-walkthrough)

[![The native MyGo chat streams an orders chart, filters it to the East coast and switches to the daily table. The inspector shows the OpenUI source and live region binding.](media/preview.gif)](media/demo.mp4?raw=true)

## Run it locally

With [Go 1.27.3 or later](https://go.dev/dl/), run this from the repository root:

```sh
go run ./examples/chat
```

The first build downloads dependencies. After that, the [chat example](examples/chat) runs offline with no API key. It matches prompts to three bundled programs and streams them one line at a time. The controls and calculations are live. No model, registration service or checkout is connected.

| [Orders](examples/insights.oui) | [Sign up](examples/signup.oui) | [Tickets](examples/tickets.oui) |
| --- | --- | --- |
| [![East coast selected, with 245 orders and a five-day bar chart](media/orders.png)](media/orders.png) | [![Completed signup form and the structured event received by the host](media/signup.png)](media/signup.png) | [![Four demo night passes at $24 each, with the total and live guest count](media/tickets.png)](media/tickets.png) |
| **0:00** · Choose **East coast**. The total changes from 421 to 245. Choose **Table** to see the daily counts. | **0:08** · Type “Make a signup form.” Submit it empty, then fill it in. The inspector shows the submitted fields. | **0:18** · Choose **Tickets**, add two guests and confirm. Watch `$guests` reach 4 and the total reach $96. |

Click a screenshot to enlarge it or a heading to read the program. **Stop** or **Esc** interrupts a reply. **Replay response** starts it again.

## Try your own program

Choose **Copy source** in the chat, save it as a `.oui` file, then pass its path to the [standalone renderer](examples/renderer/main.go):

```sh
OPENUI_FILE=examples/tickets.oui go run ./examples/renderer
```

Here’s a smaller ticket calculator you can save and run:

```text
root = Stack([total, add])
$guests = 2
total = TextContent("Total: $" + $guests * 24, "large-heavy")
add = Button("Add guest", @Set($guests, $guests + 1))
```

## Embed it in a MyGo app

- Create one `openui.NewSession()` per response. Call `s.Replace(source)` for a complete program, or `id := s.Begin()`, `s.Push(id, delta)` for each UTF-8 chunk, then `s.Finish(id)`.
- Call `s.Render(c)` in a MyGo view on the UI thread. The host owns scrolling and displays `s.Diagnostics()`.
- Read `s.DrainEvents()` after interactions. The host decides which data to send or URLs to open. Tools are disabled unless the host authorizes them.
- Tools are named per kind with `s.ConfigureTools(queries, mutations)`. Read proposed calls with `s.DrainTools()`, run them yourself, and answer each with `s.CompleteTool(id, result, err)`. Call `s.Tick(time.Now())` from a timer for queries that refresh.
- Save a response with `s.StoredMessage()` and restore it, edits included, with `s.LoadMessage(raw)`.

The [component catalog](catalog.go) defines 16 components. Run `go run ./examples/spec` to export their ordered LibrarySpec, and `go run ./examples/prompt` to print the system prompt that teaches a model to use them. The language itself, parsing, streaming, state, actions, queries and mutations, comes from [openui-go](https://github.com/Aniket-508/openui-go), a pure Go implementation of OpenUI Lang. Everything is Go: rendering needs no browser, webview, JavaScript engine or Node installation.

## Record the walkthrough

The [walkthrough](examples/chat/demo.go) drives the same chat view with MyGo’s headless tester. It clicks the controls, types into the composer and form, and checks the visible results before saving the screenshots. The GIF loops the opening orders sequence.

With [FFmpeg](https://ffmpeg.org/download.html) and its `libx264` encoder installed, regenerate all five files:

```sh
go run ./examples/chat -demo media
```

For one screenshot of the initial **All stores** view, no FFmpeg is needed:

```sh
go run ./examples/chat -snap all-stores.png
```

MyGo’s [markdown-chat](https://github.com/egoist/mygo/tree/v0.11.1/examples/markdown-chat) and [chat-glow](https://github.com/egoist/mygo/tree/v0.11.1/examples/chat-glow) examples show the streaming and composer patterns behind this demo. All media here comes from this repository’s OpenUI chat app.
