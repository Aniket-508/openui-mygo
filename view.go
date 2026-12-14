package openui

import "github.com/egoist/mygo/ui"

// Render builds the current response in the caller's layout. Call it from a
// MyGo view; the caller owns scrolling and any loading or error indicators.
func (s *Session) Render(c *ui.Context) {
	if s.root == nil {
		return
	}
	// A new response must not inherit the old editor, selection or popup
	// state, even when the model emits precisely the same component keys.
	key := struct {
		session    *Session
		generation uint64
	}{s, s.generation}
	ui.Column(c.Key(key)).FillWidth().Shrink(0).Children(func() {
		s.renderNode(c, s.root)
	})
}

func (s *Session) renderChildren(c *ui.Context, parent ui.Element, e *element) {
	parent.Children(func() {
		for _, child := range e.Children {
			s.renderNode(c, child)
		}
	})
}

func (s *Session) renderNode(c *ui.Context, e *element) {
	t := c.Theme()
	switch e.Kind {
	case "Stack", "Card":
		box := ui.Column(c.Key(e.Key)).MinWidth(0).Shrink(1)
		if e.Kind == "Card" && e.Variant != "clear" {
			box.Padding(t.Space(4)).Radius(t.Radius*2).Background(t.Surface).Border(1, t.Border)
		}
		if e.Direction == "row" {
			box.Row()
		}
		if e.Wrap {
			box.Wrap()
		}
		switch e.Gap {
		case "none":
			box.Gap(0)
		case "s":
			box.Gap(t.Space(1.5))
		case "l":
			box.Gap(t.Space(5))
		default:
			box.Gap(t.Space(3))
		}
		switch e.Align {
		case "start":
			box.AlignItems(ui.Start)
		case "center":
			box.AlignItems(ui.Center)
		case "end":
			box.AlignItems(ui.End)
		default:
			box.AlignItems(ui.Stretch)
		}
		switch e.Justify {
		case "center":
			box.Justify(ui.Center)
		case "end":
			box.Justify(ui.End)
		case "between":
			box.Justify(ui.SpaceBetween)
		}
		s.renderChildren(c, box, e)
	case "TextContent":
		text := ui.Text(c.Key(e.Key), e.Text).MinWidth(0).Shrink(1)
		switch e.Size {
		case "small":
			text.FontSize(t.FontSize * .875)
		case "small-heavy":
			text.FontSize(t.FontSize * .875).FontWeight(600)
		case "large":
			text.FontSize(t.FontSize * 1.25)
		case "large-heavy":
			text.FontSize(t.FontSize * 1.55).FontWeight(650).Role(ui.RoleHeading).Level(1)
		}
	case "Form":
		ui.Column(c.Key(e.Key)).Role(ui.RoleForm).Label(e.Name).Gap(t.Space(4)).FillWidth().Children(func() {
			submit := false
			for _, child := range e.Children {
				if child.Kind == "Buttons" {
					s.renderButtons(c, child, submit)
				} else if s.renderField(c, child) {
					submit = true
				}
			}
		})
	case "FormControl":
		s.renderField(c, e)
	case "Input", "Select":
		ui.Column(c.Key(e.Key)).Gap(t.Space(1.5)).FillWidth().Children(func() {
			s.renderControl(c, e).Label(e.Name).Error(e.Error)
			if e.Error != "" {
				ui.Text(c, e.Error).TextColor(t.Danger)
			}
		})
	case "Buttons":
		s.renderButtons(c, e, false)
	case "Button":
		s.renderButton(c, e, false)
	case "Tabs":
		s.renderTabs(c, e)
	case "TabItem":
		panel := ui.Column(c.Key(e.Key)).Gap(t.Space(3)).Role(ui.RoleTabPanel).Label(e.Trigger)
		s.renderChildren(c, panel, e)
	case "Table":
		renderTable(c, e)
	case "BarChart":
		renderBarChart(c, e)
		// SelectItem, Col and Series are consumed by their parent widgets.
	}
}

func (s *Session) renderButtons(c *ui.Context, e *element, submit bool) {
	group := ui.Column(c.Key(e.Key)).Gap(c.Theme().Space(2)).FillWidth()
	if e.Direction != "column" {
		group.Row().Wrap()
	}
	group.Children(func() {
		for i, button := range e.Children {
			// Enter in a form field activates the first submit button. Only
			// the first button in the group defaults to type submit.
			activate := submit && (button.Type == "submit" || i == 0 && button.Type == "")
			s.renderButton(c, button, activate)
			if activate {
				submit = false
			}
		}
	})
}

func (s *Session) renderButton(c *ui.Context, e *element, activate bool) {
	button := ui.PrimaryButton
	if e.Variant == "secondary" {
		button = ui.Button
	}
	enabled := s.phase == Ready && e.Action
	b := button(c.Key(e.Key), e.Label).Disabled(!enabled).MaxWidthPercent(100)
	sizeControl(c.Theme(), b, e.Size)
	if enabled && (b.Clicked() || activate) {
		s.press(e.Key)
		c.Invalidate()
	}
}

