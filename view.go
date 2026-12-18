package openui

import (
	"fmt"
	"maps"
	"slices"

	"github.com/egoist/mygo/ui"
)

// A renderer is how the session handles one built-in component.
type renderer struct {
	// view draws the component; nil for one its parent draws, as a Select
	// draws its SelectItems.
	view View
	// project, when set, runs once the element's children are projected:
	// it checks the element's data and records its controls, and drops the
	// element by returning false. form is the enclosing form's name.
	project func(p *projector, e *element, form string) bool
}

// renderers is the dispatch table of the built-in components, merged from
// the category files. A built-in kind without an entry renders nothing and
// reports an unsupported-component diagnostic.
var renderers map[string]renderer

// Assigned in init, not in the declaration: views dispatch through the table
// themselves, which a package-level initializer may not refer back to.
func init() {
	renderers = make(map[string]renderer)
	for _, category := range []map[string]renderer{layoutViews, contentViews, dataViews, chartViews, formViews} {
		maps.Copy(renderers, category)
	}
}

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
		s.render(c, s.root)
	})
}

// render draws one element with its built-in renderer or custom view.
func (s *Session) render(c *ui.Context, e *element) {
	if e == nil {
		return
	}
	p := Props{s, c, e}
	if r, ok := renderers[e.kind]; ok {
		if r.view != nil {
			r.view(c, p)
		}
		return
	}
	s.custom(c, p, s.cat.views[e.kind])
}

// custom draws a registered view. Generated content must not crash the
// host: a view that panics shows an inline error in its place and adds a
// diagnostic, and the rest of the response keeps working.
func (s *Session) custom(c *ui.Context, p Props, view View) {
	var failure any
	box := ui.Column(c.Key(p.e.key)).MinWidth(0).Shrink(1)
	box.Children(func() {
		defer func() { failure = recover() }()
		view(c, p)
	})
	if failure == nil {
		return
	}
	// Whatever the view built before it panicked stays out of sight.
	box.Hidden(true)
	ui.Text(c, p.e.kind+" failed to render").TextColor(c.Theme().Danger)
	d := Diagnostic{
		Source: "renderer", Code: "view-panic", Component: p.e.kind, StatementID: p.e.statement,
		Message: fmt.Sprintf("%s view panicked: %v", p.e.kind, failure),
	}
	if !slices.Contains(s.issues, d) {
		s.issues = append(s.issues, d)
	}
}
