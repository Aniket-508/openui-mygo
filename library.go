package openui

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sync"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
)

// ErrFrozen reports a Register after a session started using the library:
// its sessions read programs against the catalog as it was.
var ErrFrozen = errors.New("openui: library is in use by a session")

// Library is the component catalog: the 42 built-in components plus the
// custom components registered with their native views. Register them
// before the first NewSession; that freezes the library, which is then
// immutable and safe to share between goroutines and sessions.
type Library struct {
	mu     sync.Mutex
	custom []ComponentDef
	views  map[string]View
	// built is the catalog for the definitions so far, made on demand and
	// dropped by Register.
	built  *catalog
	frozen bool
}

// NewLibrary returns a library holding the built-in components.
func NewLibrary() *Library { return &Library{views: make(map[string]View)} }

// defaultCatalog is the catalog of the built-ins alone, which NewSession,
// LibrarySpec and SystemPrompt use.
var defaultCatalog = sync.OnceValue(func() *catalog { return NewLibrary().freeze() })

// A catalog is a library compiled for sessions: its LibrarySpec, the parser
// library read from it, and each component's params by name.
type catalog struct {
	version    string
	spec       *openuilang.Map
	parser     *openuilang.Library
	components map[string]*component
	views      map[string]View
	// content is what the root may be: any content component.
	content []string
}

// A component is a definition compiled for the projector.
type component struct {
	params []param
	// field reports a form field: a component with a bindable value, which
	// keeps its value in the state store under its name.
	field bool
}

type param struct {
	name string
	// def is the default a renderer reads for an absent prop.
	def openuilang.Value
	// slot reports a param holding child components: accepts names those
	// allowed, and list a slot of several. An open slot (an Any param, as a
	// table column's data) takes any component among plain data, and keeps
	// each child at its item's position.
	slot, list, open bool
	accepts          []string
}

// Register adds a custom component drawn by view. Its name must be an
// uppercase identifier no built-in component, built-in function or
// statement form uses; its params must be plain data (strings, numbers,
// booleans, enums, and lists, objects, records and unions of them) or
// child slots of known components, with required params first and defaults
// that match their types. The name joins the content slots of Stack, Card,
// TabItem and AccordionItem. A rejected definition leaves the library as
// it was.
func (l *Library) Register(def ComponentDef, view View) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.frozen {
		return ErrFrozen
	}
	if view == nil {
		return fmt.Errorf("openui: component %q has no view", def.Name)
	}
	if err := l.checkName(def.Name); err != nil {
		return err
	}
	def.Params = cloneParams(def.Params)
	if err := l.checkParams(def.Name, def.Params, true); err != nil {
		return err
	}
	l.custom = append(l.custom, def)
	l.views[def.Name] = view
	l.built = nil
	return nil
}

// Type constructors accept variadic slices, which can still belong to the
// caller. Own every level before validation and compilation of the catalog.
func cloneParams(params []Param) []Param {
	out := slices.Clone(params)
	for i := range out {
		out[i].typ = cloneType(out[i].typ)
	}
	return out
}

func cloneType(t Type) Type {
	t.values = slices.Clone(t.values)
	t.fields = cloneParams(t.fields)
	t.options = slices.Clone(t.options)
	for i := range t.options {
		t.options[i] = cloneType(t.options[i])
	}
	if t.of != nil {
		item := cloneType(*t.of)
		t.of = &item
	}
	return t
}

func cloneDefault(v openuilang.Value) openuilang.Value {
	switch x := v.(type) {
	case openuilang.List:
		items := make(openuilang.List, len(x))
		for i, item := range x {
			items[i] = cloneDefault(item)
		}
		return items
	case *openuilang.Map:
		out := openuilang.NewMap(x.Len())
		for k, item := range x.All() {
			out.Set(k, cloneDefault(item))
		}
		return out
	default:
		return v
	}
}

func (l *Library) checkName(name string) error {
	switch {
	case !identifier(name) || name[0] < 'A' || name[0] > 'Z':
		return fmt.Errorf("openui: component name %q is not an identifier starting with an uppercase letter", name)
	// ActionExpression is the LibrarySpec's shared action schema, not a call.
	case openuilang.IsReserved(name) || name == "ActionExpression":
		return fmt.Errorf("openui: component name %q is reserved by OpenUI Lang", name)
	case l.known(name):
		return fmt.Errorf("openui: component %q is already defined", name)
	}
	return nil
}

// known reports a built-in or registered component.
func (l *Library) known(name string) bool {
	return defaultCatalog().components[name] != nil ||
		slices.ContainsFunc(l.custom, func(d ComponentDef) bool { return d.Name == name })
}

