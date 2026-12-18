package openui

import (
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
)

// Limits on what one response may put on screen. The language core bounds
// parsing and evaluation; these bound the native widgets built from the
// result, which cost far more than tree nodes.
const (
	maxComponents = 4096
	maxDepth      = 64
	maxCells      = 4096
)

// A control is an interactive element of the current projection: a field
// the user edits or a button with an action. Controls are rebuilt with the
// projection, so they never outlive the tree their keys came from.
type control struct {
	key, kind, form, name string
	// binding is the $variable a bound field writes; an unbound one writes
	// its form field instead.
	binding string
	// options are a Select's option values, the only values it accepts.
	options []string
	label   string
	plan    *openuilang.Plan
	// submit reports a button that validates its form before acting.
	submit bool
}

// A projector turns the runtime's evaluated tree into elements and records
// the controls and problems found on the way.
type projector struct {
	rt       *openuilang.Runtime
	state    *openuilang.Map
	controls map[string]*control
	// fields holds the field controls in document order, to focus the first
	// invalid one after a blocked submit.
	fields  []*control
	issues  []Diagnostic
	count   int
	limited bool
}

func newProjector(rt *openuilang.Runtime) *projector {
	return &projector{rt: rt, state: rt.State(), controls: make(map[string]*control)}
}

func (p *projector) issue(code, message string, el *openuilang.Element) {
	p.issues = append(p.issues, Diagnostic{
		Source: "runtime", Code: code, Message: message,
		Component: el.Name, StatementID: el.Statement,
	})
}

// project converts v, found in a slot accepting the components slot names.
//
// Widget keys are paths: the parent's key, the prop, the element's identity
// and its occurrence among siblings of the same identity. The identity is
// the statement the element was written as when it has one, so a key does
// not move while statements stream in around it, or when the model edits a
// sibling: MyGo keeps focus, typed text and scroll positions by key.
func (p *projector) project(v openuilang.Value, slot []string, parent string, seen map[string]int, form string, index, depth int) *element {
	el, ok := v.(*openuilang.Element)
	if !ok || el == nil {
		// Not yet streamed, or not a component: nothing to draw.
		return nil
	}
	if !slices.Contains(slot, el.Name) {
		p.issue("invalid-slot", el.Name+" is not allowed here", el)
		return nil
	}
	p.count++
	if p.count > maxComponents || depth > maxDepth {
		p.limited = true
		return nil
	}
	c := lookup(el.Name)
	name := text(el.Prop("name"))
	if el.Name == "Input" || el.Name == "Select" || el.Name == "Form" {
		// Forms and page-level fields share one flat store with the
		// $variables, so a name must not look like one.
		if name == "" || strings.HasPrefix(name, "$") {
			p.issue("invalid-name", "Invalid "+el.Name+" name", el)
			return nil
		}
		if el.Name == "Form" {
			form = name
		}
	}
	id := el.Name + ":" + url.QueryEscape(identity(el, name))
	nth := seen[id]
	seen[id] = nth + 1
	out := &element{Kind: el.Name, Key: parent + "/" + id + ":" + strconv.Itoa(nth), StatementID: el.Statement}

	params := c.params
	if el.Name == "Form" {
		// Form's argument order is name, buttons, fields; it draws the
		// fields first.
		params = []param{params[0], params[2], params[1]}
	}
	for _, param := range params {
		v, _ := el.Props.Get(param.name)
		if v == nil {
			v, _ = param.schema.json.Get("default")
		}
		if v == nil || param.name == "action" || param.name == "rules" {
			continue
		}
		if param.schema.slot != nil {
			items, _ := v.(openuilang.List)
			if !param.schema.list {
				items = openuilang.List{v}
			}
			siblings := make(map[string]int)
			for _, item := range items {
				child := p.project(item, param.schema.slot, out.Key+"/"+param.name, siblings, form, len(out.Children), depth+1)
				if child != nil {
					out.Children = append(out.Children, child)
				}
			}
			continue
		}
		if param.schema.list {
			if !out.setData(param.name, v) {
				p.issue("invalid-data", "Invalid "+el.Name+" "+param.name, el)
				return nil
			}
			continue
		}
		out.set(param.name, v)
	}

	switch el.Name {
	case "Input", "Select":
		p.field(out, el, form, name)
	case "Button":
		plan, ok := el.Prop("action").(*openuilang.Plan)
		// Only a Plan acts. An object literal shaped like one is data the
		// model wrote, never an action.
		out.Action = ok && plan.Len() > 0
		if out.Action {
			p.controls[out.Key] = &control{
				key: out.Key, kind: el.Name, form: form, label: out.Label, plan: plan,
				// Only the first button of a form's group submits by default.
				submit: out.Type == "submit" || out.Type == "" && form != "" && index == 0,
			}
		}
	case "BarChart", "Table":
		if !tabular(out) {
			p.issue("invalid-data", "Expected non-empty, equal-length "+el.Name+" data", el)
			return nil
		}
	}
	return out
}

