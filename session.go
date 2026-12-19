// Package openui renders OpenUI Lang programs using native MyGo widgets.
//
// Keep one Session per response. Use Replace for a complete program, or
// Begin, Push and Finish for a stream. In a MyGo view, call session.Render(c)
// inside a scroll container and drain events after rendering. Only the host
// decides whether to forward form data, navigate, or execute a tool.
//
// The language itself (parsing, streaming, evaluation, state, actions,
// queries and mutations) is github.com/Aniket-508/openui-go/openui-lang, in
// pure Go; this package adds the component catalog, the native widgets and
// the safety rules a desktop host needs around untrusted model output.
//
// The catalog holds the official OpenUI components by their official names
// and positional signatures, so programs written for the official prompt
// render unchanged. An app adds components of its own with a Library:
// Register a ComponentDef with the View that draws it, then start sessions
// with Library.NewSession and teach the model with Library.SystemPrompt.
//
// Run the offline demo with `go run ./examples/chat`. For a standalone view,
// set OPENUI_FILE to a .oui path and run `go run ./examples/renderer`. Print
// the catalog's LibrarySpec with `go run ./examples/spec` and its system
// prompt with `go run ./examples/prompt`.
package openui

import (
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
	"github.com/egoist/mygo/ui"
)

// Phase describes one response's lifetime. Only Ready can emit actions.
type Phase uint8

const (
	// Idle is a session that has not begun a response.
	Idle Phase = iota
	// Streaming renders the program as it arrives; fields are editable but
	// buttons are inert and no tool runs.
	Streaming
	// Ready is a finished response: buttons act and queries run.
	Ready
	// Cancelled is an interrupted or failed response, shown read-only.
	Cancelled
)

const (
	// maxSource bounds a program, a field value and a tool result.
	maxSource = 1 << 20
	// maxMessage bounds a stored message, which adds the state to the source.
	maxMessage = 4 * maxSource
	// maxEvents bounds the events a host has not drained.
	maxEvents = 256
	// maxPending bounds the tool calls a host has not answered, so a program
	// cannot queue unbounded work by looping actions or queries.
	maxPending = 64
)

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

// toolID numbers tool requests across sessions, so a reply meant for an
// earlier response can never match a call of a later one.
var toolID atomic.Uint64

var (
	errTooManyPending = errors.New("too many pending tool calls")
	errToolLimit      = errors.New("tool result exceeds 1 MiB")
)

// OperationError explains a rejected host operation. Code is stable; Message
// is for display. Program problems instead appear in Session.Diagnostics.
type OperationError struct {
	Code    string
	Message string
}

func (e *OperationError) Error() string { return "openui: " + e.Message }

// tools are the tool names a response may call, per kind.
type tools struct{ queries, mutations []string }

// Session owns one mounted response. Use it on MyGo's UI thread and never
// copy it. Evaluation runs only when the program or its inputs change.
type Session struct {
	cat        *catalog
	phase      Phase
	generation uint64
	source     string
	stream     *openuilang.Stream
	runtime    *openuilang.Runtime
	root       *element
	controls   map[string]*control
	fields     []*control
	// mutations names the program's Mutation statements: a primary form
	// button validates before it runs one, but not before it runs a Query.
	mutations []string
	focus     string
	tabs      map[string]string
	issues    []Diagnostic
	// actionIssue is why the last press did not do all it asked for.
	actionIssue *Diagnostic
	events      []Event
	tools       []ToolRequest
	// pending maps the ToolRequest ids the host has not answered to the
	// runtime's fetch ids.
	pending map[uint64]uint64
	// configured applies to the next response; allowed to this one.
	configured, allowed tools
	// boxes are where the last Render drew each component, by widget key.
	boxes  map[string]ui.Rect
	images imageState
	// Widget interactions run in order after traversal, before Render returns.
	rendering    bool
	interactions []func()
	err          error
}

// Phase reports where the current response is in its lifetime.
func (s *Session) Phase() Phase { return s.phase }

// Source returns the program text received so far.
func (s *Session) Source() string { return s.source }

// State returns a snapshot of the $variables and edited form fields.
func (s *Session) State() map[string]any {
	if s.runtime == nil {
		return map[string]any{}
	}
	return goMap(s.runtime.State())
}

// Diagnostics returns the current read-only list, cleared on recovery.
func (s *Session) Diagnostics() []Diagnostic { return s.issues }

// Err explains the last rejected stream, edit, action, tool completion or
// storage operation. Read it immediately after a false return or empty
// StoredMessage. A successful operation clears it.
func (s *Session) Err() error { return s.err }

