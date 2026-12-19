package openui

import (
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
	// value is a field's current value and err its validation error.
	value openuilang.Value
	err   string
	// options are a choice's option values, the only values it accepts, or
	// a toggle group's item names; nil for a free-text field.
	options []string
	// toggles reports a CheckBoxGroup or SwitchGroup, whose value is a
	// record of its item names to booleans.
	toggles bool
	// defaulted reports a value showing defaults the runtime does not hold
	// yet, such as defaultChecked items; a press writes them first.
	defaulted bool
	label     string
	plan      *openuilang.Plan
	// submit reports a button that validates its form before acting.
	submit bool
}

// A projector turns the runtime's evaluated tree into elements and records
// the controls and problems found on the way.
type projector struct {
	rt  *openuilang.Runtime
	cat *catalog
	// mutations names the program's Mutation statements.
	mutations []string
	state     *openuilang.Map
	controls  map[string]*control
	// fields holds the field controls in document order, to focus the first
	// invalid one after a blocked submit.
	fields   []*control
	stale    []*control
	expanded int
	issues   []Diagnostic
	count    int
	limited  bool
}

func newProjector(rt *openuilang.Runtime, cat *catalog, mutations []string) *projector {
	return &projector{rt: rt, cat: cat, mutations: mutations, state: rt.State(), controls: make(map[string]*control)}
}

func (p *projector) issue(code, message string, el *openuilang.Element) {
	p.issues = append(p.issues, Diagnostic{
		Source: "runtime", Code: code, Message: message,
		Component: el.Name, StatementID: el.Statement,
	})
}

// expand charges plain-data items that each create widgets but are not
// projected as components. Keep their shared budget separate from depth
// and node limits so a full 4096-cell table remains valid.
func (p *projector) expand(n int) bool {
	if n > maxCells-p.expanded {
		p.limited = true
		return false
	}
	p.expanded += n
	return true
}

// reject reports data a component cannot show.
func (p *projector) reject(e *element, message string) {
	p.issues = append(p.issues, Diagnostic{
		Source: "runtime", Code: "invalid-data", Message: message,
		Component: e.kind, StatementID: e.statement,
	})
}

// project converts v, found in a slot accepting the components accepts
// names, or any component when accepts is nil.
//
// Widget keys are paths: the parent's key, the slot, the element's identity
// and its occurrence among siblings of the same identity. The identity is
// the statement the element was written as when it has one, so a key does
// not move while statements stream in around it, or when the model edits a
// sibling: MyGo keeps focus, typed text and scroll positions by key.
func (p *projector) project(v openuilang.Value, accepts []string, parent string, seen map[string]int, form string, depth int) *element {
	el, ok := v.(*openuilang.Element)
	if !ok || el == nil {
		// Not yet streamed, or plain data: nothing to draw.
		return nil
	}
	if accepts != nil && !slices.Contains(accepts, el.Name) {
		p.issue("invalid-slot", el.Name+" is not allowed here", el)
		return nil
	}
	p.count++
	if p.count > maxComponents || depth > maxDepth {
		p.limited = true
		return nil
	}
	comp := p.cat.components[el.Name]
	r, builtin := renderers[el.Name]
	if comp == nil || !builtin && p.cat.views[el.Name] == nil {
		p.issue("unsupported-component", el.Name+" has no native view yet", el)
		return nil
	}
	name := text(el.Prop("name"))
	if comp.field || el.Name == "Form" {
		// Forms and fields share one flat store with the $variables, so a
		// name must not look like one.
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
	out := &element{
		kind: el.Name, key: parent + "/" + id + ":" + strconv.Itoa(nth),
		statement: el.Statement, comp: comp, props: el.Props,
	}
	for i := range comp.params {
		prm := &comp.params[i]
		if prm.slot {
			p.slot(out, el, prm, form, depth)
		}
	}
	if comp.field {
		p.field(out, el, form, name)
	}
	if r.project != nil && !r.project(p, out, form) {
		return nil
	}
	return out
}

// slot projects the children of one child slot of el into out.
func (p *projector) slot(out *element, el *openuilang.Element, prm *param, form string, depth int) {
	v := el.Prop(prm.name)
	if v == nil {
		v = prm.def
	}
	items, isList := v.(openuilang.List)
	if !isList || !prm.list && !prm.open {
		items = openuilang.List{v}
	}
	siblings := make(map[string]int)
	var children []*element
	found := false
	parent := out.key + "/" + prm.name
	for i, item := range items {
		if p.count >= maxComponents {
			p.limited = true
			break
		}
		child := p.project(item, prm.accepts, parent, siblings, form, depth+1)
		switch {
		case prm.open && child != nil && !found:
			// Keep positions: a table cell is the child at its row.
			found = true
			children = make([]*element, i, len(items))
			children = append(children, child)
		case prm.open && found:
			children = append(children, child)
		case child != nil:
			children = append(children, child)
		}
	}
	if children != nil {
		out.slots = append(out.slots, slot{prm.name, children})
	}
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
	}
	return text(el.Prop("value"))
}

// field reads a form field's value and validation error and records it as
// a control.
func (p *projector) field(out *element, el *openuilang.Element, form, name string) {
	c := &control{key: out.key, kind: el.Name, form: form, name: name}
	if b, ok := el.Prop("value").(openuilang.Binding); ok {
		c.binding = string(b)
		c.value, _ = p.state.Get(c.binding)
	} else if c.value = p.rt.Field(form, name); c.value == nil {
		c.value = el.Prop("value")
	}
	if msg := p.rt.FieldError(form, name); msg != "" {
		c.err = msg + "."
	}
	p.controls[out.key] = c
	p.fields = append(p.fields, c)
}
