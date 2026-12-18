package openui

import (
	"slices"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
	"github.com/egoist/mygo/ui"
)

// formViews draws forms, their fields and buttons.
var formViews = map[string]renderer{
	"Form":          {view: renderForm},
	"FormControl":   {view: renderFormControl},
	"Input":         {view: renderField},
	"TextArea":      {view: renderField},
	"Select":        {view: renderField, project: projectSelect},
	"SelectItem":    {},
	"RadioGroup":    {view: renderField, project: projectRadio},
	"RadioItem":     {},
	"CheckBoxGroup": {view: renderField, project: projectToggles},
	"CheckBoxItem":  {},
	"SwitchGroup":   {view: renderField, project: projectToggles},
	"SwitchItem":    {},
	"Buttons":       {view: renderButtons},
	"Button":        {view: renderButton, project: projectButton},
}

// projectSelect records the option values, the only ones the Select takes.
func projectSelect(p *projector, e *element, _ string) bool {
	c := p.controls[e.key]
	items := e.slot("items")
	c.options = make([]string, 0, len(items))
	for _, item := range items {
		value, _ := item.props.Get("value")
		c.options = append(c.options, text(value))
	}
	return true
}

// projectRadio records the option values like a Select, and shows the
// group's defaultValue until the field holds a value, as upstream does.
func projectRadio(p *projector, e *element, form string) bool {
	projectSelect(p, e, form)
	c := p.controls[e.key]
	if def := (Props{e: e}).String("defaultValue"); c.value == nil && def != "" {
		c.value, c.defaulted = openuilang.String(def), true
	}
	return true
}

// projectToggles works out a CheckBoxGroup's or SwitchGroup's record: each
// listed item's stored boolean, else its defaultChecked. Items the record
// holds but the group no longer lists are left out, as upstream does.
func projectToggles(p *projector, e *element, _ string) bool {
	c := p.controls[e.key]
	stored, _ := c.value.(*openuilang.Map)
	items := e.slot("items")
	record := openuilang.NewMap(len(items))
	c.options = make([]string, 0, len(items))
	for _, item := range items {
		props := Props{e: item}
		name := props.String("name")
		c.options = append(c.options, name)
		on, _ := stored.Get(name)
		if _, ok := on.(openuilang.Bool); !ok {
			on = openuilang.Bool(props.Bool("defaultChecked"))
		}
		record.Set(name, on)
	}
	c.toggles, c.defaulted = true, !openuilang.Equal(record, c.value)
	c.value = record
	return true
}

// projectButton records a button with an action. As in upstream react-ui,
// a primary button in a form validates the fields first when its action
// leaves the page or changes data (see validates).
func projectButton(p *projector, e *element, form string) bool {
	plan, ok := e.props.Get("action")
	steps, _ := plan.(*openuilang.Plan)
	// Only a Plan acts. An object literal shaped like one is data the
	// model wrote, never an action.
	if !ok || steps == nil || steps.Len() == 0 {
		return true
	}
	props := Props{e: e}
	p.controls[e.key] = &control{
		key: e.key, kind: e.kind, form: form, label: props.String("label"), plan: steps,
		submit: form != "" && props.String("variant") == "primary" && slices.ContainsFunc(p.rt.Actions(steps), p.validates),
	}
	return true
}

// validates reports an action a submit checks the form before: talking to
// the assistant, a library action or the @Run of a Mutation. @Set, @Reset,
// @OpenUrl and the @Run of a Query only change what the page shows.
func (p *projector) validates(a openuilang.Action) bool {
	switch a.Name {
	case "Set", "Reset", "OpenUrl":
		return false
	case "Run":
		return len(a.Args) > 0 && slices.Contains(p.mutations, text(a.Args[0]))
	}
	return true
}

