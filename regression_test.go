package openui_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

func requireCode(t *testing.T, s *openui.Session, code string) {
	t.Helper()
	var err *openui.OperationError
	if !errors.As(s.Err(), &err) || err.Code != code {
		t.Fatalf("want %s, got %v", code, s.Err())
	}
}

func TestInteractionRemovesControls(t *testing.T) {
	s, tt := render(t, `root = Stack([hide, $open ? Input("later") : TextContent("Gone")])
$open = true
hide = Button("Hide", @Set($open, false))`)
	if err := tt.Click("Hide"); err != nil || !tt.HasText("Gone") || s.State()["$open"] != false {
		t.Fatal(err, tt.Texts(), s.State())
	}
	s.Replace(`root = Stack([$q == "" ? FormControl("Search", Input("q", null, null, null, $q)) : TextContent("Found " + $q)])
$q = ""`)
	tt.Frame()
	if err := tt.Click("Search"); err != nil {
		t.Fatal(err, s.Diagnostics(), tt.Texts())
	}
	tt.Type("x")
	if !tt.HasText("Found x") {
		t.Fatal(tt.Texts(), s.State())
	}
}

func TestRejectedUpdateKeepsResponse(t *testing.T) {
	s := openui.NewSession()
	const source = `root = Stack([field, go])
field = Input("note", null, null, null, $note)
go = Button("Save", Action([@Run(save), @ToAssistant("saved")]))
save = Mutation("save", {note: $note})`
	s.ConfigureTools(nil, []string{"save"})
	s.Replace(source)
	s.Edit("field", "kept")
	s.Press("go")
	calls := s.DrainTools()
	if len(calls) != 1 || s.Update("\xff") {
		t.Fatal(calls, s.Diagnostics())
	}
	requireCode(t, s, "invalid-utf8")
	if s.Update(strings.Repeat("x", 1<<20+1)) || s.Phase() != openui.Ready || s.Source() != source || s.State()["$note"] != "kept" {
		t.Fatal("rejected update changed response")
	}
	requireCode(t, s, "source-limit")
	if !s.CompleteTool(calls[0].ID, true, nil) || len(s.DrainEvents()) != 1 || s.Err() != nil {
		t.Fatalf("lost pending action: %v", s.Err())
	}
}

func TestInvalidToolResultSettlesMutation(t *testing.T) {
	s := openui.NewSession()
	s.ConfigureTools(nil, []string{"save"})
	s.Replace(`root = Stack([go])
go = Button("Save", Action([@Run(save), @ToAssistant("saved")]))
save = Mutation("save", {})`)
	for i, v := range []any{strings.Repeat("x", 1<<20), make(chan int), true} {
		s.Press("go")
		calls := s.DrainTools()
		if len(calls) != 1 || !s.CompleteTool(calls[0].ID, v, nil) {
			t.Fatal(i, calls, s.Diagnostics())
		}
		if i < 2 {
			if len(s.DrainEvents()) != 0 || len(s.Diagnostics()) == 0 || s.Diagnostics()[0].Code != "tool-error" {
				t.Fatal("invalid result resumed the action or lacked an error", s.Diagnostics())
			}
			if s.CompleteTool(calls[0].ID, true, nil) {
				t.Fatal("duplicate accepted")
			}
			requireCode(t, s, "stale-tool")
		} else if len(s.DrainEvents()) != 1 {
			t.Fatal("valid retry did not finish")
		}
	}
}

func TestStoredMessageAggregateLimit(t *testing.T) {
	s := openui.NewSession()
	s.Replace("root = Stack([a,b,c,d])\na = Input(\"a\")\nb = Input(\"b\")\nc = Input(\"c\")\nd = Input(\"d\")")
	for _, field := range []string{"a", "b", "c", "d"} {
		if !s.Edit(field, strings.Repeat(field, 1<<20)) {
			t.Fatal(s.Err())
		}
	}
	if s.StoredMessage() != "" {
		t.Fatal("returned an unloadable stored message")
	}
	requireCode(t, s, "message-limit")
	s.Edit("d", "short")
	other := openui.NewSession()
	if !other.LoadMessage(s.StoredMessage()) || other.State()["d"].(map[string]any)["value"] != "short" {
		t.Fatal("could not save after reducing message size", s.Err(), other.Err())
	}
}

