package main

import (
	"strings"
	"testing"
	"time"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// settled plays frames until the stream and any pending edit are done.
func settled(t *testing.T, tt *ui.Tester, p *playground) {
	t.Helper()
	for range 200 {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
		if p.rest == "" && p.due.IsZero() {
			return
		}
	}
	t.Fatal("the playground never settled")
}

func TestStreamSwitchAndEdit(t *testing.T) {
	p := newPlayground()
	tt := ui.NewTester(p.view, 1280, 820)
	tt.Frame()
	if p.rest == "" {
		t.Fatal("the first example does not stream in")
	}
	settled(t, tt, p)
	if !tt.HasText("Orders: 421") {
		t.Fatalf("Orders did not render: %q", tt.Texts())
	}

	// The region Select drives the total, the chart and the table.
	if !p.session.Edit("picker", "east") {
		t.Fatal("no region Select")
	}
	tt.Frame()
	if !tt.HasText("Orders: 245") {
		t.Fatalf("the region did not apply: %q", tt.Texts())
	}

	// An edit renders once typing settles, keeping the chosen region.
	buf := p.code.Buffer
	src := buf.String()
	at := strings.Index(src, `"Orders: "`)
	buf.Edit(editor.Edit{Start: at, End: at + len(`"Orders: "`), Text: `"Total: "`})
	settled(t, tt, p)
	if !tt.HasText("Total: 245") {
		t.Fatalf("the edit did not render: %q", tt.Texts())
	}

	// Switching examples streams the other one in; its draft is its own.
	p.router.Replace("/tickets")
	tt.Frame()
	settled(t, tt, p)
	if !tt.HasText("Total: $48") || p.code.Buffer.String() != samples[2].source {
		t.Fatalf("tickets did not open: %q", tt.Texts())
	}
	if err := tt.Click("Confirm selection"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !strings.Contains(p.event, `"humanFriendlyMessage": "Passes selected: 2"`) {
		t.Fatalf("no host event: %s", p.event)
	}
	p.router.Replace("/insights")
	tt.Frame()
	if !strings.Contains(p.code.Buffer.String(), `"Total: "`) {
		t.Fatal("the edited draft of Orders was lost")
	}
}

func TestPendingDraftAndReplay(t *testing.T) {
	p := newPlayground()
	tt := ui.NewTester(p.view, 960, 700)
	const draft = "root = Stack([title])\ntitle = TextContent(\"Pending draft\")"
	p.code.Buffer.Set(draft)
	tt.Frame()
	p.router.Replace("/tickets")
	tt.Frame()
	p.router.Replace("/insights")
	tt.Frame()
	if p.code.Buffer.String() != draft {
		t.Fatal("switching before debounce lost the draft")
	}
	p.code.Buffer.Set(draft + "\n")
	tt.Frame()
	p.open(p.active)
	tt.Advance(settle + time.Millisecond)
	if p.session.Phase() != openui.Streaming || !p.due.IsZero() {
		t.Fatal("an old edit timer ended the replay")
	}
	settled(t, tt, p)
	if !tt.HasText("Pending draft") {
		t.Fatal(tt.Texts())
	}
	p.code.Buffer.Set("")
	p.stream()
	tt.Frame()
	if p.session.Phase() != openui.Ready || p.session.Source() != "" || len(p.diagnostics) == 0 {
		t.Fatal("empty replay should finish with a diagnostic", p.session.Phase(), p.diagnostics)
	}
}

func TestDiagnosticsMarkTheStatement(t *testing.T) {
	p := newPlayground()
	tt := ui.NewTester(p.view, 800, 900)
	tt.Frame()
	settled(t, tt, p)
	p.code.Buffer.Set("root = Stack([title])\ntitle = TextContent(42, \"huge\")\n")
	settled(t, tt, p)
	tt.Frame()
	if len(p.diagnostics) == 0 || len(p.code.Diagnostics()) == 0 {
		t.Fatalf("diagnostics %+v, marks %+v", p.diagnostics, p.code.Diagnostics())
	}
	if !tt.HasText("Diagnostics") {
		t.Fatalf("no diagnostics panel: %q", tt.Texts())
	}
	buf := p.code.Buffer
	buf.Set("\n" + buf.String())
	settled(t, tt, p)
	if marks := p.code.Diagnostics(); len(marks) == 0 || marks[0].Start != strings.Index(buf.String(), "title =") {
		t.Fatalf("diagnostic did not follow its statement: %+v", marks)
	}
}
