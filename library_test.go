package openui_test

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

// abiParam is what makes a positional argument mean the same thing.
type abiParam struct {
	name               string
	required, bindable bool
}

// bindingProp matches a prop the signature marks $binding<…>, the only
// place a LibrarySpec says so.
var bindingProp = regexp.MustCompile(`(\w+)\??: \$binding<`)

// abi reads each component's params from a LibrarySpec.
func abi(t *testing.T, data []byte) map[string][]abiParam {
	t.Helper()
	v, err := openuilang.ParseJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string][]abiParam)
	components, _ := lookup(v, "components").(*openuilang.Map)
	for name, about := range components.All() {
		def := lookup(v, "schema", "$defs", name)
		required, _ := lookup(def, "required").(openuilang.List)
		signature, _ := lookup(about, "signature").(openuilang.String)
		var bound []string
		for _, m := range bindingProp.FindAllStringSubmatch(string(signature), -1) {
			bound = append(bound, m[1])
		}
		props, _ := lookup(def, "properties").(*openuilang.Map)
		for prop, schema := range props.All() {
			_, fallback := schema.(*openuilang.Map).Get("default")
			out[name] = append(out[name], abiParam{
				name: prop,
				// The model must write a param that is required and has no
				// default. zod lists a defaulted param as required, though
				// the official signature prints it optional (Form's fields).
				required: !fallback && slices.Contains(required, openuilang.Value(openuilang.String(prop))),
				bindable: slices.Contains(bound, prop),
			})
		}
	}
	return out
}

// TestOfficialABI keeps the catalog compatible with programs written for
// the official prompt: every component matches @openuidev/react-ui's
// component of the same name argument for argument. Regenerate the
// official spec with internal/official/export.mjs.
func TestOfficialABI(t *testing.T) {
	data, err := os.ReadFile("testdata/official-library.json")
	if err != nil {
		t.Fatal(err)
	}
	official := abi(t, data)
	ours := abi(t, openui.LibrarySpec())
	if len(ours) != 42 {
		t.Fatalf("expected 42 components, have %d", len(ours))
	}
	for name, params := range ours {
		if want, ok := official[name]; !ok {
			t.Errorf("%s is not an official component", name)
		} else if !slices.Equal(params, want) {
			t.Errorf("%s params\n have %+v\n want %+v", name, params, want)
		}
	}
}

func badge() openui.ComponentDef {
	return openui.ComponentDef{Name: "Badge", Description: "Status label", Params: []openui.Param{
		openui.Required("label", openui.String()),
		openui.Optional("tone", openui.Enum("green", "red")).Default("green"),
		openui.Optional("count", openui.Number()).Default(3),
	}}
}

