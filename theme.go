package openui

import "github.com/egoist/mygo/ui"

// The zinc scale of Tailwind CSS, which shadcn/ui's neutral theme is made of.
const (
	zinc50  = "#fafafa"
	zinc100 = "#f4f4f5"
	zinc200 = "#e4e4e7"
	zinc300 = "#d4d4d8"
	zinc400 = "#a1a1aa"
	zinc500 = "#71717a"
	zinc700 = "#3f3f46"
	zinc800 = "#27272a"
	zinc900 = "#18181b"
	zinc950 = "#09090b"
	red400  = "#f87171"
	red600  = "#dc2626"
)

// Theme returns the look the components are designed in: shadcn/ui's neutral
// zinc system, black and white with zinc greys, one hairline border colour,
// quiet shadows, greyscale status colours and red only for errors. Controls
// are shadcn's size: 36 DIPs tall (h-9) with 8 DIP corners (rounded-md), in
// 14 DIP text (text-sm) of the system's font.
//
// A Session draws with the theme of the context it renders in, so apply it
// where the response shows: to the whole window with Context.SetTheme, or
// to the response's part of it with ui.Themed. To follow the system's
// appearance, make both once and pick by the theme the view starts with,
// which is the system's until the view sets one:
//
//	light, dark := openui.Theme(false), openui.Theme(true)
//	view := func(c *ui.Context) {
//		if c.Theme().Dark {
//			c.SetTheme(dark)
//		} else {
//			c.SetTheme(light)
//		}
//		session.Render(c)
//	}
//
// Each call returns a new theme: start from it and change what you need,
// as a brand colour in Accent.
func Theme(dark bool) *ui.Theme {
	var t *ui.Theme
	if dark {
		t = ui.DarkTheme()
		ring := ui.Hex(zinc500)
		t.Background = ui.Hex(zinc950)
		// Controls are shadcn's dark:bg-input/30 over the page.
		t.Surface = ui.Hex(zinc800).Alpha(.3).Over(t.Background)
		t.SurfaceHover = ui.Hex(zinc800)
		t.SurfacePressed = ui.Hex(zinc700)
		t.Border = ui.Hex(zinc800)
		t.Text = ui.Hex(zinc50)
		t.TextMuted = ui.Hex(zinc400)
		t.Accent = ui.Hex(zinc50)
		t.AccentHover = ui.Hex(zinc200)
		t.AccentPressed = ui.Hex(zinc300)
		t.AccentText = ui.Hex(zinc900)
		t.Danger = ui.Hex(red400)
		t.Selection = ring.Alpha(.45)
		t.Focus = ring.Alpha(.5)
	} else {
		t = ui.LightTheme()
		ring := ui.Hex(zinc400)
		t.Background = ui.Hex("#ffffff")
		// Controls are shadcn's outline: the page's colour inside a border.
		t.Surface = t.Background
		t.SurfaceHover = ui.Hex(zinc100)
		t.SurfacePressed = ui.Hex(zinc200)
		t.Border = ui.Hex(zinc200)
		t.Text = ui.Hex(zinc950)
		t.TextMuted = ui.Hex(zinc500)
		t.Accent = ui.Hex(zinc900)
		t.AccentHover = ui.Hex(zinc800)
		t.AccentPressed = ui.Hex(zinc700)
		t.AccentText = ui.Hex(zinc50)
		t.Danger = ui.Hex(red600)
		t.Selection = ring.Alpha(.35)
		t.Focus = ring.Alpha(.5)
	}
	// Status colours stay greyscale; only errors are red.
	t.Warning, t.Success = t.Text, t.Text
	// The primary colour is already grey, so an inactive window keeps it.
	t.InactiveAccent = t.Accent
	// Tooltips and toasts are the primary colour, as shadcn's.
	t.Inverse, t.InverseText = t.Accent, t.AccentText
	// shadcn's ring: 3 DIPs at half strength, on the control's edge.
	t.FocusRingWidth, t.FocusRingOffset = 3, 0
	t.Radius = 8
	t.Spacing = 4
	t.FontSize = 14
	return t
}

// The radii of shadcn's scale around the theme's rounded-md control radius:
// lg for alerts, menus and tab lists, xl for cards.
func radiusLG(t *ui.Theme) float32 { return t.Radius + 2 }

func radiusXL(t *ui.Theme) float32 { return t.Radius + 6 }

// shade is the colour of a drop shadow of strength a: shadcn's black at a
// in the light, four times stronger in the dark, where a faint shadow would
// not show against the page.
func shade(t *ui.Theme, a float32) ui.Color {
	if t.Dark {
		a = min(1, 4*a)
	}
	return ui.RGBA(0, 0, 0, a)
}

// muted is shadcn's muted fill, of tab lists, badges and placeholders: the
// colour controls take under the pointer.
func muted(t *ui.Theme) ui.Color { return t.SurfaceHover }

// onDanger is the ink on a solid danger fill, shadcn's text-white: the
// lighter of the page and its text.
func onDanger(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Text
	}
	return t.Background
}
