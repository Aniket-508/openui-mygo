// Package openui renders OpenUI Lang programs using native MyGo widgets.
//
// Keep one Session per response. Use Replace for a complete program, or
// Begin, Push and Finish for a stream. In a MyGo view, call session.Render(c)
// inside a scroll container and drain events after rendering. Only the host
// decides whether to forward form data, navigate, or execute a tool.
//
// Run the offline demo with `go run ./examples/chat`. For a standalone view,
// set OPENUI_FILE to a .oui path and run `go run ./examples/renderer`.
//
// The official lang-core runtime is bundled with the package. To regenerate
// it after changing internal/lang, run `npm --prefix internal/lang ci
// --ignore-scripts` and `go generate .`. The same catalog drives the model
// prompt printed by `npm --prefix internal/lang run --silent prompt`.
package openui

import (
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dop251/goja"
)

// Phase describes one response's lifetime. Only Ready can emit actions.
type Phase uint8

const (
	Idle Phase = iota
	Streaming
	Ready
	Cancelled
)

const maxSource = 1 << 20

// Diagnostic is a recoverable parser, evaluator, or renderer error or warning.
type Diagnostic struct {
	Source      string `json:"source"`
	Code        string `json:"code"`
	Message     string `json:"message"`
	StatementID string `json:"statementId,omitempty"`
	Component   string `json:"component,omitempty"`
	Path        string `json:"path,omitempty"`
	Hint        string `json:"hint,omitempty"`
	Severity    string `json:"severity,omitempty"`
	ToolName    string `json:"toolName,omitempty"`
}

// Event is a request for the host, not an executed side effect.
type Event struct {
	Type                 string         `json:"type"`
	HumanFriendlyMessage string         `json:"humanFriendlyMessage"`
	Params               map[string]any `json:"params"`
	FormName             string         `json:"formName,omitempty"`
	FormState            map[string]any `json:"formState"`
}

