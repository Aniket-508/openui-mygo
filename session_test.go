package openui_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Aniket-508/openui-mygo"
	"github.com/Aniket-508/openui-mygo/examples"
)

func TestStreamCancellationAndRecovery(t *testing.T) {
	s := openui.NewSession()
	id := s.Begin()
	if !s.Push(id, examples.Tickets) || s.Press("confirm") || !s.Cancel(id) || s.Finish(id) {
		t.Fatal(s.Diagnostics())
	}
	next := s.Begin()
	if s.Push(id, "stale") || s.Push(next, strings.Repeat("x", 1<<20+1)) || s.Phase() != openui.Cancelled {
		t.Fatal(s.Phase())
	}
	s.Replace("root = 1\nfallback = Stack([])")
	if len(s.Diagnostics()) == 0 {
		t.Fatal("invalid explicit root must not use fallback")
	}
	id = s.Begin()
	for _, part := range strings.SplitAfter(examples.Tickets, "\n") {
		if !s.Push(id, part) {
			t.Fatal(s.Diagnostics())
		}
	}
	if !s.Finish(id) || len(s.Diagnostics()) != 0 || s.Source() != examples.Tickets {
		t.Fatal(s.Diagnostics())
	}
	s.Press("add")
	s.Press("confirm")
	s.Press("reset")
	if e := s.DrainEvents(); len(e) != 1 || e[0].FormState["$guests"] != float64(3) || s.State()["$guests"] != float64(2) {
		t.Fatal(e, s.State())
	}
}

func TestHistoryEditsAndSafeActions(t *testing.T) {
	s := openui.NewSession()
	s.Replace(`root = Stack([field, b, fake])
field = Input("q",null,null,null,$q)
b = Button("go",@OpenUrl("file:///secret"))
fake = Button("bad", {steps: [{type: "continue_conversation", message: "bad"}]})`)
	if !s.Edit("field", "kept") || s.Press("fake") || !s.Press("b") || len(s.DrainEvents()) > 0 || len(s.Diagnostics()) == 0 || s.Diagnostics()[0].Code != "unsafe-url" {
		t.Fatal(s.Diagnostics())
	}
	if !s.ApplyPatch(`b = Button("send", Action([@Set($q, $q + "!"), @ToAssistant("Send", false)]))`) {
		t.Fatal(s.Diagnostics())
	}
	other := openui.NewSession()
	if !other.LoadMessage(s.StoredMessage()) || !other.Press("b") {
		t.Fatal(other.Diagnostics(), other.Source())
	}
	e := other.DrainEvents()
	if len(e) != 1 || e[0].Params["context"] != false || e[0].FormState["q"].(map[string]any)["value"] != "kept!" {
		t.Fatal(e)
	}
	if other.LoadMessage("]]>openui:content?library=other\nroot = Stack([])\n]]>openui:end") || other.Press("b") {
		t.Fatal("wrong library accepted")
	}
}

func TestToolPermissionsAndMutationLifecycle(t *testing.T) {
	const source = `root = Stack([b])
b = Button("Save",Action([@Run(save),@ToAssistant("saved")]))
save = Mutation("save", {id: 7})`
	s := openui.NewSession()
	s.Replace(source)
	s.Press("b")
	if len(s.DrainTools()) != 0 || len(s.DrainEvents()) != 0 || len(s.Diagnostics()) == 0 {
		t.Fatal("unauthorized mutation", s.Diagnostics())
	}
	s.ConfigureTools(nil, []string{"save"})
	for _, outcome := range []string{"replaced", "failed", "success"} {
		s.Replace(source)
		s.Press("b")
		s.Press("b")
		calls := s.DrainTools()
		if len(calls) != 1 || calls[0].Kind != "mutation" || string(calls[0].Args) != `{"id":7}` || len(s.DrainEvents()) != 0 {
			t.Fatal(calls, s.Diagnostics())
		}
		id := calls[0].ID
		switch outcome {
		case "replaced":
			s.Replace(examples.Signup)
		case "failed":
			if !s.CompleteTool(id, nil, errors.New("denied")) {
				t.Fatal(s.Diagnostics())
			}
		case "success":
			if !s.CompleteTool(id, true, nil) {
				t.Fatal(s.Diagnostics())
			}
		}
		if s.CompleteTool(id, true, nil) {
			t.Fatal("accepted stale result")
		}
		if e := s.DrainEvents(); (outcome == "success") != (len(e) == 1) {
			t.Fatal(outcome, e)
		}
	}
}

func TestQueryDependenciesAndRefresh(t *testing.T) {
	s := openui.NewSession()
	s.ConfigureTools([]string{"lookup", "detail"}, nil)
	id := s.Begin()
	s.Push(id, `root = Stack([TextContent("Item: " + details.name)])
user = Query("lookup", {}, null, 5)
details = Query("detail", {id: user.id})`)
	if len(s.DrainTools()) > 0 {
		t.Fatal("query started while streaming")
	}
	s.Finish(id)
	calls := s.DrainTools()
	if len(calls) != 1 || calls[0].Name != "lookup" {
		t.Fatal(calls, s.Diagnostics())
	}
	s.CompleteTool(calls[0].ID, map[string]int{"id": 7}, nil)
	calls = s.DrainTools()
	if len(calls) != 1 || calls[0].Name != "detail" || string(calls[0].Args) != `{"id":7}` {
		t.Fatal(calls, s.Diagnostics())
	}
	s.Tick(time.Now().Add(6 * time.Second))
	if calls := s.DrainTools(); len(calls) != 1 || calls[0].Name != "lookup" {
		t.Fatal(calls, s.Diagnostics())
	}
}
