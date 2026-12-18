package openui_test

import (
	"testing"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

func TestTagsInBlocksAndTableCells(t *testing.T) {
	_, tt := render(t, `root = Stack([tags, table])
tags = TagBlock(["urgent", "billing"], "sm")
table = Table([Col("Invoice", ["#1", "#2"]), Col("Status", [Tag("Paid", null, "sm", "success"), Tag("Overdue", null, "md", "danger")])])`)
	for _, label := range []string{"urgent", "billing", "#2", "Paid", "Overdue"} {
		if !tt.HasText(label) {
			t.Fatalf("missing %q: %q", label, tt.Texts())
		}
	}
}

func TestListItemActions(t *testing.T) {
	const program = `root = ListBlock([ada, bob])
ada = ListItem("Ada", "Engineer", null, "Open", @ToAssistant("Open Ada"))
bob = ListItem("Bob")`
	s := openui.NewSession()
	id := s.Begin()
	s.Push(id, program)
	tt := ui.NewTester(s.Render, 460, 400)
	if b, ok := tt.AccessByRole(ui.RoleButton, "Ada"); !ok || !b.Disabled {
		t.Fatalf("an item must not act while streaming: %+v", tt.AccessAll())
	}
	s.Finish(id)
	tt.Frame()
	for _, label := range []string{"1", "2", "Engineer", "Open"} {
		if !tt.HasText(label) {
			t.Fatalf("missing %q: %q", label, tt.Texts())
		}
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Bob"); ok {
		t.Fatal("an item without an action is not a button")
	}
	if err := tt.Click("Ada"); err != nil {
		t.Fatal(err)
	}
	if e := s.DrainEvents(); len(e) != 1 || e[0].Type != "continue_conversation" || e[0].HumanFriendlyMessage != "Open Ada" {
		t.Fatalf("click: %+v", e)
	}
	if !s.Press("ada") || len(s.DrainEvents()) != 1 {
		t.Fatal("Press should act as a click")
	}
}

func TestListItemImages(t *testing.T) {
	_, tt := render(t, `root = ListBlock([item], "image", "small")
item = ListItem("Report", null, {src: "file:///etc/passwd", alt: "Cover of the report"})`)
	if img, ok := tt.AccessByRole(ui.RoleImage, "Cover of the report"); !ok || img.Bounds.W == 0 {
		t.Fatalf("image placeholder: %+v", tt.AccessAll())
	}
	if tt.HasText("1") {
		t.Fatal("an image list shows no numbers")
	}
}

func TestFollowUpSendsItsText(t *testing.T) {
	const program = `root = FollowUpBlock([FollowUpItem("Compare with last year"), FollowUpItem("Break down by region")])`
	s := openui.NewSession()
	id := s.Begin()
	s.Push(id, program)
	tt := ui.NewTester(s.Render, 460, 300)
	if err := tt.Click("Break down by region"); err == nil && len(s.DrainEvents()) != 0 {
		t.Fatal("a follow-up acted while streaming")
	}
	s.Finish(id)
	tt.Frame()
	if err := tt.Click("Break down by region"); err != nil {
		t.Fatal(err)
	}
	e := s.DrainEvents()
	if len(e) != 1 || e[0].Type != "continue_conversation" || e[0].HumanFriendlyMessage != "Break down by region" {
		t.Fatalf("follow-up: %+v", e)
	}
}

func TestLineChartLeavesGaps(t *testing.T) {
	s, tt := render(t, `root = LineChart(["Mon", "Tue", "Wed"], [Series("Visits", [4, null, 9]), Series("Signups", [1, 2, 3])], "step", "Day", "Count", 180)`)
	for _, label := range []string{"Visits, Mon: 4", "Visits, Wed: 9", "Signups, Tue: 2"} {
		if _, ok := tt.Access(label); !ok {
			t.Fatalf("missing point %q: %+v", label, tt.AccessAll())
		}
	}
	if _, ok := tt.Access("Visits, Tue: NaN"); ok {
		t.Fatal("a missing value drew a point")
	}
	if !tt.HasText("Day") || !tt.HasText("Count") || len(s.Diagnostics()) != 0 {
		t.Fatal(tt.Texts(), s.Diagnostics())
	}
	plot, ok := tt.Access("Line chart")
	if !ok {
		t.Fatal(tt.AccessAll())
	}
	// The pointer over the last label shows its values.
	tt.Move(plot.Bounds.X+plot.Bounds.W*.9, plot.Bounds.Y+plot.Bounds.H/2)
	tt.Frame()
	if !tt.HasText("Visits 9") || !tt.HasText("Signups 3") {
		t.Fatal(tt.Texts())
	}
}

func TestPieChart(t *testing.T) {
	_, tt := render(t, `root = PieChart(["Chrome", "Safari", "Edge"], [50, 30, 20], "donut", "semiCircular")`)
	if _, ok := tt.AccessByRole(ui.RoleImage, "Chrome: 50, Safari: 30, Edge: 20"); !ok {
		t.Fatal(tt.AccessAll())
	}
	for _, label := range []string{"Chrome", "50", "50%", "Edge", "20%"} {
		if !tt.HasText(label) {
			t.Fatalf("legend misses %q: %q", label, tt.Texts())
		}
	}
	for _, program := range []string{
		`root = PieChart(["A", "B"], [1, -2])`,
		`root = PieChart(["A", "B"], [1])`,
		`root = PieChart(["A"], [null])`,
	} {
		s := openui.NewSession()
		s.Replace(program)
		tt := ui.NewTester(s.Render, 300, 300)
		if d := s.Diagnostics(); len(d) == 0 || d[0].Code != "invalid-data" || len(tt.Texts()) != 0 {
			t.Fatalf("%s: %+v, %q", program, d, tt.Texts())
		}
	}
}