// ToolRequest is a proposed call. Recheck user permissions and arguments
// before running it. Kind is either "query" (read) or "mutation" (write).
type ToolRequest struct {
	ID   uint64          `json:"id"`
	Kind string          `json:"kind"`
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

// Session owns one mounted response. Use it on MyGo's UI thread and never
// copy it. Parsing runs only when the program or its inputs change.
type Session struct {
	engine      *engine
	phase       Phase
	generation  uint64
	source      strings.Builder
	root        *element
	focus       string
	tabs        map[string]string
	state       map[string]any
	issues      []Diagnostic
	events      []Event
	tools       []ToolRequest
	permissions string
	started     time.Time
}

func NewSession() *Session        { return &Session{} }
func (s *Session) Phase() Phase   { return s.phase }
func (s *Session) Source() string { return s.source.String() }

// State returns a read-only snapshot of bindings and edited fields.
func (s *Session) State() map[string]any { return s.state }

// Diagnostics returns the current read-only list, cleared on recovery.
func (s *Session) Diagnostics() []Diagnostic { return s.issues }
func (s *Session) DrainEvents() []Event      { out := s.events; s.events = nil; return out }
func (s *Session) DrainTools() []ToolRequest { out := s.tools; s.tools = nil; return out }

// ConfigureTools sets separate allowlists for subsequent responses. Both
// default to empty. Queries may be requested as soon as the stream finishes.
func (s *Session) ConfigureTools(queries, mutations []string) {
	data, _ := json.Marshal(map[string][]string{"query": queries, "mutation": mutations})
	s.permissions = string(data)
}

func (s *Session) fail(code, message string) bool {
	s.phase, s.root, s.tools, s.engine = Cancelled, nil, nil, nil
	s.issues = []Diagnostic{{Source: "runtime", Code: code, Message: message}}
	return false
}

func (s *Session) call(op string, args ...any) goja.Value {
	value, err := s.engine.call(op, args...)
	if err != nil {
		s.fail("runtime-error", err.Error())
		return nil
	}
	return value
}

// Begin clears prior state, events and pending tool calls and returns the
// token required for every operation on this stream.
func (s *Session) Begin() uint64 {
	if s.engine == nil {
		s.engine = newEngine()
	}
	if s.permissions == "" {
		s.permissions = "{}"
	}
	*s = Session{engine: s.engine, generation: s.generation + 1, phase: Streaming,
		permissions: s.permissions, tabs: make(map[string]string), started: time.Now()}
	s.call("reset", s.permissions)
	return s.generation
}

// Push accepts a decoded UTF-8 delta, not an accumulated snapshot.
func (s *Session) Push(id uint64, delta string) bool {
	if s.phase != Streaming || s.generation != id {
		return false
	}
	if delta == "" {
		return true
	}
	return s.parse(delta, false, true)
}
func (s *Session) Finish(id uint64) bool {
	return s.phase == Streaming && s.generation == id && s.parse("", true, true)
}
func (s *Session) Cancel(id uint64) bool {
	if s.phase != Streaming || s.generation != id {
		return false
	}
	s.phase = Cancelled
	return true
}

// Replace mounts a new response. A true return means the source was accepted;
// consult Diagnostics for recoverable problems in the program.
func (s *Session) Replace(source string) bool {
	s.Begin()
	return s.phase == Streaming && s.parse(source, true, false)
}

// Update replaces the same complete program, keeping edits and bindings.
func (s *Session) Update(source string) bool {
	return s.phase == Ready && s.parse(source, true, false)
}
func (s *Session) parse(text string, complete, appendDelta bool) bool {
	if !utf8.ValidString(text) {
		return s.fail("invalid-utf8", "Expected decoded UTF-8 text")
	}
	if len(text) > maxSource || (appendDelta && s.source.Len()+len(text) > maxSource) {
		return s.fail("source-limit", "Program exceeds 1 MiB")
	}
	if !appendDelta {
		s.source.Reset()
		s.tools = nil
	}
	s.source.WriteString(text)
	if complete {
		s.phase = Ready
		s.started = time.Now()
	}
	return s.call("parse", text, complete, appendDelta) != nil && s.refresh()
}

func (s *Session) refresh() bool {
	if s.phase == Ready && s.call("sync") == nil {
		return false
	}
	v := s.call("snapshot")
	if v == nil {
		return false
	}
	var frame struct {
		Root     *element
		State    map[string]any
		Focus    string
		Issues   []Diagnostic
		Events   []Event
		Requests []ToolRequest
	}
	if err := json.Unmarshal([]byte(v.String()), &frame); err != nil {
		return s.fail("render-error", err.Error())
	}
	if len(s.events)+len(frame.Events) > 256 {
		return s.fail("event-limit", "Drain pending events before continuing")
	}
	s.root, s.state, s.issues = frame.Root, frame.State, frame.Issues
	if frame.Focus != "" {
		s.focus = frame.Focus
	}
	s.events = append(s.events, frame.Events...)
	s.tools = append(s.tools, frame.Requests...)
	return true
}

func (e *element) statement(id string) *element {
	if e == nil || id == "" {
		return nil
	}
	if e.StatementID == id {
		return e
	}
	for _, child := range e.Children {
		if match := child.statement(id); match != nil {
			return match
		}
	}
	return nil
}

// Edit changes the first field with this OpenUI statement ID.
func (s *Session) Edit(statement, value string) bool {
	e := s.root.statement(statement)
	return e != nil && s.edit(e.Key, value)
}

// Press activates the first button with this statement ID. A handled press
// can fail validation without emitting an event.
func (s *Session) Press(statement string) bool {
	e := s.root.statement(statement)
	if e == nil || e.Kind != "Button" || !e.Action || s.phase != Ready {
		return false
	}
	s.press(e.Key)
	return s.phase == Ready
}

func (s *Session) edit(key, value string) bool {
	if (s.phase != Ready && s.phase != Streaming) || len(value) > maxSource || !utf8.ValidString(value) {
		return false
	}
	v := s.call("edit", key, value)
	return v != nil && v.ToBoolean() && s.refresh()
}
func (s *Session) press(key string) {
	if s.phase == Ready && s.call("press", key) != nil {
		s.refresh()
	}
}

// CompleteTool resumes an authorized call. Stale and duplicate replies are
// rejected. A failed mutation stops the remainder of its action plan.
func (s *Session) CompleteTool(id uint64, result any, failure error) bool {
	if s.phase != Ready {
		return false
	}
	var message string
	if failure != nil {
		message = failure.Error()
		result = nil
	}
	data, err := json.Marshal(result)
	if err != nil || len(data) > maxSource {
		return false
	}
	v := s.call("complete", id, string(data), message)
	return v != nil && v.ToBoolean() && s.refresh()
}

// Tick advances Query refresh intervals from a host-owned timer.
func (s *Session) Tick(now time.Time) {
	if s.phase != Ready {
		return
	}
	if v := s.call("tick", now.Sub(s.started).Milliseconds()); v != nil && v.ToBoolean() {
		s.refresh()
	}
}

// ApplyPatch merges a completed OpenUI edit by statement name.
func (s *Session) ApplyPatch(patch string) bool {
	if s.phase != Ready || len(patch) > maxSource || !utf8.ValidString(patch) {
		return false
	}
	v := s.call("patch", patch)
	return v != nil && s.Update(v.String())
}

// StoredMessage includes local field values. Treat the result as private.
func (s *Session) StoredMessage() string {
	if s.engine == nil || s.phase == Idle {
		return ""
	}
	if v := s.call("save"); v != nil {
		return v.String()
	}
	return ""
}

// LoadMessage restores compatible history. Interrupted messages render inertly.
func (s *Session) LoadMessage(raw string) bool {
	id := s.Begin()
	if len(raw) > 4*maxSource || !utf8.ValidString(raw) {
		return s.fail("invalid-message", "Invalid stored response")
	}
	v := s.call("load", raw)
	if v == nil {
		return false
	}
	if goja.IsNull(v) {
		return s.fail("incompatible-library", "Stored response uses a different library or version")
	}
	var message struct {
		Source   string
		Complete bool
	}
	if err := json.Unmarshal([]byte(v.String()), &message); err != nil {
		return s.fail("invalid-message", err.Error())
	}
	return s.parse(message.Source, message.Complete, false) && (message.Complete || s.Cancel(id))
}