// identity names an element among its siblings: its statement, else what
// it is about, such as a field's name or a tab's value.
func identity(el *openuilang.Element, name string) string {
	switch {
	case el.Statement != "":
		return el.Statement
	case name != "":
		return name
	case el.Name == "FormControl":
		if input, ok := el.Prop("input").(*openuilang.Element); ok {
			return text(input.Prop("name"))
		}
	case el.Name == "TabItem" || el.Name == "SelectItem":
		return text(el.Prop("value"))
	}
	return ""
}

// field reads an Input or Select's value and validation error and records
// it as a control.
func (p *projector) field(out *element, el *openuilang.Element, form, name string) {
	c := &control{key: out.Key, kind: el.Name, form: form, name: name}
	var value openuilang.Value
	if b, ok := el.Prop("value").(openuilang.Binding); ok {
		c.binding = string(b)
		value, _ = p.state.Get(c.binding)
	} else if value = p.rt.Field(form, name); value == nil {
		value = el.Prop("value")
	}
	out.Value = text(value)
	if msg := p.rt.FieldError(form, name); msg != "" {
		out.Error = msg + "."
	}
	if el.Name == "Select" {
		for _, item := range out.Children {
			c.options = append(c.options, item.Value)
		}
	}
	p.controls[out.Key] = c
	p.fields = append(p.fields, c)
}

// tabular reports a chart or table whose series or columns all have one
// entry per row, and at least one row.
func tabular(e *element) bool {
	if len(e.Children) == 0 {
		return false
	}
	rows := len(e.Labels)
	if e.Kind == "Table" {
		rows = len(e.Children[0].Data)
	}
	if rows == 0 || rows*len(e.Children) > maxCells {
		return false
	}
	for _, child := range e.Children {
		n := len(child.Data)
		if e.Kind == "BarChart" {
			n = len(child.Values)
		}
		if n != rows {
			return false
		}
	}
	return true
}

func text(v openuilang.Value) string {
	s, _ := v.(openuilang.String)
	return string(s)
}

// set assigns a scalar prop. A value of the wrong type reads as empty, as
// if the model had not written it.
func (e *element) set(prop string, v openuilang.Value) {
	var s *string
	switch prop {
	case "wrap":
		e.Wrap = v == openuilang.Bool(true)
		return
	case "height":
		e.Height, _ = finite(v)
		return
	case "name":
		s = &e.Name
	case "text":
		s = &e.Text
	case "label":
		s = &e.Label
	case "hint":
		s = &e.Hint
	case "placeholder":
		s = &e.Placeholder
	case "value":
		s = &e.Value
	case "variant":
		s = &e.Variant
	case "size":
		s = &e.Size
	case "direction":
		s = &e.Direction
	case "gap":
		s = &e.Gap
	case "align":
		s = &e.Align
	case "justify":
		s = &e.Justify
	case "type":
		s = &e.Type
	case "trigger":
		s = &e.Trigger
	case "category":
		s = &e.Category
	case "xLabel":
		s = &e.XLabel
	case "yLabel":
		s = &e.YLabel
	default:
		return
	}
	*s = text(v)
}

// setData assigns a chart or table array, reporting whether it holds what
// the prop needs: labels are strings, values finite numbers, and table
// cells either, shown as JavaScript prints them.
func (e *element) setData(prop string, v openuilang.Value) bool {
	items, ok := v.(openuilang.List)
	if !ok || len(items) > maxCells {
		return false
	}
	if prop == "values" {
		e.Values = make([]float64, len(items))
		for i, item := range items {
			if e.Values[i], ok = finite(item); !ok {
				return false
			}
		}
		return true
	}
	out := make([]string, len(items))
	for i, item := range items {
		if s, ok := item.(openuilang.String); ok {
			out[i] = string(s)
			continue
		}
		if _, ok := finite(item); !ok || prop == "labels" {
			return false
		}
		out[i] = string(openuilang.MarshalJSON(item))
	}
	if prop == "labels" {
		e.Labels = out
	} else {
		e.Data = out
	}
	return true
}

func finite(v openuilang.Value) (float64, bool) {
	n, ok := v.(openuilang.Number)
	f := float64(n)
	return f, ok && !math.IsInf(f, 0) && !math.IsNaN(f)
}
