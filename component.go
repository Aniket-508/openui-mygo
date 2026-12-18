package openui

import (
	"strconv"
	"strings"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
)

type typeKind uint8

const (
	anyType typeKind = iota
	stringType
	numberType
	boolType
	enumType
	listType
	objectType
	recordType
	componentsType
	actionType
	unionType
	bindingType
)

// Type is what a component prop accepts. One Type gives both the signature
// the model reads in the prompt and the JSON Schema the parser checks
// arguments against, so the two cannot drift apart.
type Type struct {
	kind typeKind
	// values are an enum's literals or the component names of a slot.
	values []string
	// of is the item of a list or record, or the bound type of a binding;
	// options are a union's alternatives.
	of      *Type
	options []Type
	fields  []Param
}

// Any accepts every value, components included.
func Any() Type { return Type{kind: anyType} }

// String accepts a string.
func String() Type { return Type{kind: stringType} }

// Number accepts a number.
func Number() Type { return Type{kind: numberType} }

// Bool accepts a boolean.
func Bool() Type { return Type{kind: boolType} }

// Enum accepts one of the given strings. The prompt prints them in order.
func Enum(values ...string) Type { return Type{kind: enumType, values: values} }

// List accepts a list written [a, b] whose items are of type item.
func List(item Type) Type { return Type{kind: listType, of: &item} }

// Object accepts an object with the given fields, in order. Unlisted keys
// are kept unchecked.
func Object(fields ...Param) Type { return Type{kind: objectType, fields: fields} }

// Record accepts an object with any keys whose values are of type value,
// such as a check-box group's map of item names to booleans.
func Record(value Type) Type { return Type{kind: recordType, of: &value} }

// Components accepts one of the named components: a child slot. Wrap it in
// List for a slot holding several.
func Components(names ...string) Type { return Type{kind: componentsType, values: names} }

// Action accepts an action expression, such as @ToAssistant("Hi").
func Action() Type { return Type{kind: actionType} }

// Union accepts any of the given types.
func Union(types ...Type) Type { return Type{kind: unionType, options: types} }

// Binding marks a prop the model may bind two-way to a $variable, which
// the renderer reads and writes back as the user edits (spec §5.2). The
// signature is the only place a LibrarySpec marks it: `$binding<string>`.
func Binding(t Type) Type { return Type{kind: bindingType, of: &t} }

func (t Type) writeSignature(b *strings.Builder) {
	switch t.kind {
	case anyType:
		b.WriteString("any")
	case stringType:
		b.WriteString("string")
	case numberType:
		b.WriteString("number")
	case boolType:
		b.WriteString("boolean")
	case enumType:
		for i, v := range t.values {
			if i > 0 {
				b.WriteString(" | ")
			}
			b.WriteString(strconv.Quote(v))
		}
	case listType:
		grouped := t.of.alternation()
		if grouped {
			b.WriteByte('(')
		}
		t.of.writeSignature(b)
		if grouped {
			b.WriteByte(')')
		}
		b.WriteString("[]")
	case objectType:
		b.WriteByte('{')
		for i := range t.fields {
			if i > 0 {
				b.WriteString(", ")
			}
			t.fields[i].writeSignature(b)
		}
		b.WriteByte('}')
	case recordType:
		b.WriteString("Record<string, ")
		t.of.writeSignature(b)
		b.WriteByte('>')
	case componentsType:
		b.WriteString(strings.Join(t.values, " | "))
	case actionType:
		b.WriteString("ActionExpression")
	case unionType:
		for i, o := range t.options {
			if i > 0 {
				b.WriteString(" | ")
			}
			o.writeSignature(b)
		}
	case bindingType:
		b.WriteString("$binding<")
		t.of.writeSignature(b)
		b.WriteByte('>')
	}
}

// alternation reports a printed form with a top-level |, which a list must
// parenthesize.
func (t Type) alternation() bool {
	switch t.kind {
	case enumType, componentsType:
		return len(t.values) > 1
	case unionType:
		return len(t.options) > 1
	default:
		return false
	}
}

