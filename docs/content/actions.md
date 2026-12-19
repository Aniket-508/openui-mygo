---
title: Actions and tools
description: Buttons change local state on their own; events, validated forms and tool calls go to your host.
sidebar:
  icon: mouse-pointer-click
---

## Actions

| Action | Effect |
| --- | --- |
| `@Set($guests, $guests + 1)` | Updates local state and redraws. |
| `@Reset($guests)` | Restores the declared default, or `null`. |
| `@ToAssistant(message, context)` | Queues a `continue_conversation` event; `context` goes in `params.context`. |
| `@OpenUrl(url)` | Queues an `open_url` event with `params.url`. Only HTTP(S) URLs with a host and no credentials pass; others add an `unsafe-url` diagnostic. |
| `@Run(statement)` | Asks the host to run a `Query` or `Mutation`. |

Chain steps with `Action([...])`; they run in order. A button without an action is disabled, and buttons act only once the reply is finished. Nothing reaches the outside world by itself: an event is a request for your host.

## Read events

Drain the queue after `Render`, in the same view:

```go
for _, e := range session.DrainEvents() {
	switch e.Type {
	case "continue_conversation":
		send(e.HumanFriendlyMessage, e.Params["context"], e.FormState) // your model call
	case "open_url":
		c.OpenURL(e.Params["url"].(string))
	}
}
```

Outside a form, `FormState` is the page's state: its `$variables` and loose fields. The <a href="/playground/#/tickets" data-astro-reload>ticket example</a>'s **Confirm selection** after two **Add guest** presses sends:

```json
{
  "type": "continue_conversation",
  "humanFriendlyMessage": "Passes selected: 4",
  "params": {},
  "formState": { "$guests": 4 }
}
```

The queue holds 256 events; past that, actions stop with an `event-limit` diagnostic until you drain it. Events come from model output: check permissions and revalidate data before acting on one.

## Validate a form

Open the <a href="/playground/#/signup" data-astro-reload>sign-up example</a> and paste this in. Press **Submit** empty, then with `ada`, then with `ada@example.com`.

```text signup.oui
root = Stack([form])
form = Form("signup", actions, [emailField])
emailField = FormControl("Email", emailInput)
emailInput = Input("email", "you@example.com", "email", {required: true, email: true})
actions = Buttons([submitBtn, cancelBtn])
submitBtn = Button("Submit", @ToAssistant("Sign me up"), "primary")
cancelBtn = Button("Cancel", @ToAssistant("Cancel sign up"), "secondary")
```

The first press shows "This field is required." under the field, the second "Please enter a valid email.", and the third queues:

```json
{
  "type": "continue_conversation",
  "humanFriendlyMessage": "Sign me up",
  "params": {},
  "formName": "signup",
  "formState": {
    "signup": {
      "email": { "componentType": "input", "value": "ada@example.com" }
    }
  }
}
```

In a form, `FormState` holds just that form, by field name. A primary button validates the fields before it talks to the assistant, runs a mutation or a custom action; if a field fails, it takes the focus and nothing runs. Secondary and tertiary buttons don't validate, so **Cancel** always sends. Return in a single-line field presses the form's first validating button. `Form` takes the buttons before the fields; form names, and field names within a form, must be unique.

### Rules

Rules go in a field's `rules` argument and run in order; the first failure shows. Empty values fail only `required`.

| Rule | Passes when |
| --- | --- |
| `required: true` | Not empty. A check-box group with nothing checked is empty. |
| `email: true` | One `@`, text before it, a dot in the domain, no spaces. The `"email"` input type doesn't check this. |
| `url: true` | An absolute URL, as `https://example.com`. |
| `numeric: true` | Reads as a number, as JavaScript's `parseFloat`: `"12abc"` passes. Check the rest in your host. |
| `min`, `max` | A number within the inclusive bounds. |
| `minLength`, `maxLength` | A length in UTF-16 code units within the bounds. |
| `pattern` | A JavaScript pattern matches. Anchor it: `"^[0-9]{5}$"`. One Go's RE2 can't run, with lookaround or backreferences, passes, as an invalid one does in JavaScript. |

### Drive a form from Go

`Edit(statement, value)`, `SetChecked(statement, item, checked)` and `Press(statement)` act on the field or button written as that statement, as a user would; a press can still fail validation. `State()` returns the `$variables` and edited fields. Tests use them to fill a reply without a window:

```go
s.Edit("emailInput", "ada@example.com")
s.Press("submitBtn")
events := s.DrainEvents() // the event above
```

## Run tools

Tools are off until the host allows them, by name and per kind. This program asks a `save` mutation to store a note:

```text note.oui
root = Stack([field, saveBtn])
$note = ""
field = FormControl("Note", noteInput)
noteInput = Input("note", "Write a note", "text", null, $note)
save = Mutation("save", {text: $note})
saveBtn = Button("Save", Action([@Run(save), @ToAssistant("Note saved"), @Reset($note)]))
```

1. `ConfigureTools(queries, mutations)` sets the allowlists for the replies that follow: here `s.ConfigureTools(nil, []string{"save"})`. A call to any other tool fails at once with a `tool-not-found` diagnostic, and your host never sees it.
2. `DrainTools()` returns the calls awaiting you, each a `ToolRequest` with `ID`, `Kind` (`"query"` or `"mutation"`), `Name` and `Args` as JSON. Check the user's permissions and the arguments before you run one.
3. `CompleteTool(id, result, err)` answers it. A stale or duplicate answer returns `false` with `s.Err()` code `stale-tool`. A result that cannot be encoded, parsed, or fit in 1 MiB completes the call as a failure: the method returns `true`, releases the slot and reports `tool-error` in `Diagnostics`. A failed mutation does not resume its remaining steps.

```go
for _, call := range session.DrainTools() {
	result, err := run(call.Kind, call.Name, call.Args) // your code
	session.CompleteTool(call.ID, result, err)
}
```

Steps after a mutation wait for it. With a result, the note is sent and cleared; with an error, the rest of the plan stops, the note keeps its text, and a `tool-error` diagnostic names the mutation.

A `Query` runs once the stream finishes and again when its arguments change. Its third argument is the value shown until the first result, the fourth a refresh interval in seconds:

```text orders.oui
root = Stack([total])
data = Query("orders", {region: "east"}, {count: 0}, 30)
total = TextContent("Orders: " + data.count)
```

For timed refreshes, call `s.Tick(time.Now())` from a timer: each due query comes back from `DrainTools`. Answers are timed with the same clock. At most 64 calls wait for answers at once.

Teach the model your tools with `PromptOptions.Tools` in the [system prompt](/system-prompt), and authorize the same ones with `ConfigureTools`.
