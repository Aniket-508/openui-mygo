// Command chat replays one local OpenUI response at a time, without a model.
package main

import (
	"flag"
	"log"
	"strings"
	"time"

	"github.com/Aniket-508/openui-mygo"
	"github.com/Aniket-508/openui-mygo/examples"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	width     = 1220
	height    = 840
	lineDelay = 150 * time.Millisecond
)

type sample struct {
	name, prompt, source string
	keywords             []string
}

var samples = []sample{
	{"Orders", "Show me this week's orders by region.", examples.Insights, []string{"order", "sales", "region"}},
	{"Sign up", "Make a sign-up form for the waitlist.", examples.Signup, []string{"sign", "form", "waitlist"}},
	{"Tickets", "Help me price tickets for demo night.", examples.Tickets, []string{"ticket", "pass", "guest"}},
	{"Showcase", "Put together the launch brief.", examples.Showcase, []string{"launch", "brief", "showcase"}},
}

type chat struct {
	session         *openui.Session
	selected        *sample
	question, draft string
	hint            bool
	lastEvent       *openui.Event

	id                       uint64
	next                     time.Time
	rest                     string
	code                     [][]ui.Span
	scroll, transcriptScroll ui.ScrollState
}

func newChat() *chat {
	a := &chat{session: openui.NewSession()}
	a.open(&samples[0], samples[0].prompt)
	return a
}

func (a *chat) open(s *sample, question string) {
	a.selected, a.question = s, question
	a.draft, a.hint, a.lastEvent = "", false, nil
	a.id = a.session.Begin()
	a.next, a.rest = time.Time{}, s.source
	a.code = a.code[:0]
	a.scroll, a.transcriptScroll = ui.ScrollState{}, ui.ScrollState{}
}

func (a *chat) send() {
	question := strings.TrimSpace(a.draft)
	if question == "" {
		return
	}
	lower := strings.ToLower(question)
	for i := range samples {
		for _, word := range samples[i].keywords {
			if strings.Contains(lower, word) {
				a.open(&samples[i], question)
				return
			}
		}
	}
	a.hint = true
}

// The view clock is also the tester's clock. Old wakeups can only advance the
// current response, and never earlier than its own next deadline.
func (a *chat) stream(c *ui.Context) {
	if a.rest == "" {
		return
	}
	now := c.Now()
	if now.Before(a.next) {
		c.After(a.next.Sub(now))
		return
	}
	n := len(a.rest)
	if i := strings.IndexByte(a.rest, '\n'); i >= 0 {
		n = i + 1
	}
	line := a.rest[:n]
	if !a.session.Push(a.id, line) {
		a.rest = ""
		return
	}
	a.code = append(a.code, highlight(strings.TrimSuffix(line, "\n")))
	a.rest = a.rest[n:]
	if a.rest == "" {
		a.session.Finish(a.id)
		return
	}
	a.next = now.Add(lineDelay)
	c.After(lineDelay)
}

func (a *chat) stop() {
	if a.session.Cancel(a.id) {
		a.rest = ""
	}
}

func main() {
	snap := flag.String("snap", "", "write a PNG of the completed Orders response instead of opening a window")
	demo := flag.String("demo", "", "record the walkthrough, preview and screenshots in this directory (requires FFmpeg)")
	flag.Parse()
	a := newChat()
	if *demo != "" {
		if err := a.record(*demo); err != nil {
			log.Fatal(err)
		}
		return
	}
	if *snap != "" {
		tt := ui.NewTester(a.view, width, height)
		tt.Advance(time.Duration(strings.Count(a.selected.source, "\n")+1) * lineDelay)
		tt.SetScale(1.5)
		if err := writePNG(*snap, tt.Image()); err != nil {
			log.Fatal(err)
		}
		return
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "OpenUI / MyGo", Content: ui.View(a.view),
			Width: width, Height: height, MinWidth: 960, MinHeight: 540,
			UseContentSize: true,
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
