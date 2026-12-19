package openui

import (
	"fmt"
	"hash/fnv"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
)

// The library's identity. Stored messages carry "id@version" and are only
// read back by the same library and version: a different catalog could give
// the same positional arguments another meaning.
const (
	libraryID      = "openui-mygo"
	libraryVersion = "1.0.0"
)

// contentKinds are what a page, a card or a panel may hold: upstream's
// ContentChildUnion plus the chat library's ListBlock and FollowUpBlock,
// the layout containers and the standalone controls this catalog has always
// accepted. Custom components join them. Tag is a table cell, never a
// direct child.
var contentKinds = []string{
	"Stack", "Card", "CardHeader", "TextContent", "MarkDownRenderer", "Callout", "Image", "CodeBlock",
	"Separator", "Tabs", "Accordion", "Steps", "Table", "TagBlock", "ListBlock", "FollowUpBlock",
	"BarChart", "LineChart", "HorizontalBarChart", "PieChart", "Form", "FormControl", "Input",
	"TextArea", "Select", "CheckBoxGroup", "RadioGroup", "SwitchGroup", "Buttons", "Button",
}

// choice is an optional enum in upstream order with the value a renderer
// shows when the model leaves it out.
func choice(name string, def string, values ...string) Param {
	return Optional(name, Enum(values...)).Default(def)
}

func rules() Param {
	return Optional("rules", Object(
		Optional("required", Bool()), Optional("email", Bool()), Optional("url", Bool()),
		Optional("numeric", Bool()), Optional("min", Number()), Optional("max", Number()),
		Optional("minLength", Number()), Optional("maxLength", Number()), Optional("pattern", String()),
	))
}