func (s *Session) reject(code, message string) bool {
	s.err = &OperationError{Code: code, Message: message}
	return false
}

// DrainEvents returns and clears the events the user's actions produced.
func (s *Session) DrainEvents() []Event { out := s.events; s.events = nil; return out }

// DrainTools returns and clears the tool calls awaiting the host. Answer
// each with CompleteTool.
func (s *Session) DrainTools() []ToolRequest { out := s.tools; s.tools = nil; return out }

// ConfigureTools sets separate allowlists for subsequent responses. Both
// default to empty. Queries may be requested as soon as the stream finishes.
// A call to a tool outside its list fails at once with a tool-not-found
// diagnostic naming the allowed tools, and the host never sees it.
func (s *Session) ConfigureTools(queries, mutations []string) {
	s.configured = tools{slices.Clone(queries), slices.Clone(mutations)}
}

// fail ends the response for good: nothing renders and no call can resume.
func (s *Session) fail(code, message string) bool {
	s.images.reset()
	s.stream = nil
	s.phase, s.root, s.controls, s.fields, s.tools, s.pending, s.runtime = Cancelled, nil, nil, nil, nil, nil, nil
	s.issues = []Diagnostic{{Source: "runtime", Code: code, Message: message}}
	return s.reject(code, message)
}

func sourceError(text string, size int) *OperationError {
	if size > maxSource {
		return &OperationError{"source-limit", "Program exceeds 1 MiB"}
	}
	if !utf8.ValidString(text) {
		return &OperationError{"invalid-utf8", "Expected decoded UTF-8 text"}
	}
	return nil
}

// Begin clears prior state, events and pending tool calls and returns the
// token required for every operation on this stream.
func (s *Session) Begin() uint64 {
	cat := s.cat
	if cat == nil {
		// A zero Session renders the built-in components.
		cat = defaultCatalog()
	}
	s.images.reset()
	*s = Session{
		cat: cat, phase: Streaming, generation: s.generation + 1,
		stream: openuilang.NewStream(cat.parser), runtime: openuilang.NewRuntime(cat.parser),
		tabs: make(map[string]string), pending: make(map[uint64]uint64),
		configured: s.configured, allowed: s.configured,
		images: imageState{policy: s.images.policy},
	}
	return s.generation
}

func (s *Session) currentStream(id uint64) bool {
	if s.generation != id {
		return s.reject("stale-stream", "Stream was replaced")
	}
	if s.phase != Streaming {
		return s.reject("not-streaming", "No stream in progress")
	}
	s.err = nil
	return true
}

// Push accepts a decoded UTF-8 delta, not an accumulated snapshot.
func (s *Session) Push(id uint64, delta string) bool {
	return s.PushBatch(id, delta)
}

// PushBatch accepts a frame's decoded UTF-8 deltas together. It parses,
// evaluates and projects only the resulting prefix, not intermediate states.
func (s *Session) PushBatch(id uint64, deltas ...string) bool {
	if !s.currentStream(id) {
		return false
	}
	size := len(s.source)
	for _, delta := range deltas {
		size += len(delta)
		if err := sourceError(delta, size); err != nil {
			return s.fail(err.Code, err.Message)
		}
	}
	if size == len(s.source) {
		return true
	}
	program := s.stream.Push(strings.Join(deltas, ""))
	s.source = s.stream.Text()
	s.apply(s.runtime.SetProgram(program, true))
	s.refresh()
	return true
}

// Finish ends the stream: the program is checked, buttons become active
// and queries run.
func (s *Session) Finish(id uint64) bool {
	if !s.currentStream(id) {
		return false
	}
	s.phase = Ready
	p := s.stream.End()
	s.stream = nil
	s.mutations = p.Mutations()
	s.apply(s.runtime.SetProgram(p, false))
	s.apply(s.runtime.EndStream())
	s.refresh()
	return true
}

// Cancel interrupts the stream, leaving what arrived on screen, read-only.
func (s *Session) Cancel(id uint64) bool {
	if !s.currentStream(id) {
		return false
	}
	s.phase = Cancelled
	s.stream = nil
	return true
}

// Replace mounts a new response. A true return means the source was accepted;
// consult Diagnostics for recoverable problems in the program.
func (s *Session) Replace(source string) bool {
	s.Begin()
	if err := sourceError(source, len(source)); err != nil {
		return s.fail(err.Code, err.Message)
	}
	s.mount(source)
	return true
}

