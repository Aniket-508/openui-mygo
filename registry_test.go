package openui_test

import (
	"testing"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

func TestRegistryOwnsNestedTypesAndDefaults(t *testing.T) {
	build := func(tone string) *openui.Library {
		t.Helper()
		names := []string{"TextContent"}
		enum := []string{"red", "green"}
		fields := []openui.Param{openui.Optional("tone", openui.Enum(enum...)).Default(tone)}
		data := map[string]any{"tone": tone}
		lib := openui.NewLibrary()
		if err := lib.Register(openui.ComponentDef{Name: "Panel", Params: []openui.Param{
			openui.Required("body", openui.Components(names...)),
			openui.Optional("style", openui.Object(fields...)).Default(data),
		}}, func(c *ui.Context, p openui.Props) {
			p.Children("body")
			style := p.Value("style").(*openuilang.Map)
			v, _ := style.Get("tone")
			ui.Text(c, string(v.(openuilang.String)))
		}); err != nil {
			t.Fatal(err)
		}
		data["tone"] = "changed"
		enum[0] = "changed"
		fields[0] = openui.Required("count", openui.Number())
		lib.NewSession()
		names[0] = "Input"
		return lib
	}
	lib := build("red")
	s := lib.NewSession()
	s.Replace(`root = Panel(TextContent("Child"))`)
	tt := ui.NewTester(s.Render, 300, 200)
	if !tt.HasText("Child") || !tt.HasText("red") || len(s.Diagnostics()) != 0 {
		t.Fatal(tt.Texts(), s.Diagnostics())
	}
	raw := s.StoredMessage()
	if !build("red").NewSession().LoadMessage(raw) || build("green").NewSession().LoadMessage(raw) {
		t.Fatal("custom defaults must distinguish otherwise identical libraries")
	}
}
