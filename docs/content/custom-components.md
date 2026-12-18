---
title: Custom components
description: Register a Go view the model can call by name, with a typed signature that reaches the parser, the spec and the prompt.
sidebar:
  icon: puzzle
---

## Register a view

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
session.Replace(`root = Stack([status, start])
$status = "Ready"
status = Badge($status, "success")
start = Button("Start", @Set($status, "Running"))`)
```

Press **Start** and the badge changes from **Ready** to **Running**. The model only names `Badge` and its arguments; your Go code draws it. It sees the signature `Badge(label: string, tone?: "neutral" | "success" | "danger")`, and a `Badge` can go wherever content goes: in a `Stack`, `Card`, `TabItem` or `AccordionItem`. The playground can't run this, since it has only the built-in components.

## Signatures

A `ComponentDef` is the component's name, the description the model reads, and its `Param`s in positional order. `Required` and `Optional` make one; `Default` sets the value a view reads when the argument is missing or invalid. The types:

| Type | Accepts |
| --- | --- |
| `String()`, `Number()`, `Bool()` | A plain value |
| `Enum("a", "b")` | One of the strings, listed in this order in the prompt |
| `List(t)` | `[a, b]` of `t` |
| `Object(params...)` | An object with these fields; other keys pass unchecked |
| `Record(t)` | An object with any keys whose values are `t` |
| `Union(types...)` | Any of them |
| `Components("Buttons")` | A child slot of known components, or of the component itself; wrap it in `List` for several. Only a component's own params can be slots. |

`Action()`, `Binding(t)` and `Any()` are for the built-ins, which run actions, write two-way `$bindings` and take unchecked cells. A custom view reads data: it can't run an action or write a binding, while built-in buttons and inputs change the state it reads.

Registration fails, leaving the library as it was, when:

- the name isn't an identifier starting with an uppercase letter, OpenUI Lang reserves it, or a component already has it;
- two params share a name, a required param follows an optional one, or a default doesn't match its type;
- a param isn't plain data or a child slot, or a slot names an unknown component.

The param order is the component's ABI: `Badge("Ready", "success")` sets `label`, then `tone`, in every stored reply. Append new params; never move one.

## Read props

`Props` are one occurrence's evaluated arguments: expressions, rules and actions never reach a view.

- `String`, `Number`, `Bool`, `Strings` and `Numbers` read an argument, or its default, or the zero value. `Numbers` gives `NaN` for an item that isn't a finite number, so a chart can leave a gap.
- `Value(name)` returns the `openuilang.Value` for anything else, such as an object.
- `Children(name)` draws the components in a child slot, in order.
- While a reply streams, an argument may not have arrived yet.

```go
err := library.Register(openui.ComponentDef{
	Name: "Panel", Description: "A titled group of buttons.",
	Params: []openui.Param{
		openui.Required("title", openui.String()),
		openui.Required("actions", openui.Components("Buttons")),
	},
}, func(c *ui.Context, p openui.Props) {
	ui.Column(c).Gap(8).Children(func() {
		ui.Text(c, p.String("title")).FontWeight(600)
		p.Children("actions")
	})
})
```

Take colours and sizes from `c.Theme()`, so the view follows [the theme](/theme) as the built-ins do. A view that panics shows an error in its place and adds a `view-panic` diagnostic; the rest of the reply keeps working.

## Keys

`p.Key()` is the occurrence's stable widget key. It holds still while the reply streams in and when the model edits a sibling, and differs between two occurrences of the same component. Key the stateful widgets a view builds from it, so their state survives every re-parse:

```go
func(c *ui.Context, p openui.Props) {
	// The scroll offset lives under the component's key.
	ui.Scroll(c.Key(p.Key())).MaxHeight(160).Children(func() {
		ui.Text(c, p.String("text")).Font("monospace").Selectable()
	})
}
```

`Session.Bounds(p.Key())` tells your host where the occurrence was drawn. See [Embed a response](/embedding#find-a-component-on-screen).

## Freeze and share

Register before the first `NewSession`. A library in use is frozen: `Register` returns `ErrFrozen`, since its sessions read programs against the catalog as it was.

```go
if err := library.Register(def, view); errors.Is(err, openui.ErrFrozen) {
	// make a new library instead
}
```

A frozen library is immutable and safe to share between sessions and goroutines. Registering components changes the library's version, so a [stored reply](/embedding#save-and-restore) loads only into a library with the same components.

## Teach the model

`library.SystemPrompt(openui.PromptOptions{})` teaches your components with the built-ins, and `library.Spec()` returns the ordered LibrarySpec, custom components included, for a host that checks programs or builds its own prompt. See [System prompt](/system-prompt).