// renderForm draws the fields above the buttons. Enter in a single-line
// field presses the form's first validating button.
func renderForm(c *ui.Context, p Props) {
	s := p.s
	name := p.String("name")
	ui.Column(c.Key(p.Key())).Role(ui.RoleForm).Label(name).Gap(c.Theme().Space(4)).FillWidth().Children(func() {
		submitted := false
		for _, field := range p.e.slot("fields") {
			submitted = s.labelled(c, p.child(field)) || submitted
		}
		p.Children("buttons")
		if !submitted || s.phase != Ready {
			return
		}
		for _, group := range p.e.slot("buttons") {
			for _, button := range group.slot("buttons") {
				if b := s.controls[button.key]; b != nil && b.submit {
					s.press(button.key)
					c.Invalidate()
					return
				}
			}
		}
	})
}

func renderFormControl(c *ui.Context, p Props) { p.s.labelled(c, p) }

// labelled draws a FormControl and reports Enter in its single-line field.
func (s *Session) labelled(c *ui.Context, p Props) bool {
	inputs := p.e.slot("input")
	if len(inputs) == 0 {
		return false
	}
	input := p.child(inputs[0])
	var control ui.Element
	ui.Field(c.Key(p.Key()), p.String("label"), func() {
		control = s.control(c, input)
	}).FillWidth().Description(p.String("hint")).Error(s.controls[input.Key()].err)
	return input.e.kind == "Input" && control.Submitted()
}

// renderField draws a field outside a FormControl, named by its name.
func renderField(c *ui.Context, p Props) {
	s := p.s
	err := s.controls[p.Key()].err
	ui.Column(c.Key(p.Key())).Gap(c.Theme().Space(1.5)).FillWidth().Children(func() {
		s.control(c, p).Label(p.String("name")).Error(err)
		if err != "" {
			ui.Text(c, err).TextColor(c.Theme().Danger)
		}
	})
}

// control draws a field and writes what the user changed.
func (s *Session) control(c *ui.Context, p Props) ui.Element {
	f := s.controls[p.Key()]
	focus := s.focus == p.Key()
	if focus {
		s.focus = ""
	}
	active := s.phase == Streaming || s.phase == Ready
	switch p.e.kind {
	case "RadioGroup":
		return s.radios(c, p, f, active, focus)
	case "CheckBoxGroup", "SwitchGroup":
		return s.toggles(c, p, f, active, focus)
	}
	// MyGo applies input to this local binding. A change may replace the
	// session's tree, so never hand a widget a pointer into that tree.
	current := text(f.value)
	value := current
	var control ui.Element
	switch p.e.kind {
	case "Select":
		control = renderSelect(c, p, f.err != "", &value, active)
	case "TextArea":
		// rows is the visible height, as a web textarea's: 3 by default,
		// as upstream's, past which the text scrolls.
		rows := 3
		if n := p.Number("rows"); n != 0 {
			rows = int(min(max(n, 1), 24))
		}
		control = ui.TextArea(c.Key(p.Key()), &value).Placeholder(p.String("placeholder")).ReadOnly(!active).
			FillWidth().MinHeight(0).Lines(rows, rows)
	default:
		control = ui.TextInput(c.Key(p.Key()), &value).Placeholder(p.String("placeholder")).ReadOnly(!active).FillWidth()
		switch p.String("type") {
		case "email":
			control.Keyboard(ui.KeyboardEmail).Autofill(ui.AutofillEmail).Capitalize(ui.CapitalizeNone).Autocorrect(false)
		case "password":
			control.Password()
		case "number":
			control.Keyboard(ui.KeyboardDecimal)
		case "url":
			control.Keyboard(ui.KeyboardURL).Capitalize(ui.CapitalizeNone).Autocorrect(false)
		}
	}
	if focus {
		control.Focus()
	}
	if active && value != current {
		s.edit(p.Key(), value)
		c.Invalidate()
	}
	return control
}