func customLibrary(t *testing.T) *openui.Library {
	t.Helper()
	lib := openui.NewLibrary()
	err := lib.Register(badge(), func(c *ui.Context, p openui.Props) {
		ui.Text(c.Key(p.Key()), fmt.Sprintf("%s: %s (%g)", p.String("tone"), p.String("label"), p.Number("count")))
	})
	if err != nil {
		t.Fatal(err)
	}
	err = lib.Register(openui.ComponentDef{Name: "Panel", Description: "Titled group", Params: []openui.Param{
		openui.Required("title", openui.String()),
		openui.Required("body", openui.List(openui.Components("Badge", "TextContent"))),
	}}, func(c *ui.Context, p openui.Props) {
		ui.Column(c.Key(p.Key())).Children(func() {
			ui.Text(c, "Panel "+p.String("title"))
			p.Children("body")
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	return lib
}

func TestCustomComponentSpec(t *testing.T) {
	lib := customLibrary(t)
	if prompt := lib.SystemPrompt(openui.PromptOptions{}); !strings.Contains(prompt, `Badge(label: string, tone?: "green" | "red", count?: number)`) {
		t.Fatal("the prompt does not teach the custom component")
	}
	spec := abi(t, lib.Spec())
	want := []abiParam{{"label", true, false}, {"tone", false, false}, {"count", false, false}}
	if !slices.Equal(spec["Badge"], want) {
		t.Fatalf("Badge params %+v", spec["Badge"])
	}
	v, _ := openuilang.ParseJSON(lib.Spec())
	defs := lookup(v, "schema", "$defs")
	tone := lookup(defs, "Badge", "properties", "tone", "default")
	if tone != openuilang.String("green") {
		t.Fatalf("tone default %v", tone)
	}
	// A custom component is content like any built-in.
	for _, slot := range [][2]string{{"Stack", "children"}, {"Card", "children"}, {"TabItem", "content"}, {"AccordionItem", "content"}} {
		refs := lookup(defs, slot[0], "properties", slot[1], "items", "anyOf").(openuilang.List)
		if !slices.ContainsFunc(refs, func(ref openuilang.Value) bool {
			return lookup(ref, "$ref") == openuilang.String("#/$defs/Badge")
		}) {
			t.Errorf("%s %s does not take Badge", slot[0], slot[1])
		}
	}
}

func lookup(v openuilang.Value, keys ...string) openuilang.Value {
	for _, k := range keys {
		m, _ := v.(*openuilang.Map)
		v, _ = m.Get(k)
	}
	return v
}

func TestCustomComponentRenders(t *testing.T) {
	lib := customLibrary(t)
	s := lib.NewSession()
	id := s.Begin()
	for _, part := range []string{
		"root = Stack([Card([status]), box, change])\n$status = \"Ready\"\n",
		"status = Badge($status)\nbox = Panel(\"A\", [Badge(\"Inner\", \"red\", 2)])\n",
		"change = Button(\"Go\", @Set($status, \"Running\"))",
	} {
		if !s.Push(id, part) {
			t.Fatal(s.Diagnostics())
		}
	}
	if !s.Finish(id) || len(s.Diagnostics()) != 0 {
		t.Fatal(s.Diagnostics())
	}
	tt := ui.NewTester(s.Render, 400, 400)
	if !tt.HasText("green: Ready (3)") || !tt.HasText("Panel A") || !tt.HasText("red: Inner (2)") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("Go"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("green: Running (3)") {
		t.Fatal(tt.Texts())
	}
	// A stored reply names its library: one without Badge must not read it.
	if openui.NewSession().LoadMessage(s.StoredMessage()) {
		t.Fatal("a library without the custom components loaded the reply")
	}
	if other := lib.NewSession(); !other.LoadMessage(s.StoredMessage()) || other.State()["$status"] != "Running" {
		t.Fatal(other.Diagnostics())
	}
}

func TestPanickingViewIsContained(t *testing.T) {
	lib := openui.NewLibrary()
	err := lib.Register(openui.ComponentDef{Name: "Boom", Description: "Always fails"}, func(c *ui.Context, _ openui.Props) {
		ui.Column(c).Children(func() {
			ui.Text(c, "half built")
			panic("broken view")
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	s := lib.NewSession()
	if !s.Replace("root = Stack([Boom(), TextContent(\"after\")])") {
		t.Fatal(s.Diagnostics())
	}
	tt := ui.NewTester(s.Render, 400, 300)
	if !tt.HasText("Boom failed to render") || !tt.HasText("after") || slices.Contains(tt.Texts(), "half built") {
		t.Fatal(tt.Texts())
	}
	issues := s.Diagnostics()
	if len(issues) != 1 || issues[0].Code != "view-panic" || issues[0].Component != "Boom" {
		t.Fatal(issues)
	}
}

func TestRegisterRejects(t *testing.T) {
	lib := customLibrary(t)
	before := string(lib.Spec())
	view := func(*ui.Context, openui.Props) {}
	for _, def := range []openui.ComponentDef{
		badge(),
		{Name: "Stack"},
		{Name: "Sum"},
		{Name: "ActionExpression"},
		{Name: "lower"},
		{Name: "Banner", Params: []openui.Param{
			openui.Optional("hint", openui.String()), openui.Required("label", openui.String()),
		}},
		{Name: "Banner", Params: []openui.Param{openui.Required("onClick", openui.Action())}},
		{Name: "Banner", Params: []openui.Param{openui.Optional("value", openui.Binding(openui.String()))}},
		{Name: "Banner", Params: []openui.Param{openui.Optional("n", openui.Number()).Default("three")}},
		{Name: "Banner", Params: []openui.Param{openui.Required("body", openui.Components("Missing"))}},
		{Name: "Banner", Params: []openui.Param{openui.Required("a", openui.String()), openui.Required("a", openui.String())}},
	} {
		if lib.Register(def, view) == nil {
			t.Errorf("accepted %+v", def)
		}
	}
	if string(lib.Spec()) != before {
		t.Fatal("a rejected definition changed the library")
	}
	lib.NewSession()
	if err := lib.Register(openui.ComponentDef{Name: "Late"}, view); !errors.Is(err, openui.ErrFrozen) {
		t.Fatal(err)
	}
	if strings.Contains(string(lib.Spec()), "Late") {
		t.Fatal("a frozen library changed")
	}
}
