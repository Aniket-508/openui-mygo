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
	clear(s.boxes)
	s.images.beginFrame()
	defer s.images.endFrame()
	if s.root == nil {
		return
	}
	if s.boxes == nil {
		s.boxes = make(map[string]ui.Rect)
	}
	// A new response must not inherit the old editor, selection or popup
	// state, even when the model emits precisely the same component keys.
	key := struct {
		session    *Session
		generation uint64
	}{s, s.generation}
	s.rendering = true
	ui.Column(c.Key(key)).FillWidth().Shrink(0).Children(func() {
		s.render(c, s.root)
	})
	s.rendering = false
	// A press or edit can remove a later sibling, or even its own field.
	// Process input in document order only after the last widget was built.
	for _, act := range s.interactions {
		act()
	}
	clear(s.interactions)
	s.interactions = s.interactions[:0]
}

// Bounds returns where the last Render drew the component whose widget key
// is key (Props.Key), in window DIPs as ui.Element.Bounds gives them, and
// whether it showed. A field's box is its control's; the box of a TabItem,
// an AccordionItem or a SelectItem is the trigger that shows it, while the
// tabs show or the Select's menu is open. A host anchors its own interface
// to a component with it, as a guided tour does, and a script drives the
// response with input where a user would.
func (s *Session) Bounds(key string) (ui.Rect, bool) {
	r, ok := s.boxes[key]
	return r, ok && r.W > 0 && r.H > 0
}

// place records where e, the widget showing the component with key, is.
// Element.Bounds is the last frame's box, which holds still while nothing
// moves, and is empty in an element's first frame.
func (s *Session) place(key string, e ui.Element) ui.Element {
	s.boxes[key] = e.Bounds()
	return e
}

// place records the box of the component's own widget, e.
func (p Props) place(e ui.Element) ui.Element { return p.s.place(p.e.key, e) }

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
	box := p.place(ui.Column(c.Key(p.e.key)).MinWidth(0).Shrink(1))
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
