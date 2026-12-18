package openui

import (
	"strings"
	"unicode"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
	"github.com/Aniket-508/openui-mygo/examples"
)

// PromptOptions selects what the system prompt teaches beyond the catalog.
type PromptOptions struct {
	// Tools are the tools a program may call with Query and Mutation. Pass
	// only trusted descriptors the session also authorizes with
	// ConfigureTools; Query, Mutation and @Run are taught only with tools.
	Tools []openuilang.Tool
	// EditMode teaches answering with the changed statements only, for a
	// host that merges them with ApplyPatch.
	EditMode bool
}

// SystemPrompt returns the system prompt that teaches a model this library:
// the component signatures, custom components included, bindings and the
// built-in functions, with the bundled sign-up and insights programs as
// examples.
func (l *Library) SystemPrompt(opts PromptOptions) string { return l.catalog().systemPrompt(opts) }

// SystemPrompt returns the built-in components' system prompt, without
// tools; see Library.SystemPrompt.
func SystemPrompt() string { return defaultCatalog().systemPrompt(PromptOptions{}) }

func (cat *catalog) systemPrompt(opts PromptOptions) string {
	on := true
	calls := len(opts.Tools) > 0
	prompt := cat.parser.SystemPrompt(openuilang.PromptOptions{
		Examples:         []string{example(examples.Signup), example(examples.Insights)},
		Tools:            opts.Tools,
		ToolCalls:        &calls,
		Bindings:         &on,
		BuiltinFunctions: &on,
		EditMode:         opts.EditMode,
		AdditionalRules: []string{
			"Use only the listed components. TextContent displays plain text.",
			"Give each form a unique name and each field a unique name in its form.",
			"In a form, a primary button validates the fields before it acts; give a cancel button the secondary or tertiary variant.",
		},
	})
	// lang-core describes the React button default even for other
	// libraries. This renderer disables a button without an action rather
	// than sending its label to the model, so the default would mislead it.
	return strings.Replace(prompt,
		"Buttons without an action automatically send their label to the assistant (equivalent to @ToAssistant(label)).",
		"Always provide an explicit action. Buttons without an action are disabled.", 1)
}

func example(source string) string {
	return "```openui-lang\n" + strings.TrimRightFunc(source, unicode.IsSpace) + "\n```"
}
