package main

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Aniket-508/openui-mygo"
	"github.com/Aniket-508/openui-mygo/examples"
	"github.com/egoist/mygo/ui"
)

func TestStopAndReplay(t *testing.T) {
	tt := ui.NewTester(newChat().view, width, height)
	tt.Advance(2 * lineDelay)
	if err := tt.Click("Stop"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(3 * time.Second)
	if !tt.HasText("Stopped") || !tt.HasText("Weekly orders") || tt.HasText("Orders: 421") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("Replay response"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(3 * time.Second)
	if !tt.HasText("Orders: 421") || !tt.HasText("Complete") {
		t.Fatal(tt.Texts())
	}
}

func TestSwitchDuringStream(t *testing.T) {
	tt := ui.NewTester(newChat().view, width, height)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}

	// The previous response's timer fires halfway through the first new line.
	tt.Advance(lineDelay / 2)
	click("Sign up")
	tt.Advance(lineDelay / 2)
	click("Copy source")
	first, _, _ := strings.Cut(examples.Signup, "\n")
	if got := tt.Clipboard(); got != first+"\n" {
		t.Fatalf("expected only the first sign-up line, copied %q", got)
	}

	click("Message")
	tt.Type("How much per guest?")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(3 * time.Second)
	click("Copy source")
	if got := tt.Clipboard(); got != examples.Tickets {
		t.Fatalf("interrupted responses leaked into tickets: %q", got)
	}
	click("Add guest")
	click("Confirm selection")
	if !tt.HasText("Total: $72") || !tt.HasText("Passes selected: 3") {
		t.Fatalf("expected recalculated price and host event: %q", tt.Texts())
	}

	click("Message")
	tt.Type("Weather tomorrow?")
	tt.Key(0, ui.KeyEnter)
	if !tt.HasText("Try one of") || !tt.HasText("Total: $72") {
		t.Fatal("unknown topic should give a hint without dropping the current response")
	}
	click("Tickets")
	tt.Advance(3 * time.Second)
	if !tt.HasText("Total: $48") || tt.HasText("Passes selected: 3") {
		t.Fatalf("replaying the same response retained state or events: %q", tt.Texts())
	}
}

// TestDemoScript plays the recorded demo's input script without encoding
// it: every key a step taps must show at that moment, so a change to the
// chrome or to the session's widget keys that would break the recording
// fails here.
func TestDemoScript(t *testing.T) {
	steps, err := readScript("../chat-demo.json")
	if err != nil {
		t.Fatal(err)
	}
	a := newChat()
	o := options{size: size{width, height}, scale: 1, fps: 12, from: 34.5}
	if err := o.prepare(steps); err != nil {
		t.Fatal(err)
	}
	count := 0
	if err := a.play(steps, o, func(*image.RGBA) error { count++; return nil }); err != nil {
		t.Fatal(err)
	}
	if count != 12 {
		t.Fatalf("expected one second after the final wait; got %d frames", count)
	}
	for _, bad := range []options{
		{fps: 24, from: 36},
		{fps: 24, from: 35.499},
		{fps: 24, duration: 1, from: .999},
		{fps: 24, from: -1},
		{fps: 24, from: math.NaN()},
		{fps: 24, duration: math.Inf(1)},
		{fps: 0},
	} {
		if bad.prepare(steps) == nil {
			t.Fatalf("accepted invalid recording range: %+v", bad)
		}
	}
	o.from, o.duration = .5, 1
	if err := o.prepare(steps); err != nil {
		t.Fatal(err)
	}
	count = 0
	if err := newChat().play(steps, o, func(*image.RGBA) error { count++; return nil }); err != nil || count != 6 {
		t.Fatalf("explicit clip: %d frames, %v", count, err)
	}
	if a.selected != &samples[3] || len(a.session.Diagnostics()) != 0 {
		t.Fatalf("the script should end on a clean showcase, got %s and %+v", a.selected.name, a.session.Diagnostics())
	}
	feedback, _ := a.session.State()["feedback"].(map[string]any)
	topics, _ := feedback["topics"].(map[string]any)
	if picked, _ := topics["value"].(map[string]any); picked["forms"] != true {
		t.Fatalf("the script's last tap should tick Forms, state %v", a.session.State())
	}
}

func TestShowcase(t *testing.T) {
	a := newChat()
	tt := ui.NewTester(a.view, width, height)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}

	click("Message")
	tt.Type("Put together the launch brief")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(time.Duration(strings.Count(examples.Showcase, "\n")+1) * lineDelay)
	if a.session.Phase() != openui.Ready {
		t.Fatalf("showcase still streaming after every line arrived: phase %v", a.session.Phase())
	}
	if issues := a.session.Diagnostics(); len(issues) != 0 {
		t.Fatalf("showcase should render cleanly, got %+v", issues)
	}
	click("Draft the announcement")
	if !tt.HasText("Received locally: Draft the announcement") {
		t.Fatalf("follow-up did not reach the host: %q", tt.Texts())
	}
}