func TestBatchAndRemovedChoices(t *testing.T) {
	s := openui.NewSession()
	id := s.Begin()
	const start = `root = Stack([pick, radio, send])
$region = "east"
pick = Select("area", [east, west], "Region", null, $region)
radio = RadioGroup("speed", [RadioItem("Daily", "", "daily"), RadioItem("Weekly", "", "weekly")])
send = Button("Send", @ToAssistant("Sent"))
west = SelectItem("west", "West")
`
	if !s.PushBatch(id, start[:25], "", start[25:]) || s.State()["$region"] != "east" {
		t.Fatal("stream discarded a choice before its option arrived", s.State())
	}
	const end = `east = SelectItem("east", "East")`
	if !s.PushBatch(id, end[:8], end[8:]) || !s.Finish(id) || s.Source() != start+end || !s.Edit("radio", "weekly") {
		t.Fatal(s.Err(), s.Diagnostics())
	}
	s.Update(strings.ReplaceAll(strings.ReplaceAll(start+end, "east, west", "west"), `, RadioItem("Weekly", "", "weekly")`, ""))
	s.Press("send")
	e := s.DrainEvents()
	if len(e) != 1 || e[0].FormState["$region"] != "" || e[0].FormState["speed"].(map[string]any)["value"] != "" {
		t.Fatal(e, s.State(), s.Diagnostics())
	}
	next := s.Begin()
	if s.PushBatch(id, "stale") || s.Source() != "" {
		t.Fatal("stale batch accepted")
	}
	requireCode(t, s, "stale-stream")
	if s.PushBatch(next, "valid", "\xff") || s.Source() != "" {
		t.Fatal("part of invalid batch applied")
	}
	requireCode(t, s, "invalid-utf8")
}

func TestImagePolicyAndCancelledLoads(t *testing.T) {
	s := openui.NewSession()
	seen := map[string]bool{}
	s.SetImagePolicy(func(src string) bool { seen[src] = true; return false })
	const program = `root = Stack([Image("Photo", "https://example.com/photo"), ListBlock([ListItem("Item", null, {src: "https://example.com/thumb", alt: "thumbnail"})], "image")])`
	id := s.Begin()
	s.Push(id, program)
	tt := ui.NewTester(s.Render, 400, 500)
	s.Cancel(id)
	tt.Frame()
	if len(seen) != 0 {
		t.Fatal("attempted a load before Ready", seen)
	}
	s.Replace(program)
	tt.Frame()
	if !seen["https://example.com/photo"] || !seen["https://example.com/thumb"] || !tt.HasText("Photo") {
		t.Fatal(seen, tt.Texts(), s.Diagnostics())
	}
}

func TestExpandedBudgetAndEmptyBounds(t *testing.T) {
	s, tt := render(t, `root = TextContent("Visible")`)
	tt.Frame()
	const key = "/TextContent:root:0"
	if _, ok := s.Bounds(key); !ok {
		t.Fatal("expected visible text")
	}
	s.Update(`root = 1`)
	tt.Frame()
	if _, ok := s.Bounds(key); ok {
		t.Fatal("empty render kept a stale box")
	}
	tags := strings.Repeat(`"x",`, 2048) + `"last"`
	s.Replace(fmt.Sprintf("root = Stack([TagBlock([%s]), TagBlock([%s])])", tags, tags))
	for _, d := range s.Diagnostics() {
		if d.Code == "component-limit" {
			return
		}
	}
	t.Fatal("tag blocks escaped their shared budget", s.Diagnostics())
}

func TestChartUpdatesAndResizes(t *testing.T) {
	s := openui.NewSession()
	theme := openui.Theme(false)
	s.Replace(`root = LineChart(["A", "B"], [Series("Count", [1, 2])])`)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(theme); s.Render(c) }, 400, 360)
	plot, ok := tt.Access("Line chart")
	if !ok {
		t.Fatal(tt.Texts())
	}
	tt.Move(plot.Bounds.X+plot.Bounds.W*.9, plot.Bounds.Y+plot.Bounds.H/2)
	theme = openui.Theme(true)
	theme.FontSize = 18
	tt.SetSize(600, 360)
	tt.Frame()
	if wider, ok := tt.Access("Line chart"); !ok || wider.Bounds.W <= plot.Bounds.W {
		t.Fatal(wider)
	}
	s.Update(`root = LineChart(["C"], [Series("Count", [3])])`)
	tt.Frame()
	if _, ok := tt.Access("Count, C: 3"); !ok || tt.HasText("B") {
		t.Fatal(tt.Texts())
	}
}
