package openui

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"
)

//go:generate npm --prefix internal/lang run build
//go:embed internal/lang/runtime.js
var runtimeJS string

var program = sync.OnceValue(func() *goja.Program {
	return goja.MustCompile("openui.js", runtimeJS+"\nopenui.dispatch", false)
})

// Only the bundled library is executable. Model output and host results are
// arguments to the parser, never JavaScript. Each session has its own VM.
type engine struct {
	vm       *goja.Runtime
	dispatch goja.Callable
}

var toolID atomic.Uint64

func newEngine() *engine {
	vm := goja.New()
	vm.SetMaxCallStackSize(1024)
	vm.Set("nextToolID", func() uint64 { return toolID.Add(1) })
	vm.Set("matches", func(pattern, value string) bool {
		if len(pattern) > 1024 {
			return false
		}
		ok, err := regexp.MatchString(pattern, value)
		return err == nil && ok
	})
	vm.Set("validURL", func(raw string) bool {
		u, err := url.Parse(raw)
		return err == nil && u.IsAbs() && u.Hostname() != ""
	})
	vm.Set("safeURL", func(raw string) bool {
		u, err := url.Parse(raw)
		return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Hostname() != "" && u.User == nil
	})
	v, err := vm.RunProgram(program())
	if err != nil {
		panic(fmt.Errorf("initializing bundled OpenUI runtime: %w", err))
	}
	dispatch, ok := goja.AssertFunction(v)
	if !ok {
		panic("missing OpenUI dispatch")
	}
	return &engine{vm, dispatch}
}

func (e *engine) call(op string, args ...any) (goja.Value, error) {
	values := make([]goja.Value, len(args)+1)
	values[0] = e.vm.ToValue(op)
	for i, arg := range args {
		values[i+1] = e.vm.ToValue(arg)
	}
	// A timed-out engine is discarded, never reused after interruption.
	timer := time.AfterFunc(time.Second, func() { e.vm.Interrupt("OpenUI operation timed out") })
	value, err := e.dispatch(goja.Undefined(), values...)
	if !timer.Stop() && err == nil {
		return nil, fmt.Errorf("OpenUI operation timed out")
	}
	return value, err
}

// LibrarySpec returns the versioned OpenUI prompt and parser schema. Keep
// property order intact when transporting it: it determines argument order.
func LibrarySpec() json.RawMessage {
	value, err := newEngine().call("spec")
	if err != nil {
		panic(err)
	}
	return json.RawMessage(value.String())
}