// schema is the LibrarySpec JSON Schema (prompt.md §2.3). A binding has its
// bound type's schema: $binding<…> lives only in the signature.
func (t Type) schema() *openuilang.Map {
	switch t.kind {
	case stringType:
		return object("type", openuilang.String("string"))
	case numberType:
		return object("type", openuilang.String("number"))
	case boolType:
		return object("type", openuilang.String("boolean"))
	case enumType:
		return object("type", openuilang.String("string"), "enum", texts(t.values...))
	case listType:
		return object("type", openuilang.String("array"), "items", t.of.schema())
	case objectType:
		return objectSchema(t.fields)
	case recordType:
		return object("type", openuilang.String("object"), "additionalProperties", t.of.schema())
	case componentsType:
		if len(t.values) == 1 {
			return reference(t.values[0])
		}
		refs := make(openuilang.List, len(t.values))
		for i, name := range t.values {
			refs[i] = reference(name)
		}
		return object("anyOf", refs)
	case actionType:
		return reference("ActionExpression")
	case unionType:
		options := make(openuilang.List, len(t.options))
		for i, o := range t.options {
			options[i] = o.schema()
		}
		return object("anyOf", options)
	case bindingType:
		return t.of.schema()
	default:
		return openuilang.NewMap(0)
	}
}

// Param is one positional prop of a component, or one field of an Object.
// A component's param order is OpenUI's positional ABI: the model writes
// Input("q", null, "email"), so reordering params silently changes the
// meaning of every stored program. Append new params; never move one.
type Param struct {
	name     string
	typ      Type
	required bool
	// def is the default, when hasDefault: the value a renderer reads for
	// an absent prop, and the parser's replacement for an invalid one.
	def        any
	hasDefault bool
}

// Required is a param the model must pass, and not as null.
func Required(name string, t Type) Param { return Param{name: name, typ: t, required: true} }

// Optional is a param the model may leave out or pass as null.
func Optional(name string, t Type) Param { return Param{name: name, typ: t} }

// Default sets the value used when the argument is missing or invalid: a
// Go value as openuilang.FromGo converts it.
func (p Param) Default(v any) Param {
	p.def, p.hasDefault = v, true
	return p
}

func (p Param) writeSignature(b *strings.Builder) {
	b.WriteString(p.name)
	if !p.required {
		b.WriteByte('?')
	}
	b.WriteString(": ")
	p.typ.writeSignature(b)
}

// defaultValue converts the default; built-in defaults always convert, and
// Register checks a custom one before it is used.
func (p Param) defaultValue() (openuilang.Value, error) {
	if !p.hasDefault {
		return nil, nil
	}
	return openuilang.FromGo(p.def)
}

// ComponentDef is a component the model can call by name with positional
// arguments: the built-ins are defined with it too, so a custom component
// reaches the spec, the prompt and the parser by the same path.
type ComponentDef struct {
	Name        string
	Description string
	Params      []Param
}

// Signature is the model-facing signature, such as
// `Badge(label: string, tone?: "green" | "red")`.
func (d *ComponentDef) Signature() string {
	var b strings.Builder
	b.WriteString(d.Name)
	b.WriteByte('(')
	for i := range d.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		d.Params[i].writeSignature(&b)
	}
	b.WriteByte(')')
	return b.String()
}

// objectSchema is params as an object schema: property order is positional
// order, and a required param may follow optional ones, as upstream's
// SwitchItem(label?, description?, name) does.
func objectSchema(params []Param) *openuilang.Map {
	props := openuilang.NewMap(len(params))
	required := openuilang.List{}
	for i := range params {
		p := &params[i]
		s := p.typ.schema()
		if def, err := p.defaultValue(); err == nil && p.hasDefault {
			s.Set("default", def)
		}
		if p.required {
			required = append(required, openuilang.String(p.name))
		}
		props.Set(p.name, s)
	}
	return object("type", openuilang.String("object"), "properties", props, "required", required)
}

// object builds a JSON object from key, value pairs, keeping their order:
// openuilang reads a component's params in the order its properties are
// written.
func object(pairs ...any) *openuilang.Map {
	m := openuilang.NewMap(len(pairs) / 2)
	for i := 0; i < len(pairs); i += 2 {
		m.Set(pairs[i].(string), pairs[i+1].(openuilang.Value))
	}
	return m
}

func texts(values ...string) openuilang.List {
	out := make(openuilang.List, len(values))
	for i, v := range values {
		out[i] = openuilang.String(v)
	}
	return out
}

func reference(name string) *openuilang.Map {
	return object("$ref", openuilang.String("#/$defs/"+name))
}