// radios draws a RadioGroup: one Tab stop whose arrows choose, binding the
// item value rather than its label. Focus goes to the chosen radio, else
// the first.
func (s *Session) radios(c *ui.Context, p Props, f *control, active, focus bool) ui.Element {
	t := c.Theme()
	current := text(f.value)
	value := current
	group := ui.RadioGroup(c.Key(p.Key()), func() {
		var target ui.Element
		for i, item := range p.e.slot("items") {
			option := p.child(item)
			ui.Column(c.Key(option.Key())).Gap(t.Space(0.5)).Children(func() {
				radio := ui.Radio(c, &value, option.String("value"), option.String("label")).Disabled(!active)
				describe(c, radio, option.String("description"))
				if i == 0 || option.String("value") == current {
					target = radio
				}
			})
		}
		if focus && target != (ui.Element{}) {
			target.Focus()
		}
	}).Gap(t.Space(2.5)).FillWidth()
	if active && value != current {
		s.edit(p.Key(), value)
		c.Invalidate()
	}
	return group
}

// toggles draws a CheckBoxGroup's check boxes or a SwitchGroup's switches,
// one per listed item, and writes the record when the user flips one.
// Focus goes to the first item.
func (s *Session) toggles(c *ui.Context, p Props, f *control, active, focus bool) ui.Element {
	t := c.Theme()
	record, _ := f.value.(*openuilang.Map)
	switches := p.e.kind == "SwitchGroup"
	group := ui.Column(c.Key(p.Key())).Role(ui.RoleGroup).FillWidth().MinWidth(0)
	if switches {
		group.Gap(t.Space(3))
		surface(t, group, p.String("variant"))
	} else {
		group.Gap(t.Space(2.5))
	}
	group.Children(func() {
		for i, item := range p.e.slot("items") {
			option := p.child(item)
			name := option.String("name")
			v, _ := record.Get(name)
			was := v == openuilang.Bool(true)
			on := was
			label := option.String("label")
			if label == "" {
				label = name
			}
			var toggle ui.Element
			if switches {
				toggle = switchItem(c, option.Key(), &on, label, option.String("description"))
			} else {
				ui.Column(c.Key(option.Key())).Gap(t.Space(0.5)).Children(func() {
					toggle = ui.Checkbox(c, &on, label)
					describe(c, toggle, option.String("description"))
				})
			}
			toggle.Disabled(!active)
			if focus && i == 0 {
				toggle.Focus()
			}
			if active && on != was {
				s.check(p.Key(), name, on)
				c.Invalidate()
			}
		}
	})
	return group
}

// switchItem leads with the switch, its label and description beside it,
// as upstream's SwitchItem. A click on the label flips the switch.
func switchItem(c *ui.Context, key string, on *bool, label, description string) ui.Element {
	t := c.Theme()
	var toggle ui.Element
	ui.Row(c.Key(key)).Gap(t.Space(3)).AlignItems(ui.Start).FillWidth().Children(func() {
		toggle = ui.Switch(c, on).Shrink(0)
		ui.Column(c).Gap(t.Space(0.5)).Grow(1).MinWidth(0).Children(func() {
			toggle.LabelledBy(ui.Text(c, label).FontWeight(500))
			if description != "" {
				toggle.DescribedBy(ui.Text(c, description).TextColor(t.TextMuted).FontSize(t.FontSize - 1))
			}
		})
	})
	return toggle
}

// describe draws an item's description below its label, lined up with the
// label past the box or dot, and ties it to the control for assistive
// technology.
func describe(c *ui.Context, control ui.Element, description string) {
	if description == "" {
		return
	}
	t := c.Theme()
	control.DescribedBy(ui.Text(c, description).TextColor(t.TextMuted).FontSize(t.FontSize - 1).MarginLeft(t.Space(6)))
}

