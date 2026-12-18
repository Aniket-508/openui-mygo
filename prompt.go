package openui

import (
	"strings"
	"unicode"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
	"github.com/Aniket-508/openui-mygo/examples"
)

// SystemPrompt returns the system prompt that teaches a model this catalog:
// the component signatures, bindings and built-in functions, with the
// bundled programs as examples. Tools are left out; a host that authorizes
// some with ConfigureTools should describe them in its own prompt.
func SystemPrompt() string {
	on := true
	off := false
	prompt := library().SystemPrompt(openuilang.PromptOptions{
		Examples:         []string{example(examples.Signup), example(examples.Insights), example(examples.Tickets)},
		Bindings:         &on,
		BuiltinFunctions: &on,
		ToolCalls:        &off,
		AdditionalRules: []string{
			"Use only these components. TextContent shows plain text, not markup.",
			"Use unique form names and unique field names within each scope.",
			`Use type "submit" to validate a form and "button" to bypass validation.`,
		},
	})
	// The renderer disables a button without an action rather than sending
	// its label to the model, so the generic default would mislead it.
	return strings.Replace(prompt,
		"Buttons without an action automatically send their label to the assistant (equivalent to @ToAssistant(label)).",
		"Always supply an explicit action. Buttons without an action are disabled.", 1)
}

func example(source string) string {
	return "```openui-lang\n" + strings.TrimRightFunc(source, unicode.IsSpace) + "\n```"
}