// builtins defines the catalog in the order the prompt teaches it. Each
// matches the official @openuidev/react-ui component of the same name by
// param names, order and required-ness (TestOfficialABI); the content
// slots also take the custom components.
func builtins(custom []string) []ComponentDef {
	content := List(Components(append(append([]string(nil), contentKinds...), custom...)...))
	flex := []Param{
		choice("direction", "column", "row", "column"),
		choice("gap", "m", "none", "xs", "s", "m", "l", "xl", "2xl"),
		choice("align", "stretch", "start", "center", "end", "stretch", "baseline"),
		choice("justify", "start", "start", "center", "end", "between", "around", "evenly"),
		Optional("wrap", Bool()).Default(false),
	}
	text := Optional("value", Binding(String()))
	size := choice("size", "medium", "small", "medium", "large")
	series := Required("series", List(Components("Series")))
	disclosure := []Param{Required("value", String()), Required("trigger", String()), Required("content", content)}
	params := func(groups ...[]Param) []Param {
		var out []Param
		for _, g := range groups {
			out = append(out, g...)
		}
		return out
	}
	return []ComponentDef{
		// Layout
		{
			"Stack", "Page root or nested flex layout. Defaults to a column; use row with wrap for grids.",
			params([]Param{Required("children", content)}, flex),
		},
		{
			"Card", "Group related content. card is framed, sunk is recessed, clear is unframed. Cards share space in rows.",
			params([]Param{Required("children", content), choice("variant", "card", "card", "sunk", "clear")}, flex),
		},
		{
			"Tabs", "Alternate views of related content. Put the initial tab first.",
			[]Param{Required("items", List(Components("TabItem")))},
		},
		{"TabItem", "Inside Tabs only. value is a stable unique id, trigger is the tab label.", disclosure},
		{
			"Accordion", "Collapsible sections. The first section starts open.",
			[]Param{Required("items", List(Components("AccordionItem")))},
		},
		{"AccordionItem", "Inside Accordion only. value is a unique id, trigger is the section title.", disclosure},
		{"Steps", "Step-by-step guide.", []Param{Required("items", List(Components("StepsItem")))}},
		{
			"StepsItem", "Inside Steps only. Title and details text for one step.",
			[]Param{Required("title", String()), Required("details", String())},
		},
		{"Separator", "Visual divider between content sections.", []Param{
			choice("orientation", "horizontal", "horizontal", "vertical"), Optional("decorative", Bool()),
		}},
		// Content
		{
			"CardHeader", "Header with optional title and subtitle. Put it first in a Card.",
			[]Param{Optional("title", String()), Optional("subtitle", String())},
		},
		{"TextContent", "Plain text, not markup. Use large-heavy for a title.", []Param{
			Required("text", String()),
			choice("size", "default", "small", "default", "large", "small-heavy", "large-heavy"),
		}},
		{"MarkDownRenderer", "Markdown text: headings, lists, quotes, code, emphasis and links. Optional container variant.", []Param{
			Required("textMarkdown", String()), choice("variant", "clear", "clear", "card", "sunk"),
		}},
		{"Callout", "Callout banner. Bind visible to a $boolean to let the user dismiss it.", []Param{
			Required("variant", Enum("info", "warning", "error", "success", "neutral")),
			Required("title", String()), Required("description", String()),
			Optional("visible", Binding(Bool())),
		}},
		{
			"Image", "Image with alt text and an optional URL. alt comes first.",
			[]Param{Required("alt", String()), Optional("src", String())},
		},
		{
			"CodeBlock", "Monospaced code block with a language label.",
			[]Param{Required("language", String()), Required("codeString", String())},
		},
		// Tables and data display
		{
			"Table", "Compare rows of data. Columns hold one cell per row.",
			[]Param{Required("columns", List(Components("Col")))},
		},
		{"Col", "Inside Table only. data is an array of values or components (Tag, Button) in row order.", []Param{
			Required("label", String()), Required("data", Any()),
			Optional("type", Enum("string", "number", "action")),
		}},
		{
			"TagBlock", "A row of tags. tags is an array of strings.",
			[]Param{Required("tags", List(String())), choice("size", "md", "sm", "md", "lg")},
		},
		{"Tag", "Styled tag for Col cells. Choose a variant by value.", []Param{
			Required("text", String()), Optional("icon", Any()), choice("size", "md", "sm", "md", "lg"),
			choice("variant", "neutral", "neutral", "info", "success", "warning", "danger"),
		}},
		{"ListBlock", "Numbered or image list of ListItem references.", []Param{
			Required("items", List(Components("ListItem"))),
			choice("variant", "number", "number", "image"), choice("size", "default", "default", "small"),
		}},
		{"ListItem", "Inside ListBlock only. With an action the item becomes clickable.", []Param{
			Required("title", String()), Optional("subtitle", String()),
			Optional("image", Object(Required("src", String()), Required("alt", String()))),
			Optional("actionLabel", String()), Optional("action", Action()),
		}},
		{
			"FollowUpBlock", "Clickable follow-up suggestions at the end of a response.",
			[]Param{Required("items", List(Components("FollowUpItem")))},
		},
		{
			"FollowUpItem", "Inside FollowUpBlock only. Clicking sends the text as a user message.",
			[]Param{Required("text", String())},
		},
		// Charts
		{"BarChart", "Vertical bars comparing categories. One label per value; height is in pixels.", []Param{
			Required("labels", List(String())), series, choice("variant", "grouped", "grouped", "stacked"),
			Optional("xLabel", String()), Optional("yLabel", String()), Optional("height", Number()),
			Optional("stackGroups", Record(String())),
		}},
		{"LineChart", "Lines over categories for trends. One label per value; null leaves a gap.", []Param{
			Required("labels", List(String())), series, choice("variant", "linear", "linear", "natural", "step"),
			Optional("xLabel", String()), Optional("yLabel", String()), Optional("height", Number()),
		}},
		{"HorizontalBarChart", "Horizontal bars for long category labels or ranked lists.", []Param{
			Required("labels", List(String())), series, choice("variant", "grouped", "grouped", "stacked"),
			Optional("xLabel", String()), Optional("yLabel", String()),
		}},
		// Null items pass value checks, so a plain number list allows gaps.
		{
			"Series", "Inside a chart only. A series name and one number per label; null for a missing value.",
			[]Param{Required("category", String()), Required("values", List(Number()))},
		},
		{"PieChart", "Circular slices from plucked arrays: one non-negative value per label.", []Param{
			Required("labels", List(String())), Required("values", List(Number())),
			choice("variant", "pie", "pie", "donut"), choice("appearance", "circular", "circular", "semiCircular"),
		}},
		// Forms
		{"Form", "Give each form a unique name. Fields appear above the buttons.", []Param{
			Required("name", String()), Required("buttons", Components("Buttons")),
			Optional("fields", List(Components("FormControl"))).Default([]any{}),
		}},
		{"FormControl", "Label one input. Use hint for short help text.", []Param{
			Required("label", String()),
			Required("input", Components("Input", "TextArea", "Select", "CheckBoxGroup", "RadioGroup")),
			Optional("hint", String()),
		}},
		{"Input", "Single-line field. Use a unique field name; set email: true in rules for validation.", []Param{
			Required("name", String()), Optional("placeholder", String()),
			choice("type", "text", "text", "email", "password", "number", "url"), rules(), text,
		}},
		{"TextArea", "Multi-line field. rows sets the visible height.", []Param{
			Required("name", String()), Optional("placeholder", String()), Optional("rows", Number()), rules(), text,
		}},
		{"Select", "Single choice. Bind the item's value, not its label.", []Param{
			Required("name", String()), Required("items", List(Components("SelectItem"))),
			Optional("placeholder", String()), rules(), text, size,
		}},
		{
			"SelectItem", "Inside Select only. Use a unique value and a readable label.",
			[]Param{Required("value", String()), Required("label", String())},
		},
		{"CheckBoxGroup", "Several independent checkboxes. The value maps item names to booleans.", []Param{
			Required("name", String()), Required("items", List(Components("CheckBoxItem"))), rules(),
			Optional("value", Binding(Record(Bool()))),
		}},
		{"CheckBoxItem", "Inside CheckBoxGroup only. name is the key in the group's value.", []Param{
			Required("label", String()), Required("description", String()), Required("name", String()),
			Optional("defaultChecked", Bool()),
		}},
		{"RadioGroup", "Single choice shown as radio buttons. The value is the chosen item's value.", []Param{
			Required("name", String()), Required("items", List(Components("RadioItem"))),
			Optional("defaultValue", String()), rules(), text,
		}},
		{"RadioItem", "Inside RadioGroup only. Use a unique value.", []Param{
			Required("label", String()), Required("description", String()), Required("value", String()),
		}},
		{"SwitchGroup", "Group of switch toggles. The value maps item names to booleans.", []Param{
			Required("name", String()), Required("items", List(Components("SwitchItem"))),
			choice("variant", "clear", "clear", "card", "sunk"), Optional("value", Binding(Record(Bool()))),
		}},
		{"SwitchItem", "Inside SwitchGroup only. name is the key in the group's value.", []Param{
			Optional("label", String()), Optional("description", String()), Required("name", String()),
			Optional("defaultChecked", Bool()),
		}},
		// Buttons
		{"Buttons", "Ordered button group. Use column when labels are long.", []Param{
			Required("buttons", List(Components("Button"))), choice("direction", "row", "row", "column"),
		}},
		{"Button", "Clickable button. In a form, a primary button validates the fields before it sends, runs a mutation or a custom action.", []Param{
			Required("label", String()), Optional("action", Action()),
			choice("variant", "primary", "primary", "secondary", "tertiary"),
			choice("type", "normal", "normal", "destructive"),
			choice("size", "medium", "extra-small", "small", "medium", "large"),
		}},
	}
}