// renderSelect binds the option value rather than its display label. Labels
// can be duplicated, localized or changed independently of the bound value.
func renderSelect(c *ui.Context, p Props, invalid bool, value *string, active bool) ui.Element {
	t := c.Theme()
	sel := ui.SelectBase(c.Key(p.Key()), value)
	b := sel.Trigger.FillWidth().Justify(ui.SpaceBetween).Gap(t.Space(2)).Radius(t.Radius).
		Padding(t.Space(1.5), t.Space(2.5)).Disabled(!active)
	sizeControl(t, b, p.String("size"))
	if !active {
		sel.SetOpen(false)
	}
	border := t.Border
	if invalid {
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
	items := p.e.slot("items")
	label, color := p.String("placeholder"), t.TextMuted
	for _, item := range items {
		if option := p.child(item); option.String("value") == *value {
			label, color = option.String("label"), t.Text
			break
		}
	}
	b.Value(label).Children(func() {
		ui.Text(c, label).TextColor(color).SingleLine().Shrink(1)
		ui.Box(c).Size(t.Space(2.5), t.Space(2.5)).Shrink(0).Draw(func(painter *ui.Painter, r ui.Rect) {
			var arrow ui.Path
			arrow.MoveTo(r.X, r.Y+r.H*.3).LineTo(r.X+r.W/2, r.Y+r.H*.7).LineTo(r.X+r.W, r.Y+r.H*.3)
			painter.StrokePath(&arrow, 1.5, t.TextMuted)
		})
	})
	sel.Popup(func(panel ui.Element) {
		panel.MarginTop(t.Space(1)).Padding(t.Space(1)).Radius(t.Radius+2).Background(t.Background).
			Border(1, t.Border).Shadow(0, 6, 20, 0, ui.RGBA(0, 0, 0, .18))
		ui.Scroll(c).Shrink(1).Children(func() {
			for _, item := range items {
				option := p.child(item)
				c.Key(option.Key())
				row := sel.Item(option.String("value")).Padding(t.Space(1.5), t.Space(2.5)).Radius(t.Radius)
				if row.Highlighted() {
					row.Background(t.Accent).TextColor(t.AccentText)
				} else if option.String("value") == *value {
					row.Background(t.Surface)
				}
				row.Children(func() { ui.Text(c, option.String("label")).SingleLine() })
			}
		})
	})
	return b
}

func renderButtons(c *ui.Context, p Props) {
	group := ui.Column(c.Key(p.Key())).Gap(c.Theme().Space(2)).FillWidth()
	if p.String("direction") != "column" {
		group.Row().Wrap()
	}
	group.Children(func() { p.Children("buttons") })
}

// renderButton draws a primary button solid in the accent color, a
// secondary one outlined, a tertiary one bare, and a destructive one solid
// in the danger color. A button without an action is disabled.
func renderButton(c *ui.Context, p Props) {
	s := p.s
	t := c.Theme()
	b := s.controls[p.Key()]
	enabled := s.phase == Ready && b != nil && b.plan != nil
	label := p.String("label")
	variant := p.String("variant")
	var button ui.Element
	switch {
	case p.String("type") == "destructive":
		button = ui.PrimaryButton(c.Key(p.Key()), label).Background(t.Danger).TextColor(t.AccentText)
	case variant == "secondary":
		button = ui.Button(c.Key(p.Key()), label)
	case variant == "tertiary":
		button = ui.Button(c.Key(p.Key()), label)
		if enabled && button.Hovered() {
			button.Background(t.SurfaceHover)
		} else {
			button.Background(ui.RGBA(0, 0, 0, 0))
		}
		button.Border(0, t.Border).Shadow(0, 0, 0, 0, ui.RGBA(0, 0, 0, 0))
	default:
		button = ui.PrimaryButton(c.Key(p.Key()), label)
	}
	button.Disabled(!enabled).MaxWidthPercent(100)
	sizeControl(t, button, p.String("size"))
	if enabled && button.Clicked() {
		s.press(p.Key())
		c.Invalidate()
	}
}

func sizeControl(t *ui.Theme, control ui.Element, size string) {
	switch size {
	case "extra-small":
		control.FontSize(t.FontSize*.8).Padding(t.Space(.5), t.Space(2))
	case "small":
		control.FontSize(t.FontSize*.875).Padding(t.Space(1), t.Space(2.5))
	case "large":
		control.FontSize(t.FontSize*1.125).Padding(t.Space(2.5), t.Space(4))
	}
}
