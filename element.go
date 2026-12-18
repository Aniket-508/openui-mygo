package openui

// element is the evaluated, render-only projection of an OpenUI component.
// The runtime keeps expressions, rules and action plans out of the view.
type element struct {
	Kind, Key, StatementID                              string
	Children                                            []*element
	Name, Text, Label, Hint, Placeholder, Value, Error  string
	Variant, Size, Direction, Gap, Align, Justify, Type string
	Wrap, Action                                        bool
	Trigger, Category, XLabel, YLabel                   string
	Height                                              float64
	Labels, Data                                        []string
	Values                                              []float64
}

// statement returns the first element, in document order, written as the
// statement id.
func (e *element) statement(id string) *element {
	if e == nil || id == "" {
		return nil
	}
	if e.StatementID == id {
		return e
	}
	for _, child := range e.Children {
		if match := child.statement(id); match != nil {
			return match
		}
	}
	return nil
}
