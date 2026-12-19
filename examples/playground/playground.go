package main

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/Aniket-508/openui-mygo"
	"github.com/Aniket-508/openui-mygo/examples"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// An example is one bundled program, by the slug of its page: the router
// shows /insights, /signup, /tickets and /showcase.
type example struct {
	slug, name, source string
}

var samples = []example{
	{"insights", "Orders", trim(examples.Insights)},
	{"signup", "Sign up", trim(examples.Signup)},
	{"tickets", "Tickets", trim(examples.Tickets)},
	{"showcase", "Showcase", trim(examples.Showcase)},
}

// trim drops a program's final newline, which the editor would show as an
// empty last line.
func trim(source string) string { return strings.TrimRight(source, "\n") }

const (
	// settle is how long typing pauses before the preview renders the edit.
	settle = 200 * time.Millisecond
	// idleEvents shows in the host events panel until an action sends one.
	idleEvents = "Submit a form or confirm tickets to see the payload."
)

// lineDelay paces a stream of n lines as the web playground of Rune does:
// about 3.5 seconds a program, 35 to 350 ms a line.
func lineDelay(n int) time.Duration {
	return min(max(3500*time.Millisecond/time.Duration(max(n, 1)), 35*time.Millisecond), 350*time.Millisecond)
}

type playground struct {
	router  *ui.Router
	session *openui.Session
	code    *editor.State
	// drafts are the edited sources of the examples, kept while another
	// example shows.
	drafts []string
	active int // the example shown, -1 before the first frame

	// The stream of the source into the session: the token of Begin, the
	// text still to push, when the next line goes, and how many lines.
	id          uint64
	rest        string
	next        time.Time
	sent, lines int

	// seen is the buffer's version the preview last took; an edit after it
	// renders at due, once typing settles.
	seen, marked uint64
	due          time.Time

	event       string // the last host event, as indented JSON
	diagnostics []openui.Diagnostic
	light, dark *ui.Theme
}

func newPlayground() *playground {
	p := &playground{
		router: ui.NewRouter("/" + samples[0].slug), session: openui.NewSession(),
		code:   &editor.State{Buffer: editor.NewBuffer(""), SoftWrap: true, Label: "OpenUI Lang source", GutterDigits: 2},
		active: -1, light: openui.Theme(false), dark: openui.Theme(true), event: idleEvents,
	}
	p.router.Transition = ui.TransitionNone
	p.code.Buffer.SetLanguage(openUILang)
	p.code.Theme = codeTheme()
	for _, s := range samples {
		p.drafts = append(p.drafts, s.source)
	}
	return p
}

// open shows example i, its draft in the editor, and streams it into the
// preview a line at a time, as a model's reply arrives.
func (p *playground) open(i int) {
	if i != p.active {
		if p.active >= 0 && (p.seen != p.code.Buffer.Version() || !p.due.IsZero()) {
			p.drafts[p.active] = p.code.Buffer.String()
		}
		p.active = i
		p.load(p.drafts[i])
	}
	p.stream()
}

// load puts source in the editor as a new document, which the preview has
// seen: the caller renders it.
func (p *playground) load(source string) {
	p.code.Buffer.Reset(source)
	p.code.SetScrollY(0)
	p.seen, p.due = p.code.Buffer.Version(), time.Time{}
}

// stream begins a response and pushes the editor's text into it from the
// next frame on.
func (p *playground) stream() {
	p.id = p.session.Begin()
	p.rest = p.code.Buffer.String()
	p.drafts[p.active] = p.rest
	p.seen, p.due = p.code.Buffer.Version(), time.Time{}
	p.next, p.sent = time.Time{}, 0
	p.lines = strings.Count(p.rest, "\n") + 1
	p.event, p.diagnostics = idleEvents, nil
	p.code.SetDiagnostics(p.seen, nil)
	if p.rest == "" {
		p.session.Finish(p.id)
	}
}

// render replaces the response with the editor's text at once, keeping what
// the user typed and chose when the program was already complete.
func (p *playground) render() {
	p.rest, p.due = "", time.Time{}
	p.seen = p.code.Buffer.Version()
	source := p.code.Buffer.String()
	p.drafts[p.active] = source
	if !p.session.Update(source) {
		p.session.Replace(source)
	}
	p.event = idleEvents
}

// reset restores the example's original source.
func (p *playground) reset() {
	p.drafts[p.active] = samples[p.active].source
	p.load(p.drafts[p.active])
	p.session.Replace(p.drafts[p.active])
	p.event, p.rest = idleEvents, ""
}

// tick advances the stream and the pending edit on the view's clock, which is
// also a tester's.
func (p *playground) tick(c *ui.Context) {
	now := c.Now()
	if v := p.code.Buffer.Version(); v != p.seen {
		// An edit stops the stream, whose source changed, and renders
		// once typing settles.
		p.seen, p.rest, p.due = v, "", now.Add(settle)
	}
	if !p.due.IsZero() {
		if now.Before(p.due) {
			c.After(p.due.Sub(now))
		} else {
			p.render()
		}
	}
	if p.rest == "" {
		return
	}
	if now.Before(p.next) {
		c.After(p.next.Sub(now))
		return
	}
	n := len(p.rest)
	if i := strings.IndexByte(p.rest, '\n'); i >= 0 {
		n = i + 1
	}
	if !p.session.Push(p.id, p.rest[:n]) {
		p.rest = ""
		return
	}
	p.rest = p.rest[n:]
	p.sent++
	if p.rest == "" {
		p.session.Finish(p.id)
		return
	}
	delay := lineDelay(p.lines)
	p.next = now.Add(delay)
	c.After(delay)
}

// collect takes the response's events and diagnostics after it rendered,
// and marks each diagnostic's statement in the editor.
func (p *playground) collect() {
	if events := p.session.DrainEvents(); len(events) != 0 {
		data, err := json.MarshalIndent(events[len(events)-1], "", "  ")
		if err != nil {
			p.event = err.Error()
		} else {
			p.event = string(data)
		}
	}
	if p.rest != "" || !p.due.IsZero() {
		// Do not attach diagnostics from an earlier program to pending edits.
		return
	}
	issues := p.session.Diagnostics()
	if p.marked == p.code.Buffer.Version() && equalDiagnostics(issues, p.diagnostics) {
		return
	}
	p.diagnostics = issues
	buf := p.code.Buffer
	var marks []editor.Diagnostic
	for i := range issues {
		line := statementLine(buf, issues[i].StatementID)
		if line < 0 {
			continue
		}
		start := buf.Offset(editor.Pos{Line: line})
		severity := editor.SeverityError
		if issues[i].Severity == "warning" {
			severity = editor.SeverityWarning
		}
		marks = append(marks, editor.Diagnostic{
			Start: start, End: start + len(buf.Line(line)), Severity: severity,
			Message: issues[i].Message, Source: issues[i].Code,
		})
	}
	p.marked = buf.Version()
	p.code.SetDiagnostics(p.marked, marks)
}

func equalDiagnostics(a, b []openui.Diagnostic) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// statementLine is the line that assigns the statement id, or -1.
func statementLine(buf *editor.Buffer, id string) int {
	if id == "" {
		return -1
	}
	for i := range buf.LineCount() {
		rest, ok := strings.CutPrefix(buf.Line(i), id)
		if ok && strings.HasPrefix(strings.TrimLeft(rest, " \t"), "=") {
			return i
		}
	}
	return -1
}