func sizeControl(t *ui.Theme, control ui.Element, size string) {
	switch size {
	case "small":
		control.FontSize(t.FontSize*.875).Padding(t.Space(1), t.Space(2.5))
	case "large":
		control.FontSize(t.FontSize*1.125).Padding(t.Space(2.5), t.Space(4))
	}
}

func (s *Session) renderField(c *ui.Context, e *element) bool {
	if len(e.Children) == 0 {
		return false
	}
	input := e.Children[0]
	var control ui.Element
	ui.Field(c.Key(e.Key), e.Label, func() {
		control = s.renderControl(c, input)
	}).FillWidth().Description(e.Hint).Error(input.Error)
	return input.Kind == "Input" && control.Submitted()
}

func (s *Session) renderControl(c *ui.Context, e *element) ui.Element {
	// MyGo applies input to this local binding. A change may replace the
	// session's tree, so never hand a widget a pointer into that tree.
	value := e.Value
	active := s.phase == Streaming || s.phase == Ready
	var control ui.Element
	if e.Kind == "Select" {
		control = renderSelect(c, e, &value, active)
	} else {
		control = ui.TextInput(c.Key(e.Key), &value).Placeholder(e.Placeholder).ReadOnly(!active).FillWidth()
		if e.Type == "email" {
			control.Keyboard(ui.KeyboardEmail).Autofill(ui.AutofillEmail).Capitalize(ui.CapitalizeNone).Autocorrect(false)
		}
	}
	if s.focus == e.Key {
		control.Focus()
		s.focus = ""
	}
	if active && value != e.Value {
		s.edit(e.Key, value)
		c.Invalidate()
	}
	return control
}

// SelectBase binds the option value rather than its display label. Labels can
// be duplicated, localized or changed independently of the bound value.
func renderSelect(c *ui.Context, e *element, value *string, active bool) ui.Element {
	t := c.Theme()
	sel := ui.SelectBase(c.Key(e.Key), value)
	b := sel.Trigger.FillWidth().Justify(ui.SpaceBetween).Gap(t.Space(2)).Radius(t.Radius).
		Padding(t.Space(1.5), t.Space(2.5)).Disabled(!active)
	sizeControl(t, b, e.Size)
	if !active {
		sel.SetOpen(false)
	}
	border := t.Border
	if e.Error != "" {
		border = t.Danger
	}
	b.Border(1, border)
	switch {
	case active && (b.Pressed() || sel.Open()):
		b.Background(t.SurfacePressed)
	case active && b.Hovered():
		b.Background(t.SurfaceHover)
	default:
		b.Background(t.Surface)
	}
	label, color := e.Placeholder, t.TextMuted
	for _, item := range e.Children {
		if item.Value == *value {
			label, color = item.Label, t.Text
			break
		}
	}
	b.Value(label).Children(func() {
		ui.Text(c, label).TextColor(color).SingleLine().Shrink(1)
		ui.Box(c).Size(t.Space(2.5), t.Space(2.5)).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
			var arrow ui.Path
			arrow.MoveTo(r.X, r.Y+r.H*.3).LineTo(r.X+r.W/2, r.Y+r.H*.7).LineTo(r.X+r.W, r.Y+r.H*.3)
			p.StrokePath(&arrow, 1.5, t.TextMuted)
		})
	})
	sel.Popup(func(panel ui.Element) {
		panel.MarginTop(t.Space(1)).Padding(t.Space(1)).Radius(t.Radius+2).Background(t.Background).
			Border(1, t.Border).Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, .18))
		ui.Scroll(c).Shrink(1).Children(func() {
			for _, option := range e.Children {
				c.Key(option.Key)
				item := sel.Item(option.Value).Padding(t.Space(1.5), t.Space(2.5)).Radius(t.Radius)
				if item.Highlighted() {
					item.Background(t.Accent).TextColor(t.AccentText)
				} else if option.Value == *value {
					item.Background(t.Surface)
				}
				item.Children(func() { ui.Text(c, option.Label).SingleLine() })
			}
		})
	})
	return b
}

func (s *Session) renderTabs(c *ui.Context, e *element) {
	if len(e.Children) == 0 {
		return
	}
	selected, found := s.tabs[e.Key]
	index := 0
	labels := make([]string, len(e.Children))
	for i, tab := range e.Children {
		labels[i] = tab.Trigger
		if found && tab.Value == selected {
			index = i
		}
	}
	ui.Column(c.Key(e.Key)).Gap(c.Theme().Space(3)).FillWidth().Children(func() {
		ui.ScrollHorizontal(c).Children(func() {
			ui.Tabs(c, &index, labels...)
		})
		page := e.Children[index]
		if !found || selected != page.Value {
			s.tabs[e.Key] = page.Value
		}
		s.renderNode(c, page)
	})
}
