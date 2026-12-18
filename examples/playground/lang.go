package main

import (
	"regexp"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// tokens are what the editor tints: strings, $variables and @actions,
// component names, numbers and literals. OpenUI Lang has no comments and no
// multi-line tokens, so each line highlights on its own.
var tokens = regexp.MustCompile(`"(?:[^"\\]|\\.)*"?|[@$]\w+|\b[A-Z]\w*|\b(?:true|false|null)\b|\b\d+(?:\.\d+)?\b`)

var openUILang = &editor.Language{
	Name:       "OpenUI Lang",
	Extensions: []string{".oui"},
	Brackets:   []editor.BracketPair{{Open: "(", Close: ")"}, {Open: "[", Close: "]"}, {Open: "{", Close: "}"}},
	AutoClose:  []editor.BracketPair{{Open: "(", Close: ")"}, {Open: "[", Close: "]"}, {Open: "{", Close: "}"}, {Open: `"`, Close: `"`}},
	TabSize:    2,
	Tokenizer: editor.TokenizerFunc(func(line string, _ uint64, out []editor.Token) ([]editor.Token, uint64) {
		end := 0
		for _, m := range tokens.FindAllStringIndex(line, -1) {
			if m[0] > end {
				out = append(out, editor.Token{End: m[0], Kind: editor.TokenText})
			}
			kind := editor.TokenNumber
			switch ch := line[m[0]]; {
			case ch == '"':
				kind = editor.TokenString
			case ch == '$':
				kind = editor.TokenVariable
			case ch == '@':
				kind = editor.TokenFunction
			case ch >= 'A' && ch <= 'Z':
				kind = editor.TokenType
			case ch >= 'a' && ch <= 'z':
				kind = editor.TokenConstant
			}
			out = append(out, editor.Token{End: m[1], Kind: kind})
			end = m[1]
		}
		if end < len(line) {
			out = append(out, editor.Token{End: len(line), Kind: editor.TokenText})
		}
		return out, 0
	}),
}

// The editor is dark in shadcn/ui's zinc greys, as the source panes of the
// chat example and the docs: names bright, values light, strings dim.
var (
	zinc50  = ui.Hex("#fafafa")
	zinc200 = ui.Hex("#e4e4e7")
	zinc400 = ui.Hex("#a1a1aa")
	zinc500 = ui.Hex("#71717a")
	zinc800 = ui.Hex("#27272a")
	zinc950 = ui.Hex("#09090b")
)

// codeTheme colors the editor; the fields left zero follow the dark theme
// the editor builds in.
func codeTheme() *editor.Theme {
	t := &editor.Theme{
		Background: zinc950, Text: zinc400, LineNumber: ui.Hex("#52525b"), ActiveLineNumber: zinc200,
		ActiveLine: ui.RGBA(255, 255, 255, .03), Cursor: zinc50, Selection: ui.RGBA(250, 250, 250, .18),
		InactiveSelection: ui.RGBA(250, 250, 250, .1), IndentGuide: zinc800,
	}
	t.Tokens[editor.TokenType] = editor.TokenStyle{Color: zinc50}
	t.Tokens[editor.TokenFunction] = editor.TokenStyle{Color: zinc50}
	t.Tokens[editor.TokenVariable] = editor.TokenStyle{Color: zinc200}
	t.Tokens[editor.TokenNumber] = editor.TokenStyle{Color: zinc200}
	t.Tokens[editor.TokenConstant] = editor.TokenStyle{Color: zinc200}
	t.Tokens[editor.TokenString] = editor.TokenStyle{Color: zinc500}
	return t
}
