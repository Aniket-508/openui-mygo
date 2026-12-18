package openui_test

import (
	"testing"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

// fieldValue reads a form field's value from an event's form state.
func fieldValue(e openui.Event, form, name string) any {
	fields, _ := e.FormState[form].(map[string]any)
	field, _ := fields[name].(map[string]any)
	return field["value"]
}

func TestTextAreaValidatesAndSubmits(t *testing.T) {
	s, tt := render(t, `root = Form("feedback", btns, [ctl])
ctl = FormControl("Message", area)
area = TextArea("message", "Tell us more", 4, {required: true, minLength: 5})
btns = Buttons([Button("Send", @ToAssistant("Sent"), "primary")])`)
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	if len(s.DrainEvents()) != 0 || !tt.HasText("This field is required.") || !tt.Focused("Message") {
		t.Fatalf("blocked submit: %q", tt.Texts())
	}
	tt.Type("Hi")
	tt.Key(0, ui.KeyEnter) // a newline in a text area, never a submit
	tt.Type("there")
	if len(s.DrainEvents()) != 0 {
		t.Fatal("Enter in a text area submitted the form")
	}
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	e := s.DrainEvents()
	if len(e) != 1 || fieldValue(e[0], "feedback", "message") != "Hi\nthere" {
		t.Fatalf("submit: %+v; UI %q", e, tt.Texts())
	}
	if info, ok := tt.AccessByRole(ui.RoleTextField, "Message"); !ok || !info.Multiline || info.Invalid {
		t.Fatalf("text area: %+v", info)
	}
}

func TestRadioGroupDefaultAndChoices(t *testing.T) {
	s, tt := render(t, `root = Form("ship", btns, [ctl])
ctl = FormControl("Speed", speed)
speed = RadioGroup("speed", [RadioItem("Standard", "3-5 days", "std"), RadioItem("Express", "Next day", "fast")], "std", {required: true})
btns = Buttons([Button("Order", @ToAssistant("Order"), "primary")])`)
	if std, ok := tt.Access("Standard"); !ok || !std.Checked || std.Description != "3-5 days" {
		t.Fatalf("default choice: %+v", std)
	}
	if s.Edit("speed", "overnight") {
		t.Fatal("a radio group took a value it does not list")
	}
	// The default shown counts: a required group with a default submits.
	if err := tt.Click("Order"); err != nil {
		t.Fatal(err)
	}
	e := s.DrainEvents()
	if len(e) != 1 || fieldValue(e[0], "ship", "speed") != "std" {
		t.Fatalf("default submit: %+v; UI %q", e, tt.Texts())
	}
	if err := tt.Click("Express"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Order"); err != nil {
		t.Fatal(err)
	}
	e = s.DrainEvents()
	if len(e) != 1 || fieldValue(e[0], "ship", "speed") != "fast" {
		t.Fatalf("chosen submit: %+v", e)
	}
	if std, _ := tt.Access("Standard"); std.Checked {
		t.Fatal("two radios on")
	}
}

func TestCheckBoxGroupRequiresOne(t *testing.T) {
	s, tt := render(t, `root = Form("prefs", btns, [ctl])
ctl = FormControl("Topics", topics)
topics = CheckBoxGroup("topics", [CheckBoxItem("News", "Weekly digest", "news"), CheckBoxItem("Offers", "", "offers", true)], {required: true})
btns = Buttons([Button("Save", @ToAssistant("Save"), "primary")])`)
	if offers, ok := tt.Access("Offers"); !ok || !offers.Checked {
		t.Fatalf("defaultChecked: %+v", offers)
	}
	if err := tt.Click("Offers"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	if len(s.DrainEvents()) != 0 || !tt.HasText("At least one option is required.") || !tt.Focused("News") {
		t.Fatalf("none checked: %q", tt.Texts())
	}
	if s.SetChecked("topics", "unlisted", true) || !s.SetChecked("topics", "news", true) {
		t.Fatal("SetChecked must take listed items only")
	}
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	e := s.DrainEvents()
	if len(e) != 1 {
		t.Fatalf("submit: %+v; UI %q", e, tt.Texts())
	}
	if got := fieldValue(e[0], "prefs", "topics").(map[string]any); got["news"] != true || got["offers"] != false {
		t.Fatal(got)
	}
}

func TestSwitchGroupBindsRecord(t *testing.T) {
	s, tt := render(t, `root = Stack([alerts])
alerts = SwitchGroup("alerts", [SwitchItem("Email", "Daily summary", "email", true), SwitchItem(null, null, "sms")], "card", $alerts)`)
	if email, ok := tt.Access("Email"); !ok || email.Role != ui.RoleSwitch || !email.Checked || email.Description != "Daily summary" {
		t.Fatalf("switch: %+v", email)
	}
	// A switch without a label is named by its item name; its label flips it.
	if err := tt.Click("sms"); err != nil {
		t.Fatal(err)
	}
	got, _ := s.State()["$alerts"].(map[string]any)
	if got["email"] != true || got["sms"] != true {
		t.Fatalf("record: %+v", s.State())
	}
	if s.Edit("alerts", "on") {
		t.Fatal("a toggle group took a string")
	}
}

func TestRunValidatesOnlyMutations(t *testing.T) {
	const program = `root = Form("f", btns, [ctl])
ctl = FormControl("Name", Input("name", null, "text", {required: true}))
btns = Buttons([go])
go = Button("Go", @Run(target), "primary")
`
	for _, tc := range []struct {
		statement string
		validates bool
	}{
		{`target = Query("lookup", {}, [])`, false},
		{`target = Mutation("save", {})`, true},
	} {
		s := openui.NewSession()
		s.ConfigureTools([]string{"lookup"}, []string{"save"})
		s.Replace(program + tc.statement)
		// The query has loaded, so a run fetches it again.
		for _, call := range s.DrainTools() {
			s.CompleteTool(call.ID, []any{}, nil)
		}
		if !s.Press("go") {
			t.Fatal("no button")
		}
		blocked := ui.NewTester(s.Render, 400, 300).HasText("This field is required.")
		ran := len(s.DrainTools()) == 1
		if blocked != tc.validates || ran == blocked {
			t.Fatalf("%s: validated %v, ran %v", tc.statement, blocked, ran)
		}
	}
}
