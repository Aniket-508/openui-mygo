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
