package openui

import (
	"encoding/json"
	"strconv"
	"strings"
	"sync"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
)

// The library's identity. Stored messages carry "id@version" and are only
// read back by the same library and version: a different catalog could give
// the same positional arguments another meaning.
const (
	libraryID      = "openui-mygo"
	libraryVersion = "0.2.0"
)

// A schema is one prop's JSON Schema together with how the model-facing
// signature prints it and, for child slots, which components it takes.
type schema struct {
	json *openuilang.Map
	sig  string
	// slot lists the components a child slot accepts; list reports an array
	// of them rather than a single child.
	slot []string
	list bool
}

// A param is one positional argument. The order of a component's params is
// OpenUI's positional ABI: the model writes Input("q", null, "email"), so
// reordering them silently changes the meaning of every stored program.
type param struct {
	name     string
	schema   schema
	required bool
}

type component struct {
	name, description string
	params            []param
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

func primitive(typ string) schema {
	return schema{json: object("type", openuilang.String(typ)), sig: typ}
}

var (
	stringSchema  = primitive("string")
	numberSchema  = primitive("number")
	booleanSchema = primitive("boolean")
	// binding is a string prop the model may bind to a $variable. Its
	// signature is the only place a LibrarySpec marks a prop bindable
	// (prompt.md §2.3), which is what makes the runtime keep the Binding
	// instead of reading the variable's value.
	binding = schema{json: object("type", openuilang.String("string")), sig: "$binding<string>"}
)

func ref(name string) schema {
	return schema{json: object("$ref", openuilang.String("#/$defs/"+name)), sig: name, slot: []string{name}}
}

func oneOf(names ...string) schema {
	refs := make(openuilang.List, len(names))
	for i, name := range names {
		refs[i] = ref(name).json
	}
	return schema{json: object("anyOf", refs), sig: strings.Join(names, " | "), slot: names}
}

func list(items schema) schema {
	sig := items.sig
	if _, union := items.json.Get("anyOf"); union {
		sig = "(" + sig + ")"
	}
	return schema{json: object("type", openuilang.String("array"), "items", items.json), sig: sig + "[]", slot: items.slot, list: true}
}

// enum is a closed set of strings. A choice also defaults to its first value,
// which the renderer shows when the model leaves the argument out.
func enum(values ...string) schema {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = strconv.Quote(v)
	}
	return schema{json: object("type", openuilang.String("string"), "enum", texts(values...)), sig: strings.Join(quoted, " | ")}
}

func choice(values ...string) schema {
	s := enum(values...)
	s.json.Set("default", openuilang.String(values[0]))
	return s
}

func shape(params ...param) schema {
	props := openuilang.NewMap(len(params))
	sigs := make([]string, len(params))
	for i, p := range params {
		props.Set(p.name, p.schema.json)
		sigs[i] = p.signature()
	}
	return schema{json: object("type", openuilang.String("object"), "properties", props), sig: "{ " + strings.Join(sigs, ", ") + " }"}
}

func (p param) signature() string {
	if p.required {
		return p.name + ": " + p.schema.sig
	}
	return p.name + "?: " + p.schema.sig
}

func req(name string, s schema) param { return param{name, s, true} }
func opt(name string, s schema) param { return param{name, s, false} }

