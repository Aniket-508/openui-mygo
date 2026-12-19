---
title: Stream a response
description: Feed a reply to a Session as it arrives, keep widget state across re-parses, and stop or replace a stream.
sidebar:
  icon: radio
---

## Stream a reply

```go
s := openui.NewSession()
id := s.Begin()
s.Push(id, "root = Stack([title, detail])\n")
s.Push(id, "title = TextContent(\"Weekly orders\")\n")
s.Push(id, "detail = TextContent(\"East")
s.Push(id, " coast: 245\")\n")
s.Finish(id)
```

`Begin` clears the previous reply and returns the stream's token. Each `Push` takes the next decoded UTF-8 delta, not the reply so far and not a JSON envelope, and re-parses: completed statements are parsed once, and the unfinished tail renders as far as it is valid. Chunks can split a statement anywhere. `Finish` checks the whole program and turns the buttons on.

Prompt the model to write `root` first and refer to content by name, as the [system prompt](/system-prompt) does. `title` draws before `detail` arrives; a reference to a statement that hasn't arrived renders nothing until it does.

## Push from a goroutine

A session belongs to MyGo's UI thread. Read the model's stream on its own goroutine and hand each delta over with `Window.Update`, which runs the function on the UI thread and redraws the window:

```go
// stream feeds a model's deltas to the session. Call it as
// go stream(win, session, session.Begin(), deltas) from the UI thread.
func stream(win *mygo.Window, session *openui.Session, id uint64, deltas <-chan string) {
	for delta := range deltas {
		win.Update(func() { session.Push(id, delta) })
	}
	win.Update(func() { session.Finish(id) })
}
```

If tokens arrive faster than frames, collect the decoded deltas for one frame and call `s.PushBatch(id, deltas...)` on the UI thread. It renders the combined prefix once. Each delta must be valid UTF-8; a bad batch cancels the stream without applying a partial batch. `s.Err()` explains a rejected push.

## Stable keys

Widget keys are paths: the parent's key, the slot, and the element's identity, which is the statement it was written as, or for an element written inline what it is about, a field's `name` or a tab's `value`. They never depend on the parse. So the caret, the focus, the chosen tab and typed values survive every push: a user can type in a field while the rest of the form streams in below it, and keep what they typed.

The same keys keep state through `Update` and `ApplyPatch` when the model edits a finished reply or a sibling (see [Embed a response](/embedding#edit-a-finished-reply)). A custom view keys its own stateful widgets with [`Props.Key`](/custom-components#keys).

## Phases

| Phase | Entered by | Fields | Buttons, links and tools |
| --- | --- | --- | --- |
| `Idle` | `NewSession` | none | Off |
| `Streaming` | `Begin()` | Editable | Off |
| `Ready` | `Finish(id)`, `Replace`, `LoadMessage` | Editable | On |
| `Cancelled` | `Cancel(id)`, a limit, invalid UTF-8 | Read-only | Off |

Read it with `s.Phase()`. Pictures load and queries run only once the reply is `Ready`, so half an address or half a tool call never leaves the app.

## Stop and restart

`Cancel(id)` leaves what arrived on screen, read-only. To replay, `Begin` again and push from the start.

Keep the token with the request that streams. Once a newer `Begin` runs, `Push`, `Finish` and `Cancel` with the old token return `false` and can't touch the new reply, so a slow request that is still delivering text does no harm.

## Limits

A reply is at most 1 MiB of source. Going over cancels it with a `source-limit` diagnostic, and `Push` returns `false`; stop feeding a stream once it does. `Finish` returning `true` means the stream ended, not that every statement was valid: check [`Diagnostics`](/embedding#show-diagnostics).
