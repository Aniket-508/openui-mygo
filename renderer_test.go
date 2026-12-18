package openui_test

import (
	"testing"

	"github.com/Aniket-508/openui-mygo"
	"github.com/Aniket-508/openui-mygo/examples"
	"github.com/egoist/mygo/ui"
)

func render(t *testing.T, source string) (*openui.Session, *ui.Tester) {
	t.Helper()
	s := openui.NewSession()
	if !s.Replace(source) || len(s.Diagnostics()) != 0 {
		t.Fatalf("load: %+v", s.Diagnostics())
	}
	return s, ui.NewTester(s.Render, 460, 640)
}

func TestSignup(t *testing.T) {
	s, tt := render(t, examples.Signup)
	if err := tt.Click("Submit"); err != nil {
		t.Fatal(err)
	}
	if len(s.DrainEvents()) != 0 || !tt.HasText("This field is required") || !tt.Focused("Name") {
		t.Fatalf("invalid submit: %q, %+v", tt.Texts(), tt.AccessAll())
	}
	tt.Type("Ada")
	tt.Key(0, ui.KeyTab)
	tt.Type("ada@example.com")
	if err := tt.Click("Submit"); err != nil {
		t.Fatal(err)
	}
	events := s.DrainEvents()
	if len(events) != 1 || events[0].FormName != "signup" || events[0].HumanFriendlyMessage != "Sign me up" {
		t.Fatalf("submit: %+v; UI %q", events, tt.Texts())
	}
	form := events[0].FormState["signup"].(map[string]any)
	if form["name"].(map[string]any)["value"] != "Ada" || form["email"].(map[string]any)["value"] != "ada@example.com" {
		t.Fatal(form)
	}
	s.Replace(examples.Signup)
	tt.Frame()
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	if e := s.DrainEvents(); len(e) != 1 || e[0].HumanFriendlyMessage != "Cancel sign up" {
		t.Fatal(e)
	}
}

func TestStreamingFocus(t *testing.T) {
	s := openui.NewSession()
	id := s.Begin()
	s.Push(id, "root = Stack([intro, field])\nfield = Input(\"name\", null, null, null, $q)\n")
	tt := ui.NewTester(s.Render, 380, 300)
	if err := tt.Click("name"); err != nil {
		t.Fatal(err, s.Diagnostics())
	}
	tt.Type("Ax")
	tt.Key(0, ui.KeyLeft)
	s.Push(id, `intro = TextContent("Hé`)
	tt.Frame()
	if !tt.HasText("Hé") {
		t.Fatalf("no partial title: %q", tt.Texts())
	}
	s.Push(id, `llo")`)
	s.Finish(id)
	tt.Frame()
	tt.Type("da")
	if !tt.HasText("Héllo") || s.State()["$q"] != "Adax" {
		t.Fatal(tt.Texts(), s.State(), s.Diagnostics())
	}
}

func TestChartSelectionAndTabs(t *testing.T) {
	s, tt := render(t, examples.Insights)
	if !tt.HasText("Orders: 421") {
		t.Fatal(tt.Texts())
	}
	if plot, ok := tt.Access("Bar chart"); !ok || plot.Bounds.W < 360 {
		t.Fatalf("plot should fill the card: %+v", plot)
	}
	for _, label := range []string{"All stores", "East coast"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
	}
	if _, ok := tt.Access("Orders, Fri: 70"); !ok || !tt.HasText("Orders: 245") || s.State()["$region"] != "east" {
		t.Fatal(tt.Texts(), s.State())
	}
	if err := tt.Click("Table"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("Mon") || !tt.HasText("38") {
		t.Fatal(tt.Texts())
	}
}

func TestInstancesAndRepeatedReferences(t *testing.T) {
	const program = "root = Stack([x, x])\nx = Input(\"name\", null, null, null, $name)"
	a, b := openui.NewSession(), openui.NewSession()
	a.Replace(program)
	b.Replace(program)
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { a.Render(c); b.Render(c) }) }, 400, 400)
	if err := tt.Click("name"); err != nil {
		t.Fatal(err)
	}
	tt.Type("Ada")
	if a.State()["$name"] != "Ada" || b.State()["$name"] != nil {
		t.Fatal(a.State(), b.State())
	}
	var filled, focused int
	for _, item := range tt.AccessAll() {
		if item.Name == "name" && item.Value == "Ada" {
			filled++
			if item.Focused {
				focused++
			}
		}
	}
	if filled != 2 || focused != 1 {
		t.Fatal(tt.AccessAll())
	}
}

func TestStackedBarsSkipMissingValues(t *testing.T) {
	_, tt := render(t, `root = Stack([chart])
chart = HorizontalBarChart(["A", "B"], [Series("x", [1, null]), Series("y", [-2, 3])], "stacked")`)
	for _, label := range []string{"x, A: 1", "y, A: -2", "y, B: 3"} {
		if _, ok := tt.Access(label); !ok {
			t.Fatalf("missing bar %q: %+v", label, tt.AccessAll())
		}
	}
	if _, ok := tt.Access("x, B: NaN"); ok {
		t.Fatal("a missing value drew a bar")
	}
}

// TestBounds checks that a component's box is in the window coordinates
// input takes, so a host can point at what the response drew.
func TestBounds(t *testing.T) {
	lib := openui.NewLibrary()
	var key string
	pressed := false
	err := lib.Register(openui.ComponentDef{Name: "Probe", Description: "A button."}, func(c *ui.Context, p openui.Props) {
		key = p.Key()
		if ui.Button(c.Key(p.Key()), "Probe").Clicked() {
			pressed = true
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	s := lib.NewSession()
	if !s.Replace(`root = Stack([TextContent("Above"), Probe()])`) {
		t.Fatal(s.Diagnostics())
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(40).Children(func() { s.Render(c) })
	}, 320, 240)
	tt.Frame()
	box, ok := s.Bounds(key)
	if !ok || box.X < 40 || box.Y <= 40 {
		t.Fatalf("Probe at %+v, shown %v", box, ok)
	}
	tt.ClickAt(box.X+box.W/2, box.Y+box.H/2)
	if !pressed {
		t.Fatal("a click at the middle of the Probe's box missed it")
	}
	if _, ok := s.Bounds(key + "/missing"); ok {
		t.Fatal("a key the response does not have has a box")
	}
}
