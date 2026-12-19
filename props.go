package openui

import (
	"math"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
	"github.com/egoist/mygo/ui"
)

// View draws one occurrence of a component from its evaluated props. It
// runs in a MyGo build pass, so it may build any widgets; key stateful ones
// with Props.Key so their state survives streaming re-parses. Every
// built-in component is drawn by a View too.
type View func(c *ui.Context, p Props)

// Props are one component occurrence's evaluated props, as the runtime
// worked them out: expressions, rules and actions never reach a view.
// A prop the model left out reads as its declared default. While a
// response streams, a prop may not have arrived yet.
type Props struct {
	s *Session
	c *ui.Context
	e *element
}

// Key is the occurrence's stable widget key. It holds still while the
// program streams in and when the model edits a sibling, so derive the keys
// of stateful widgets from it.
func (p Props) Key() string { return p.e.key }

// Value returns the prop, else its default, else nil.
func (p Props) Value(name string) openuilang.Value {
	if v, _ := p.e.props.Get(name); v != nil {
		return v
	}
	for i := range p.e.comp.params {
		if p.e.comp.params[i].name == name {
			return cloneDefault(p.e.comp.params[i].def)
		}
	}
	return nil
}

// String returns a string prop, or "" when it is absent or not a string.
func (p Props) String(name string) string { return text(p.Value(name)) }

// Number returns a finite number prop, or 0.
func (p Props) Number(name string) float64 {
	f, _ := finite(p.Value(name))
	return f
}

// Bool returns a boolean prop, or false.
func (p Props) Bool(name string) bool { return p.Value(name) == openuilang.Bool(true) }

// Strings returns a list prop as text: strings as they are, numbers and
// booleans as JavaScript prints them, and anything else as "". It is nil
// when the prop is not a list.
func (p Props) Strings(name string) []string {
	items, _ := p.Value(name).(openuilang.List)
	if items == nil {
		return nil
	}
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = display(item)
	}
	return out
}

// Numbers returns a list prop as numbers, an item that is not a finite
// number as NaN so a chart can leave a gap. It is nil when the prop is not
// a list.
func (p Props) Numbers(name string) []float64 {
	items, _ := p.Value(name).(openuilang.List)
	if items == nil {
		return nil
	}
	out := make([]float64, len(items))
	for i, item := range items {
		f, ok := finite(item)
		if !ok {
			f = math.NaN()
		}
		out[i] = f
	}
	return out
}

// Children draws the components in the child slot name, in order.
func (p Props) Children(name string) {
	for _, child := range p.e.slot(name) {
		p.s.render(p.c, child)
	}
}

// child returns the props of a child element.
func (p Props) child(e *element) Props { return Props{p.s, p.c, e} }

// display prints a cell or label value as JavaScript's String() would, and
// anything that is not a string, a number or a boolean as "".
func display(v openuilang.Value) string {
	switch v := v.(type) {
	case openuilang.String:
		return string(v)
	case openuilang.Number, openuilang.Bool:
		return string(openuilang.MarshalJSON(v))
	default:
		return ""
	}
}

func text(v openuilang.Value) string {
	s, _ := v.(openuilang.String)
	return string(s)
}
