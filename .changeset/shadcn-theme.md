---
default: major
---

# The components take shadcn/ui's look, and `openui.Theme` gives it to your app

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