// export builds the versioned LibrarySpec (prompt.md §2) from defs: the
// parser reads this very value, so prompt and parser share one source.
// Preserve key order when transporting it: property order is the ABI.
func export(defs []ComponentDef, version string) *openuilang.Map {
	properties := openuilang.NewMap(len(defs))
	schemas := openuilang.NewMap(len(defs) + 1)
	components := openuilang.NewMap(len(defs))
	for i := range defs {
		d := &defs[i]
		properties.Set(d.Name, reference(d.Name))
		s := objectSchema(d.Params)
		s.Set("description", openuilang.String(d.Description))
		schemas.Set(d.Name, s)
		components.Set(d.Name, object("signature", openuilang.String(d.Signature()),
			"description", openuilang.String(d.Description)))
	}
	// LibrarySpec §2.3 defines this shared legacy schema for hosts that
	// validate the spec as JSON Schema. Execution still needs a real action
	// plan: an object literal shaped like one never acts.
	str := object("type", openuilang.String("string"))
	schemas.Set("ActionExpression", object("anyOf", openuilang.List{
		object("type", openuilang.String("object"),
			"properties", object("type", object("const", openuilang.String("open_url")), "url", str),
			"required", texts("type", "url")),
		object("type", openuilang.String("object"),
			"properties", object("type", object("const", openuilang.String("continue_conversation")), "context", str),
			"required", texts("type")),
		object("type", openuilang.String("object"),
			"properties", object("type", str, "params", object("type", openuilang.String("object"))),
			"required", texts("type")),
	}))
	return object(
		"id", openuilang.String(libraryID), "version", openuilang.String(version), "root", openuilang.String("Stack"),
		"schema", object("type", openuilang.String("object"), "properties", properties, "$defs", schemas,
			"functions", openuilang.NewMap(0), "actions", openuilang.NewMap(0)),
		"components", components, "functions", openuilang.NewMap(0), "actions", openuilang.NewMap(0),
	)
}

// schemaVersion distinguishes a library with custom components: a stored
// message only loads into a library whose components read its arguments
// the same way. The FNV-1a hash covers the ordered signatures and
// descriptions and the schemas (including nested defaults).
func schemaVersion(defs []ComponentDef) string {
	h := fnv.New64a()
	for i := range defs {
		_, _ = h.Write([]byte(defs[i].Signature()))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(defs[i].Description))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write(openuilang.MarshalJSON(objectSchema(defs[i].Params)))
		_, _ = h.Write([]byte{0})
	}
	return fmt.Sprintf("%s+%016x", libraryVersion, h.Sum64())
}
