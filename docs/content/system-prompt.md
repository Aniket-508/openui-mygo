---
title: System prompt
description: The prompt that teaches a model this catalog, with your components and tools, and the LibrarySpec behind it.
sidebar:
  icon: message-square-text
---

The model needs to know the language and the components to write a reply this renderer can draw. The prompt and the parser are built from the same catalog, so they can't disagree.

## Print it

```sh
go run ./examples/prompt > system-prompt.txt
```

From Go, `openui.SystemPrompt()` returns the same text for the built-in components. It teaches:

- the syntax: one statement per line, positional arguments, `root = Stack(...)` first;
- every component's signature and description, as in the [reference](/components);
- `$variables` with `@Set` and `@Reset`, and the built-in functions (`@Count`, `@Sum`, `@Each`, …);
- actions, hoisting and streaming order;
- the sign-up and orders programs as examples;
- this renderer's rules: give every button an action, since one without is disabled (upstream sends its label instead); name forms and their fields uniquely; give a cancel button the `secondary` or `tertiary` variant, since a primary one validates.

Send it as the system message of every request whose reply you render. Keep model keys and tool authorization on your server.

## Your components and tools

`Library.SystemPrompt` teaches a library's [custom components](/custom-components) too. `PromptOptions` adds what a reply may do beyond the catalog:

```go
schema, err := openuilang.ParseJSON([]byte(`{"type": "object", "properties": {"region": {"type": "string"}}, "required": ["region"]}`))
if err != nil {
	log.Fatal(err)
}
prompt := library.SystemPrompt(openui.PromptOptions{
	Tools: []openuilang.Tool{{
		Name:        "orders",
		Description: "Count this week's orders in a region.",
		InputSchema: schema,
	}},
	EditMode: true,
})
```

- `Tools` lists the tools a program may call. With tools, the prompt also teaches `Query`, `Mutation`, `@Run`, interactive filters and forms that write data. Pass only tools you also allow with [`ConfigureTools`](/actions#run-tools): the prompt is a description, the allowlist is the permission.
- `EditMode` teaches answering an edit with the changed statements only, which [`ApplyPatch`](/embedding#edit-a-finished-reply) merges.

`openuilang` is `github.com/Aniket-508/openui-go/openui-lang`. `ParseJSON` keeps the schema's property order, which the prompt shows as the argument order: `orders(region: string)`.

## The LibrarySpec

```sh
go run ./examples/spec > library.json
```

`openui.LibrarySpec()`, or `library.Spec()` with custom components, returns the versioned LibrarySpec: `components` holds each signature and description, `schema` the JSON Schema of every component's arguments, which the parser checks programs against. Hosts in other languages can build a prompt from it with `generateSystemPrompt` from `@openuidev/lang-core`, or validate programs.

Keep its key order intact when you transport it: a component's property order is its argument order.