// Update replaces the same complete program, keeping edits and bindings.
// Pending tool calls and suspended actions are dropped: an edit can give a
// statement another meaning, so an old result must not land in it.
func (s *Session) Update(source string) bool {
	if s.phase != Ready {
		return s.reject("not-ready", "Only a finished response can be updated")
	}
	if err := sourceError(source, len(source)); err != nil {
		return s.reject(err.Code, err.Message)
	}
	s.err = nil
	s.images.reset()
	state, _ := s.runtime.Snapshot()
	s.runtime = openuilang.NewRuntime(s.cat.parser)
	s.pending, s.tools, s.actionIssue = make(map[uint64]uint64), nil, nil
	s.apply(s.runtime.Restore(state, nil))
	s.mount(source)
	return true
}

// mount runs a checked, complete source on the current runtime.
func (s *Session) mount(source string) {
	s.stream = nil
	s.phase, s.source = Ready, source
	p := openuilang.Parse(source, s.cat.parser)
	s.mutations = p.Mutations()
	s.apply(s.runtime.SetProgram(p, false))
	s.apply(s.runtime.EndStream())
	s.refresh()
}

// ApplyPatch merges a completed OpenUI edit by statement name.
func (s *Session) ApplyPatch(patch string) bool {
	if s.phase != Ready {
		return s.reject("not-ready", "Only a finished response can be patched")
	}
	if err := sourceError(patch, len(patch)); err != nil {
		return s.reject(err.Code, err.Message)
	}
	return s.Update(openuilang.Merge(s.source, patch))
}

// apply carries out the runtime's effects. Fetches become tool requests, or
// fail at once when not allowed; the failure's own effects run in turn.
func (s *Session) apply(effects []openuilang.Effect) {
	for len(effects) > 0 {
		switch e := effects[0].(type) {
		case openuilang.FetchEffect:
			effects = append(effects, s.request(e)...)
		case openuilang.EventEffect:
			s.emit(e.Event)
		case openuilang.WakeEffect, openuilang.RedrawEffect:
			// The host advances refreshes with Tick, and every caller
			// projects the tree again.
		}
		effects = effects[1:]
	}
}

func (s *Session) request(f openuilang.FetchEffect) []openuilang.Effect {
	kind, allowed := "query", s.allowed.queries
	if f.Mutation {
		kind, allowed = "mutation", s.allowed.mutations
	}
	switch {
	case !slices.Contains(allowed, f.Tool):
		return s.runtime.Deliver(f.ID, nil, openuilang.ToolNotFoundError{Tools: allowed}, time.Now())
	case len(s.pending) >= maxPending:
		return s.runtime.Deliver(f.ID, nil, errTooManyPending, time.Now())
	}
	id := toolID.Add(1)
	s.pending[id] = f.ID
	s.tools = append(s.tools, ToolRequest{ID: id, Kind: kind, Name: f.Tool, Args: openuilang.MarshalJSON(f.Args)})
	return nil
}

func (s *Session) emit(e openuilang.Event) {
	if e.Type == "open_url" {
		u, _ := e.Params.Get("url")
		if !safeURL(text(u)) {
			s.actionIssue = &Diagnostic{
				Source: "runtime", Code: "unsafe-url",
				Message: "Only HTTP(S) links without credentials are allowed",
			}
			return
		}
	}
	if len(s.events) >= maxEvents {
		s.actionIssue = &Diagnostic{Source: "runtime", Code: "event-limit", Message: "Drain pending events before continuing"}
		return
	}
	state, _ := e.FormState.(*openuilang.Map)
	s.events = append(s.events, Event{
		Type: e.Type, HumanFriendlyMessage: e.HumanFriendlyMessage,
		Params: goMap(e.Params), FormName: e.FormName, FormState: goMap(state),
	})
}

// safeURL accepts only web links: a file:, javascript: or custom-scheme URL
// opened by the host could run or reveal local things, and credentials in
// a link are a phishing vector.
func safeURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
}

// refresh projects the runtime's tree for the widgets and, once the stream
// has finished, collects the diagnostics.
func (s *Session) refresh() {
	p := s.project()
	// Incomplete streams may still supply the selected option. For a
	// complete reply, clear removed choices before validation or submission.
	if s.phase == Ready && len(p.stale) > 0 {
		for _, field := range p.stale {
			s.store(field, openuilang.String(""))
		}
		p = s.project()
	}
	if s.phase != Ready {
		// Problems mid-stream are about text still to come.
		s.issues = nil
		return
	}
	problems := s.runtime.Problems()
	issues := make([]Diagnostic, 0, len(problems)+len(p.issues)+2)
	for i := range problems {
		pr := &problems[i]
		issues = append(issues, Diagnostic{
			Source: string(pr.Source), Code: pr.Code, Message: pr.Message,
			StatementID: pr.StatementID, Component: pr.Component, Path: pr.Path, Hint: pr.Hint,
			Severity: pr.Severity, ToolName: pr.ToolName,
		})
	}
	issues = append(issues, p.issues...)
	if p.limited {
		issues = append(issues, Diagnostic{
			Source: "runtime", Code: "component-limit",
			Message: "Program exceeds 4096 components, 4096 expanded items or 64 levels; excess content is hidden",
		})
	}
	if s.root == nil && len(issues) == 0 {
		issues = append(issues, Diagnostic{Source: "runtime", Code: "no-root", Message: "No renderable root component"})
	}
	if s.actionIssue != nil {
		issues = append(issues, *s.actionIssue)
	}
	s.issues = issues
}

