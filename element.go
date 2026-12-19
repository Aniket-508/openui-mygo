package openui

import openuilang "github.com/Aniket-508/openui-go/openui-lang"

// element is the render-only projection of one component occurrence: its
// evaluated props and its children grouped per slot. The runtime keeps
// expressions, rules and action plans' workings out of the view.
type element struct {
	kind, key, statement string
	comp                 *component
	props                *openuilang.Map
	slots                []slot
	chart                *chartCache
}

// A slot is a child slot's projected children, in order. An open slot keeps
// nil at the positions of plain data.
type slot struct {
	name  string
	items []*element
}

func (e *element) slot(name string) []*element {
	for i := range e.slots {
		if e.slots[i].name == name {
			return e.slots[i].items
		}
	}
	return nil
}

// find returns the first element, in document order, written as the
// statement id.
func (e *element) find(id string) *element {
	if e == nil || id == "" {
		return nil
	}
	if e.statement == id {
		return e
	}
	for i := range e.slots {
		for _, child := range e.slots[i].items {
			if match := child.find(id); match != nil {
				return match
			}
		}
	}
	return nil
}
