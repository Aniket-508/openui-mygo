---
title: Theme
description: openui.Theme is shadcn/ui's neutral zinc look as a MyGo theme. Apply it to a window or a part of one, or start from it and change what you need.
sidebar:
  icon: palette
---

`openui.Theme(dark bool)` returns the look the components are designed in, as a `*ui.Theme`: shadcn/ui's neutral zinc system, black and white with zinc greys, one hairline border colour, quiet shadows, greyscale status colours and red only for errors. Controls are shadcn's size: 36 DIPs tall (`h-9`) with 8 DIP corners (`rounded-md`), in 14 DIP text of the system's font.

A session draws with the theme of the context it renders in. Without one, the components take MyGo's own theme, and look like the rest of a stock MyGo app.

## Apply it

To the whole window, with `Context.SetTheme`. To follow the system's appearance, make both themes once and pick by the theme the view starts with, which is the system's until the view sets one:

```go
light, dark := openui.Theme(false), openui.Theme(true)
view := func(c *ui.Context) {
	if c.Theme().Dark {
		c.SetTheme(dark)
	} else {
		c.SetTheme(light)
	}
	session.Render(c)
}
```

To the reply alone, with `ui.Themed`, which builds its children with the theme and paints its background, while the rest of the window keeps yours:

```go
ui.Row(c).Fill().Children(func() {
	sidebar(c) // your app, in its own theme
	ui.Themed(c, light).Grow(1).Padding(24).Children(func() {
		session.Render(c)
	})
})
```

Menus, popovers and tooltips a component opens take the theme it was built in.

## Change it

Each call returns a new theme. Change the fields you need, once, outside the view:

```go
brand := openui.Theme(false)
brand.Accent = ui.Hex("#2563eb") // blue primary buttons, checks and switches
brand.AccentHover = ui.Hex("#1d4ed8")
brand.AccentPressed = ui.Hex("#1e40af")
brand.InactiveAccent = brand.Accent
brand.Radius = 10
```

| Field | Where the components use it |
| --- | --- |
| `Background`, `Text`, `TextMuted` | The page, text, descriptions, labels and placeholders |
| `Border` | Every hairline: cards, inputs, tables, outlined buttons |
| `Surface`, `SurfacePressed` | The faces of controls, such as the Select trigger |
| `SurfaceHover` | The muted fill: tab lists, sunk cards, tags, step and list markers, Markdown code, image frames, hovered rows |
| `Accent`, `AccentHover`, `AccentPressed`, `AccentText` | Primary buttons, checked boxes, radios and switches |
| `Danger` | Errors, `error` callouts, `danger` tags and destructive buttons |
| `Success`, `Warning` | `success` and `warning` callouts and tags. `openui.Theme` sets them to `Text`. |
| `Radius` | Controls; callouts and tab lists add 2, cards and images 6 |
| `Spacing` | Every gap and padding, as multiples of it (4) |
| `FontSize`, `Font` | Text (14 DIPs); `""` is the system's font |

Charts take no colours of their own: their series are greys between `Text` and `Background`, so they follow any theme. A custom view should read `c.Theme()` the same way. See [Custom components](/custom-components#read-props).

The playground and the chat demo use `openui.Theme` for their own chrome too, so the app and the reply look like one.