func (s *Session) project() *projector {
	tree, _ := s.runtime.Tree()
	p := newProjector(s.runtime, s.cat, s.mutations)
	s.root = p.project(tree, s.cat.content, "", make(map[string]int), "", 0)
	s.controls, s.fields = p.controls, p.fields
	return p
}

// Edit changes the first text, select or radio field with this OpenUI
// statement ID.
func (s *Session) Edit(statement, value string) bool {
	e := s.root.find(statement)
	if e == nil || !s.edit(e.key, value) {
		return s.reject("invalid-edit", "Field is unavailable or does not accept this value")
	}
	s.err = nil
	return true
}

// SetChecked checks or unchecks the item named item of the first
// CheckBoxGroup or SwitchGroup with this OpenUI statement ID.
func (s *Session) SetChecked(statement, item string, checked bool) bool {
	e := s.root.find(statement)
	if e == nil || !s.check(e.key, item, checked) {
		return s.reject("invalid-item", "Toggle or item is unavailable")
	}
	s.err = nil
	return true
}

// Press activates the first button with this statement ID. A handled press
// can fail validation without emitting an event.
func (s *Session) Press(statement string) bool {
	e := s.root.find(statement)
	if s.phase != Ready {
		return s.reject("not-ready", "Only a finished response can act")
	}
	if e == nil || s.controls[e.key] == nil || s.controls[e.key].plan == nil {
		return s.reject("invalid-action", "No action for this statement")
	}
	s.err = nil
	s.press(e.key)
	return true
}

// edit writes a text or choice field. A choice, such as a Select or a
// RadioGroup, only takes one of its listed option values.
func (s *Session) edit(key, value string) bool {
	if (s.phase != Ready && s.phase != Streaming) || len(value) > maxSource || !utf8.ValidString(value) {
		return false
	}
	c := s.controls[key]
	if c == nil || c.plan != nil || c.toggles || (c.options != nil && !slices.Contains(c.options, value)) {
		return false
	}
	if s.rendering {
		s.interactions = append(s.interactions, func() { s.edit(key, value) })
		return true
	}
	s.store(c, openuilang.String(value))
	s.refresh()
	return true
}

// check writes one item of a toggle group. The group's value is a record of
// every listed item, as upstream writes it, so the items shown checked by
// default go with the one the user changed.
func (s *Session) check(key, item string, on bool) bool {
	if s.phase != Ready && s.phase != Streaming {
		return false
	}
	c := s.controls[key]
	if c == nil || !c.toggles || !slices.Contains(c.options, item) {
		return false
	}
	if s.rendering {
		s.interactions = append(s.interactions, func() { s.check(key, item, on) })
		return true
	}
	// The projection built the record for this control alone; the runtime
	// keeps the clone as it is.
	record := c.value.(*openuilang.Map).Clone()
	record.Set(item, openuilang.Bool(on))
	s.store(c, record)
	s.refresh()
	return true
}

// store writes a field's value: its $variable when bound, else its form
// field. The caller refreshes the projection.
func (s *Session) store(c *control, v openuilang.Value) {
	if c.binding != "" {
		s.apply(s.runtime.SetState(c.binding, v))
	} else {
		s.apply(s.runtime.SetField(c.form, strings.ToLower(c.kind), c.name, v))
	}
}

// press runs a button's action. A submit button checks its form first and,
// when a field fails, focuses the first such field instead of acting.
func (s *Session) press(key string) {
	if s.rendering {
		s.interactions = append(s.interactions, func() { s.press(key) })
		return
	}
	c := s.controls[key]
	if s.phase != Ready || c == nil || c.plan == nil {
		return
	}
	s.actionIssue = nil
	// What the user sees is what the action validates and sends: a default
	// shown but never written, such as a RadioGroup's defaultValue, would
	// otherwise fail a required rule and be missing from the form state.
	for _, f := range s.fields {
		if f.defaulted && f.form == c.form {
			s.store(f, f.value)
		}
	}
	if c.submit {
		if invalid := s.runtime.Validate(c.form); len(invalid) > 0 {
			s.focus = s.fieldKey(c.form, invalid[0])
			s.refresh()
			return
		}
	}
	s.apply(s.runtime.Act(c.label, c.form, c.plan))
	s.refresh()
}

