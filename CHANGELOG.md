# Changelog

All notable changes to `github.com/Aniket-508/openui-mygo` are recorded here.
Releases are prepared by [Knope](https://knope.tech) from the change files in
`.changeset/`.
## 0.1.0 (2026-12-18)

### Breaking Changes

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
