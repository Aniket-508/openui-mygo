# Changelog

All notable changes to `github.com/Aniket-508/openui-mygo` are recorded here.
Releases are prepared by [Knope](https://knope.tech) from the change files in
`.changeset/`.

## 0.3.0 (2026-12-19)

### Minor changes

#### Safer interactions, batched streaming and image controls

`Session.PushBatch` applies several deltas at once. `Session.Err` explains a rejected operation. A rejected edit keeps the current reply and pending calls. Invalid tool results finish as failures rather than leaving actions waiting. Check for an empty `StoredMessage` before overwriting history: messages over 4 MiB cannot be saved.

Images and thumbnails wait for a finished response and respect `Session.SetImagePolicy`. Large replies share a limit of 4096 tags, table cells and chart values. Tables format visible cells only and charts reuse prepared data between frames.

Custom libraries now take ownership of their definitions and include defaults in their version. Saved replies from earlier custom library versions must be regenerated. The built-in library version is unchanged.

## 0.2.0 (2026-12-18)

### Fixes

#### Built on openui-go v0.3.0

The language core now bounds evaluation on any input, streams long replies
in close to linear time, and hands out copies of state and events, so a
hostile or very long model reply can no longer stall the app.

### Minor changes

#### The components take shadcn/ui's look, and `openui.Theme` gives it to your app

The components now look like shadcn/ui's neutral theme: black and white with
zinc greys, one hairline border colour, quiet shadows and 36-pixel controls.
Status colours are grey and only errors are red: callouts, tags, Markdown and
code take the theme's colours, and charts draw their series in greys of the
text colour instead of fixed hues. Tabs are a segmented list, selects mark
the chosen option with a check, and switches follow the theme's primary
colour.

`openui.Theme(dark)` returns that theme as a `*ui.Theme`. Apply it with
`c.SetTheme` or `ui.Themed` where a response shows, or start from it and
change what you need. Every component draws with the theme of the context it
renders in, so a theme of your own applies to all of them.

`Session.Bounds(key)` reports where the last render drew a component, by its
widget key, in window coordinates, to anchor your own interface to it or
drive it with input.

## 0.1.0 (2026-12-18)

### Features

#### First release of `openui-mygo`

Render OpenUI Lang natively in MyGo apps, with no browser, webview or
JavaScript engine. A `Session` renders a program as it streams in, keeping
focus, typed text and selected tabs across chunks, and draws all 42
components of the official `@openuidev/react-ui` library, so output written
for the official system prompt renders unchanged: layout, content, tables,
lists, follow-ups, bar, line and pie charts, and forms with validation.

Register your own components on a `Library` with typed parameters and a view;
they join the generated LibrarySpec and system prompt like the built-ins. The
host receives user actions as events and runs queries and mutations as tool
requests, and a session saves and restores its conversation as stored
messages.