func (s *Session) fieldKey(form, name string) string {
	for _, f := range s.fields {
		if f.form == form && f.name == name {
			return f.key
		}
	}
	return ""
}

// CompleteTool resumes an authorized call. Stale and duplicate replies are
// rejected. An invalid or oversized result completes the call as a failure,
// reported in Diagnostics. A failed mutation stops its action plan.
func (s *Session) CompleteTool(id uint64, result any, failure error) bool {
	fetch, ok := s.pending[id]
	if !ok {
		return s.reject("stale-tool", "Tool call is no longer pending")
	}
	s.err = nil
	var value openuilang.Value
	if failure == nil {
		data, err := json.Marshal(result)
		switch {
		case err != nil:
			failure = err
		case len(data) > maxSource:
			failure = errToolLimit
		default:
			value, failure = openuilang.ParseJSON(data)
		}
	}
	delete(s.pending, id)
	s.apply(s.runtime.Deliver(fetch, value, failure, time.Now()))
	s.refresh()
	return true
}

// Tick advances Query refresh intervals from a host-owned timer. Pass the
// wall-clock time; tool results are timed with it too.
func (s *Session) Tick(now time.Time) {
	if s.phase != Ready {
		return
	}
	effects := s.runtime.Tick(now)
	for _, e := range effects {
		if _, wake := e.(openuilang.WakeEffect); !wake {
			s.apply(effects)
			s.refresh()
			return
		}
	}
}

// StoredMessage includes local field values. Treat the result as private.
// An empty result indicates a failure; check Err before replacing stored history.
func (s *Session) StoredMessage() string {
	if s.runtime == nil || s.phase == Idle {
		s.reject("no-response", "No response to save")
		return ""
	}
	// Only what the user or an action changed: declared defaults come from
	// the program, so a later edit of a default still applies.
	state, _ := s.runtime.Snapshot()
	attributes := openuilang.NewMap(1)
	attributes.Set("library", openuilang.String(libraryID+"@"+s.cat.version))
	raw := openuilang.WriteMessage(openuilang.Message{
		Content: s.source, Context: state,
		Attributes: attributes, End: s.phase == Ready,
	})
	if len(raw) > maxMessage {
		s.reject("message-limit", "Stored response exceeds 4 MiB")
		return ""
	}
	s.err = nil
	return raw
}

// LoadMessage restores compatible history. Interrupted messages render inertly.
func (s *Session) LoadMessage(raw string) bool {
	id := s.Begin()
	if len(raw) > maxMessage || !utf8.ValidString(raw) {
		return s.fail("invalid-message", "Invalid stored response")
	}
	m := openuilang.ReadMessage(raw, false)
	lib, _ := m.Attributes.Get("library")
	version, _ := m.Attributes.Get("libraryVersion")
	if (lib != nil && text(lib) != libraryID+"@"+s.cat.version) || (version != nil && text(version) != s.cat.version) {
		return s.fail("incompatible-library", "Stored response uses a different library or version")
	}
	if state, ok := m.Context.(*openuilang.Map); ok {
		s.apply(s.runtime.Restore(state, nil))
	}
	if m.End || !strings.Contains(raw, openuilang.MessagePrefix+"content") {
		if err := sourceError(m.Content, len(m.Content)); err != nil {
			return s.fail(err.Code, err.Message)
		}
		s.mount(m.Content)
		return true
	}
	return s.Push(id, m.Content) && s.Cancel(id)
}

// goMap converts an object to plain Go values for the host.
func goMap(m *openuilang.Map) map[string]any {
	out := make(map[string]any, m.Len())
	for k, v := range m.All() {
		out[k] = goValue(v)
	}
	return out
}

func goValue(v openuilang.Value) any {
	switch v := v.(type) {
	case nil:
		return nil
	case openuilang.Bool:
		return bool(v)
	case openuilang.Number:
		return float64(v)
	case openuilang.String:
		return string(v)
	case openuilang.List:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = goValue(item)
		}
		return out
	case *openuilang.Map:
		return goMap(v)
	default:
		// A component, binding or plan kept in state: its JSON form.
		return json.RawMessage(openuilang.MarshalJSON(v))
	}
}
