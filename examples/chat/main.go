// Command chat replays one local OpenUI response at a time, without a model.
//
// With -script it plays an input script through MyGo's headless tester
// instead of opening a window, recording the demo's video, preview and
// screenshots; with -logo it renders the project's logos. See the README's
// "Contributing and recording the demo".
package main

import (
	"flag"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/Aniket-508/openui-mygo"
	"github.com/Aniket-508/openui-mygo/examples"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	width     = 1200
	height    = 800
	lineDelay = 150 * time.Millisecond
)

type sample struct {
	name, prompt, source string
	// key names the sample's header segment for input scripts.
	key      string
	keywords []string
	// binding is the $variable the inspector follows live, if any.
	binding string
}

var samples = []sample{
	{"Orders", "Show me this week's orders by region.", examples.Insights, "segment-orders", []string{"order", "sales", "region"}, "$region"},
	{"Sign up", "Make a sign-up form for the waitlist.", examples.Signup, "segment-signup", []string{"sign", "form", "waitlist"}, ""},
	{"Tickets", "Help me price tickets for demo night.", examples.Tickets, "segment-tickets", []string{"ticket", "pass", "guest"}, "$guests"},
	{"Showcase", "Put together the launch brief.", examples.Showcase, "segment-showcase", []string{"launch", "brief", "showcase"}, ""},
}

type chat struct {
	session         *openui.Session
	selected        *sample
	question, draft string
	hint            bool
	lastEvent       *openui.Event
	// dark forces the dark appearance on the chat panel, which otherwise
	// follows the system's.
	dark  bool
	light *ui.Theme
	night *ui.Theme

	id                       uint64
	next                     time.Time
	rest                     string
	code                     [][]ui.Span
	scroll, transcriptScroll ui.ScrollState
	// boxes are where the keyed widgets of the chrome were in the last
	// frame, which input scripts tap by key.
	boxes map[string]ui.Rect
}

func newChat() *chat {
	a := &chat{
		session: openui.NewSession(), boxes: make(map[string]ui.Rect),
		light: openui.Theme(false), night: openui.Theme(true),
	}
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

// snaps collects -snap values, which may repeat.
type snaps []snap

func (s *snaps) String() string { return fmt.Sprint(*s) }

func (s *snaps) Set(value string) error {
	shot, err := parseSnap(value)
	if err == nil {
		*s = append(*s, shot)
	}
	return err
}

func main() {
	var o options
	var shots snaps
	dark := flag.Bool("dark", false, "draw the chat panel dark, whatever the system's appearance")
	flag.StringVar(&o.script, "script", "", "play this input script headlessly instead of opening a window")
	flag.Var(&o.size, "size", "window size in DIPs, as `WxH`, for -script and -snap")
	flag.Float64Var(&o.scale, "scale", 1.5, "pixels per DIP of the recorded frames")
	flag.IntVar(&o.fps, "fps", 24, "frames per second of the recording")
	flag.Float64Var(&o.from, "from", 0, "seconds of the script to play before the video starts")
	flag.Float64Var(&o.duration, "duration", 0, "absolute script end in seconds, exclusive; 0 ends one second after the last step")
	flag.BoolVar(&o.pointer, "pointer", false, "draw the pointer in the video")
	flag.StringVar(&o.video, "video", "", "write the recording to this MP4 (requires FFmpeg with libx264)")
	flag.StringVar(&o.gif, "gif", "", "write the recording's start as a looping GIF to this path (requires FFmpeg)")
	flag.Float64Var(&o.gifSeconds, "gif-seconds", 7.6, "seconds of the recording the -gif shows")
	flag.Var(&shots, "snap", "write a PNG: path=seconds during -script, or path alone for the completed Orders response")
	logo := flag.String("logo", "", "render logo-light.png and logo-dark.png into this directory")
	flag.Parse()
	if o.size == (size{}) {
		o.size = size{width, height}
	}
	o.snaps = shots
	headless := *logo != "" || o.script != "" || len(o.snaps) > 0
	if *logo != "" {
		if err := writeLogos(*logo); err != nil {
			log.Fatal(err)
		}
	}
	a := newChat()
	a.dark = *dark
	switch {
	case o.script != "":
		if err := a.record(o); err != nil {
			log.Fatal(err)
		}
	case len(o.snaps) > 0:
		if err := a.still(o); err != nil {
			log.Fatal(err)
		}
	}
	if headless {
		return
	}
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "OpenUI for MyGo", Content: ui.View(a.view),
			Width: width, Height: height, MinWidth: 960, MinHeight: 540,
			UseContentSize: true,
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