// catalog lists the components in the order the prompt teaches them.
var catalog = func() []component {
	content := oneOf("Stack", "Card", "TextContent", "Form", "FormControl", "Input",
		"Buttons", "Button", "Select", "Tabs", "Table", "BarChart")
	children := list(content)
	size := choice("medium", "small", "large")
	rules := shape(opt("required", booleanSchema), opt("email", booleanSchema), opt("url", booleanSchema),
		opt("numeric", booleanSchema), opt("min", numberSchema), opt("max", numberSchema),
		opt("minLength", numberSchema), opt("maxLength", numberSchema), opt("pattern", stringSchema))
	wrap := primitive("boolean")
	wrap.json.Set("default", openuilang.Bool(false))
	layout := []param{
		opt("direction", choice("column", "row")), opt("gap", choice("m", "none", "s", "l")),
		opt("align", choice("stretch", "start", "center", "end")),
		opt("justify", choice("start", "center", "end", "between")), opt("wrap", wrap),
	}
	return []component{
		{"Stack", "Page root or nested layout; defaults to a column.", append([]param{req("children", children)}, layout...)},
		{"Card", "Group related content. Use clear for an unframed group.", append([]param{
			req("children", children), opt("variant", choice("card", "clear")),
		}, layout...)},
		{"TextContent", "Plain text. Use large-heavy for a title.", []param{
			req("text", stringSchema), opt("size", choice("default", "small", "large", "small-heavy", "large-heavy")),
		}},
		{"Form", "Unique form name. Fields appear before the buttons.", []param{
			req("name", stringSchema), req("buttons", ref("Buttons")), opt("fields", list(ref("FormControl"))),
		}},
		{"FormControl", "Label a field and optionally show help.", []param{
			req("label", stringSchema), req("input", oneOf("Input", "Select")), opt("hint", stringSchema),
		}},
		{"Input", "Single-line field. Use email: true in rules for validation.", []param{
			req("name", stringSchema), opt("placeholder", stringSchema), opt("type", choice("text", "email")),
			opt("rules", rules), opt("value", binding),
		}},
		{"Buttons", "Ordered button group.", []param{
			req("buttons", list(ref("Button"))), opt("direction", choice("row", "column")),
		}},
		{"Button", "Always give an action. Only the first form button defaults to submit.", []param{
			req("label", stringSchema), opt("action", schema{json: ref("ActionExpression").json, sig: "ActionExpression"}),
			opt("variant", choice("primary", "secondary")), opt("type", enum("submit", "button")), opt("size", size),
		}},
		{"Select", "One choice. Bind the value, not the display label.", []param{
			req("name", stringSchema), req("items", list(ref("SelectItem"))),
			opt("placeholder", stringSchema), opt("rules", rules), opt("value", binding), opt("size", size),
		}},
		{"SelectItem", "Unique option value and display label.", []param{req("value", stringSchema), req("label", stringSchema)}},
		{"Tabs", "Show one panel at a time. The first is initially selected.", []param{req("items", list(ref("TabItem")))}},
		{"TabItem", "Stable value, tab label and panel.", []param{
			req("value", stringSchema), req("trigger", stringSchema), req("content", children),
		}},
		{"Table", "Compare rows using equal-length columns.", []param{req("columns", list(ref("Col")))}},
		{"Col", "One cell per row.", []param{
			req("label", stringSchema),
			req("data", list(schema{json: object("anyOf", openuilang.List{stringSchema.json, numberSchema.json}), sig: "string | number"})),
			opt("type", enum("string", "number")),
		}},
		{"BarChart", "Compare categories. Height in pixels.", []param{
			req("labels", list(stringSchema)), req("series", list(ref("Series"))),
			opt("variant", choice("vertical", "horizontal")), opt("xLabel", stringSchema), opt("yLabel", stringSchema),
			opt("height", numberSchema),
		}},
		{"Series", "One finite number per chart label.", []param{req("category", stringSchema), req("values", list(numberSchema))}},
	}
}()

// rootSlot is what the root may be: any content component, like a child.
var rootSlot = catalog[0].params[0].schema.slot

func lookup(name string) *component {
	for i := range catalog {
		if catalog[i].name == name {
			return &catalog[i]
		}
	}
	return nil
}

// actionExpression is the shape an action prop takes once evaluated, for
// hosts that validate the LibrarySpec as JSON Schema.
func actionExpression() *openuilang.Map {
	str := stringSchema.json
	return object("anyOf", openuilang.List{
		object("type", openuilang.String("object"),
			"properties", object("type", object("const", openuilang.String("open_url")), "url", str),
			"required", texts("type", "url")),
		object("type", openuilang.String("object"),
			"properties", object("type", object("const", openuilang.String("continue_conversation")), "context", openuilang.NewMap(0)),
			"required", texts("type")),
		object("type", openuilang.String("object"),
			"properties", object("type", str, "params", object("type", openuilang.String("object"))),
			"required", texts("type")),
	})
}

// spec is the LibrarySpec (prompt.md §2), built once from catalog.
var spec = func() *openuilang.Map {
	properties := openuilang.NewMap(len(catalog))
	defs := openuilang.NewMap(len(catalog) + 1)
	components := openuilang.NewMap(len(catalog))
	for _, c := range catalog {
		props := openuilang.NewMap(len(c.params))
		var required openuilang.List
		sigs := make([]string, len(c.params))
		for i, p := range c.params {
			props.Set(p.name, p.schema.json)
			if p.required {
				required = append(required, openuilang.String(p.name))
			}
			sigs[i] = p.signature()
		}
		properties.Set(c.name, ref(c.name).json)
		defs.Set(c.name, object("type", openuilang.String("object"), "properties", props,
			"required", required, "description", openuilang.String(c.description)))
		components.Set(c.name, object("description", openuilang.String(c.description),
			"signature", openuilang.String(c.name+"("+strings.Join(sigs, ", ")+")")))
	}
	defs.Set("ActionExpression", actionExpression())
	return object(
		"id", openuilang.String(libraryID), "version", openuilang.String(libraryVersion), "root", openuilang.String("Stack"),
		"schema", object("type", openuilang.String("object"), "properties", properties, "$defs", defs,
			"functions", openuilang.NewMap(0), "actions", openuilang.NewMap(0)),
		"components", components, "functions", openuilang.NewMap(0), "actions", openuilang.NewMap(0),
	)
}()

// library parses spec once. The catalog is fixed at compile time, so a
// failure is a programming error caught by every test, never a runtime one.
var library = sync.OnceValue(func() *openuilang.Library {
	lib, err := openuilang.NewLibrary(spec)
	if err != nil {
		panic(err)
	}
	return lib
})

// LibrarySpec returns the versioned LibrarySpec a model host sends with the
// prompt or uses to check programs. Keep its key order intact when
// transporting it: a component's property order is its argument order.
func LibrarySpec() json.RawMessage { return openuilang.MarshalJSON(spec) }