func identifier(name string) bool {
	for i, r := range name {
		if r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return name != ""
}

// checkParams checks a custom component's params, or an object's fields
// when top is false. Only a component's own params may be child slots: the
// projector finds children nowhere else.
func (l *Library) checkParams(owner string, params []Param, top bool) error {
	optional := false
	for i := range params {
		p := &params[i]
		fail := func(why string) error {
			return fmt.Errorf("openui: component %q: param %q %s", owner, p.name, why)
		}
		if !identifier(p.name) || slices.ContainsFunc(params[:i], func(o Param) bool { return o.name == p.name }) {
			return fail("needs a unique identifier as its name")
		}
		if optional && p.required {
			return fail("is required after an optional param")
		}
		optional = optional || !p.required
		if err := l.checkType(owner, p.typ, top); err != nil {
			return fail(err.Error())
		}
		if p.hasDefault {
			v, err := p.defaultValue()
			if err != nil || !matches(p.typ, v) {
				return fail("has a default that does not match its type")
			}
			p.def = cloneDefault(v)
		}
	}
	return nil
}

func (l *Library) checkType(owner string, t Type, slot bool) error {
	switch t.kind {
	case stringType, numberType, boolType:
		return nil
	case enumType:
		if len(t.values) == 0 {
			return errors.New("is an enum without values")
		}
		return nil
	case listType:
		// A list of components is a slot too.
		return l.checkType(owner, *t.of, slot && t.of.kind == componentsType)
	case recordType:
		return l.checkType(owner, *t.of, false)
	case objectType:
		return l.checkParams(owner, t.fields, false)
	case unionType:
		if len(t.options) == 0 {
			return errors.New("is a union without options")
		}
		for _, o := range t.options {
			if err := l.checkType(owner, o, false); err != nil {
				return err
			}
		}
		return nil
	case componentsType:
		if !slot || len(t.values) == 0 {
			return errors.New("takes components outside a child slot")
		}
		for _, name := range t.values {
			if name != owner && !l.known(name) {
				return fmt.Errorf("takes unknown component %q", name)
			}
		}
		return nil
	case anyType, actionType, bindingType:
		// A custom view reads data: it cannot run an action or write a
		// binding back, and an unchecked value has no typed reader.
		return errors.New("is not plain data or a child slot")
	default:
		return errors.New("has an unknown type")
	}
}

// matches reports a default of type t.
func matches(t Type, v openuilang.Value) bool {
	switch t.kind {
	case stringType:
		_, ok := v.(openuilang.String)
		return ok
	case boolType:
		_, ok := v.(openuilang.Bool)
		return ok
	case numberType:
		_, ok := finite(v)
		return ok
	case enumType:
		s, ok := v.(openuilang.String)
		return ok && slices.Contains(t.values, string(s))
	case listType:
		items, ok := v.(openuilang.List)
		return ok && !slices.ContainsFunc(items, func(item openuilang.Value) bool { return !matches(*t.of, item) })
	case recordType:
		m, ok := v.(*openuilang.Map)
		if !ok {
			return false
		}
		for _, item := range m.All() {
			if !matches(*t.of, item) {
				return false
			}
		}
		return true
	case objectType:
		m, ok := v.(*openuilang.Map)
		return ok && !slices.ContainsFunc(t.fields, func(f Param) bool {
			item, has := m.Get(f.name)
			return has && !matches(f.typ, item) || !has && f.required
		})
	case unionType:
		return slices.ContainsFunc(t.options, func(o Type) bool { return matches(o, v) })
	default:
		return false
	}
}

// catalog compiles the definitions so far.
func (l *Library) catalog() *catalog {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.compile()
}

// freeze compiles the library for good: a session holds the result.
func (l *Library) freeze() *catalog {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.frozen = true
	return l.compile()
}

func (l *Library) compile() *catalog {
	if l.built != nil {
		return l.built
	}
	names := make([]string, len(l.custom))
	for i := range l.custom {
		names[i] = l.custom[i].Name
	}
	defs := append(builtins(names), l.custom...)
	version := libraryVersion
	if len(l.custom) > 0 {
		version = schemaVersion(defs)
	}
	spec := export(defs, version)
	parser, err := openuilang.NewLibrary(spec)
	if err != nil {
		// The built-ins are fixed and Register checked the rest: a
		// failure is a programming error every test catches.
		panic(err)
	}
	cat := &catalog{
		version: version, spec: spec, parser: parser,
		components: make(map[string]*component, len(defs)),
		views:      maps.Clone(l.views),
		content:    append(slices.Clone(contentKinds), names...),
	}
	for i := range defs {
		cat.components[defs[i].Name] = compileComponent(&defs[i])
	}
	l.built = cat
	return cat
}

func compileComponent(d *ComponentDef) *component {
	c := &component{params: make([]param, len(d.Params))}
	for i := range d.Params {
		p := &d.Params[i]
		def, _ := p.defaultValue()
		out := param{name: p.name, def: def}
		t := p.typ
		if t.kind == listType {
			out.list = true
			t = *t.of
		}
		switch t.kind {
		case componentsType:
			out.slot, out.accepts = true, t.values
		case anyType:
			out.slot, out.open = true, true
		default:
			// Plain data: the view reads it from the props.
		}
		if p.name == "value" && p.typ.kind == bindingType {
			c.field = true
		}
		c.params[i] = out
	}
	return c
}

// Spec returns the versioned LibrarySpec a model host sends with the prompt
// or checks programs with, custom components included. Keep its key order
// intact when transporting it: a component's property order is its
// argument order.
func (l *Library) Spec() json.RawMessage { return openuilang.MarshalJSON(l.catalog().spec) }

// NewSession returns an Idle session rendering with this library, which it
// freezes.
func (l *Library) NewSession() *Session { return &Session{cat: l.freeze()} }

// NewSession returns an Idle session rendering the built-in components.
func NewSession() *Session { return &Session{cat: defaultCatalog()} }

// LibrarySpec returns the built-in components' LibrarySpec; see
// Library.Spec.
func LibrarySpec() json.RawMessage { return openuilang.MarshalJSON(defaultCatalog().spec) }

func finite(v openuilang.Value) (float64, bool) {
	n, ok := v.(openuilang.Number)
	f := float64(n)
	return f, ok && !math.IsInf(f, 0) && !math.IsNaN(f)
}
