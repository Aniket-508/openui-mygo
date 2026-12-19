---
title: Embed a response
description: Keep a Session per reply in your MyGo app, render it in your own layout and handle what it reports.
sidebar:
  icon: panels-top-left
---

## Keep a session per reply

A `Session` owns one mounted reply: its program, its state and the user's input. Keep it in your app's state, render it from your view, and read its events after rendering:

```go main.go
package main

import (
	"log"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type app struct {
	reply    *openui.Session
	theme    *ui.Theme
	accepted bool
}

func (a *app) view(c *ui.Context) {
	if a.accepted {
		ui.Text(c, "Accepted")
		return
	}
	ui.Themed(c, a.theme).Fill().Padding(24).Children(func() {
		a.reply.Render(c)
	})
	for _, e := range a.reply.DrainEvents() {
		a.accepted = a.accepted || e.HumanFriendlyMessage == "Accepted"
	}
}

func main() {
	a := &app{reply: openui.NewSession(), theme: openui.Theme(false)}
	a.reply.Replace(`root = Stack([confirm])
confirm = Button("Accept", @ToAssistant("Accepted"))`)
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{Title: "Review", Width: 400, Height: 240, Content: ui.View(a.view)})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
```

Press **Accept** and the window says "Accepted". `Render` handles the press and asks for another frame, so the event is there to drain right after it. Your code decides what an event does: model output is never permission for a real transaction.

- Use a session on MyGo's UI thread, and never copy it. From another goroutine, go through `Window.Update`, as in [Stream a response](/streaming#push-from-a-goroutine).
- `Render` builds the reply in the caller's layout. Your view owns scrolling and any loading or error indicators.
- `Replace` mounts a complete reply and drops what the user typed. It returns `true` when the source was accepted, even when statements fail, so check `Diagnostics`.
- Keep one session per reply in a list and find it by a stable ID, not an index, so a reply keeps its state as others arrive.
- `openui.Theme` gives the reply shadcn/ui's look, here only inside `ui.Themed`. See [Theme](/theme).

### Control image access

`session.SetImagePolicy(func(src string) bool { return false })` disables image loads, including list thumbnails. The predicate receives the original source on the UI thread; keep it fast. It can restrict but not bypass the built-in rules. The policy persists across replies; pass `nil` to restore the defaults.

### Handle rejected operations

After a session operation returns `false`, check `session.Err()` immediately. Use `errors.As` with `*openui.OperationError` to inspect `Code` and `Message`. For example, `stale-stream` means a newer reply has replaced the stream; `source-limit` means the source exceeded 1 MiB. A successful operation clears the error. An accepted program may still have diagnostics.

## Show diagnostics

`Diagnostics()` lists recoverable problems: parser errors, invalid arguments, components this catalog lacks, tool failures and limits. The list clears as the problems go away.

```go
for _, d := range session.Diagnostics() {
	log.Printf("%s %s: %s (statement %q, hint %q)", d.Source, d.Code, d.Message, d.StatementID, d.Hint)
}
```

| Field | |
| --- | --- |
| `Source` | `parser`, `runtime`, `renderer`, or the tool kind: `query`, `mutation` |
| `Code` | Stable, such as `unknown-component`, `invalid-data`, `tool-error`, `component-limit` |
| `StatementID` | The statement it is about, when there is one |
| `Hint` | What would fix it, when the parser knows |

While a reply streams, a statement that hasn't arrived yet is no error: show diagnostics once it is finished. A custom view that panics shows an error in its place and adds a `view-panic` diagnostic; the rest of the reply keeps working.

## Save and restore

`StoredMessage()` writes the program with what the user changed: typed values, choices and `$variables`. `LoadMessage(raw)` mounts it again in another session:

```go
raw := session.StoredMessage() // private: it holds what the user typed
if raw == "" {
	log.Print(session.Err()) // do not overwrite earlier history
	return
}
restored := openui.NewSession()
if !restored.LoadMessage(raw) {
	log.Print(restored.Diagnostics()) // incompatible-library, invalid-message
}
```

A message loads only into the same library and version. Registering a [custom component](/custom-components) or changing its defaults changes the version. A reply saved mid-stream loads read-only. The serialized source and state together must fit in 4 MiB; `StoredMessage` returns an empty string with error code `message-limit` above that limit.

## Edit a finished reply

Two calls change a finished (`Ready`) reply and keep the user's input and bindings. A rejected edit leaves the existing reply and pending calls intact. If a selected option disappears, its value is cleared:

- `Update(source)` swaps in the whole new program. Pending tool calls and suspended actions are dropped, since an edit can give a statement another meaning.
- `ApplyPatch(patch)` merges a model's edit by statement name: a statement in the patch replaces the one of that name in place, a new one is appended, and `name = null` deletes one. Statements `root` no longer reaches are dropped.

```go
session.Replace(`root = Stack([title, name])
title = TextContent("Profile")
name = Input("name", "Your name")`)
session.Edit("name", "Ada") // as if the user typed it
session.ApplyPatch(`title = TextContent("Your profile")`)
// The title changed; the field still holds "Ada".
```

`PromptOptions{EditMode: true}` teaches the model to answer with changed statements only. See [System prompt](/system-prompt).

`Edit`, `Press` and `SetChecked` drive a reply by statement ID, as a user would: a test, a script or an accessibility tool can fill a form without the pointer.

## Find a component on screen

`Bounds(key)` returns where the last `Render` drew a component, in window DIPs, and whether it showed. Anchor your own interface to it, as a guided tour does, or point a script's input at it.

```go
// After session.Render(c), in the same view:
if box, ok := session.Bounds(key); ok {
	ui.Overlay(c, func() {
		ui.Text(c, "Pick a region first").Absolute().Left(box.X).Top(box.Y + box.H + 8)
	})
}
```

The key is the component's widget key: `Props.Key()` in a [custom view](/custom-components), or its path, as `/Stack:root:0/children/FormControl:filters:0/input/Select:picker:0`, which the chat demo's input script taps. A field's box is its control's; a `TabItem`, `AccordionItem` or `SelectItem` has its trigger's while it shows.
