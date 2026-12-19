// Command docgen writes the docs site's component reference from the
// catalog itself: the signatures, descriptions and defaults of the built-in
// components come from openui.LibrarySpec, and the official components this
// catalog leaves out from the official library golden that TestOfficialABI
// reads. The notes on how each component looks and behaves in MyGo are
// written here, by component, and every component must have them.
//
// The docs build runs it from the repository root:
//
//	go run ./internal/docgen -o docs/content/components.md
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"regexp"
	"slices"
	"strings"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
	"github.com/Aniket-508/openui-mygo"
)

// groups orders the reference as the README's table does.
var groups = []struct {
	name, intro string
	members     []string
}{
	{"Layout", "The root of a program is a `Stack`. Item components go only inside their parent.", []string{
		"Stack", "Card", "Tabs", "TabItem", "Accordion", "AccordionItem", "Steps", "StepsItem", "Separator",
	}},
	{"Content", "", []string{"CardHeader", "TextContent", "MarkDownRenderer", "Callout", "Image", "CodeBlock"}},
	{"Data", "", []string{
		"Table", "Col", "TagBlock", "Tag", "ListBlock", "ListItem", "FollowUpBlock", "FollowUpItem",
	}},
	{"Charts", "Charts are monochrome: each series takes a grey between the theme's text colour and the page, so they read in any theme. A chart whose data doesn't fit its labels is hidden with an `invalid-data` diagnostic.", []string{
		"BarChart", "LineChart", "HorizontalBarChart", "Series", "PieChart",
	}},
	{"Forms", "Fields are editable while a reply streams; buttons act once it is finished. See [Actions and tools](/actions) for validation and the form state events carry.", []string{
		"Form", "FormControl", "Input", "TextArea", "Select", "SelectItem", "CheckBoxGroup", "CheckBoxItem",
		"RadioGroup", "RadioItem", "SwitchGroup", "SwitchItem",
	}},
	{"Buttons", "", []string{"Buttons", "Button"}},
}

// notes say how each component looks and behaves here, beyond its
// signature and description, and where it differs from @openuidev/react-ui.
var notes = map[string]string{
	"Stack": "- Gaps in DIPs: `none` 0, `xs` 4, `s` 6, `m` 12, `l` 20, `xl` 28, `2xl` 40 (multiples of the theme's `Spacing`, 4 in `openui.Theme`).\n" +
		"- With `wrap: true`, `justify: \"between\"` keeps wrapped rows start-aligned, as upstream does.",
	"Card": "- `card` is shadcn's Card, a hairline border and shadow-sm; `sunk` sits on the muted fill; `clear` has no frame.\n" +
		"- The layout arguments after `variant` work as in `Stack`.",
	"Tabs":          "- The chosen tab is kept by its `value`, so it survives streaming and edits. The first tab shows until the user picks another.",
	"TabItem":       "- `content` takes the same components as a `Stack`.",
	"Accordion":     "- One section is open at a time. The choice is kept by `value`; when the open section's value disappears, the first opens again.",
	"AccordionItem": "- `content` takes the same components as a `Stack`.",
	"Steps":         "- Numbered markers joined by a line, as upstream.",
	"StepsItem":     "- `details` is Markdown, as upstream renders it.",
	"Separator":     "- A hairline across a column, or down a row when `vertical`. `decorative` hides it from assistive technology.",
	"CardHeader":    "- A heading over a muted subtitle; either may be left out.",
	"TextContent":   "- The text is never parsed as markup. Use `MarkDownRenderer` for Markdown.",
	"MarkDownRenderer": "- Variants frame the text as `Card`'s do.\n" +
		"- Links don't open by themselves: a click queues an `open_url` event under `@OpenUrl`'s rules. Links to a heading in the text stay inside it.\n" +
		"- Images in the Markdown show their descriptions; nothing is loaded.",
	"Callout": "- shadcn's Alert with Lucide icons. Only `error` takes colour, the theme's `Danger`; the other variants are grey in `openui.Theme`.\n" +
		"- Bound to a `$boolean`, it shows while the variable is true and gets a dismiss button that sets it to `false` once the reply is finished. Upstream dismisses it on a timer instead.",
	"Image": "- Framed at 3:2, at most 640 DIPs wide, showing the alt text until the picture loads.\n" +
		"- Pictures and list thumbnails load only when the reply is `Ready`, subject to `Session.SetImagePolicy`. HTTP(S) URLs without credentials load through MyGo's image cache; absolute paths and `file:` URLs load local files for `Image` only; anything else shows the alt text.\n" +
		"- In a browser (`js/wasm`) the page fetches the picture, so it loads only from servers that allow cross-origin requests (CORS). The showcase's go.dev banner doesn't, and its frame stays empty in the [playground](/playground/#/showcase).",
	"CodeBlock": "- Highlighted with the tokenizers of MyGo's code editor, under the language label and a **Copy** button. Long lines scroll sideways.",
	"Table": "- Every column must hold the same number of cells, at least one, and at most 4096 cells in all. Otherwise the table is hidden with an `invalid-data` diagnostic.\n" +
		"- Shows up to eight rows, then scrolls.",
	"Col": "- A cell is a string, a finite number, a boolean or a component such as `Tag` or `Button`, for example from `@Each`.\n" +
		"- `\"number\"` aligns the column to the end. `\"action\"` draws like `\"string\"`.",
	"TagBlock": "- Neutral tags in a wrapping row.",
	"Tag": "- shadcn's Badge: `neutral` is outlined, `info`, `success` and `warning` sit on the muted fill (grey in `openui.Theme`), `danger` is solid red. The text stays on one line and ends with an ellipsis.\n" +
		"- `icon` is accepted and not drawn.",
	"ListBlock": "- `\"number\"` numbers the items; `\"image\"` shows each item's `image`, an HTTP(S) picture through MyGo's image cache, or an empty frame named by its alt text.\n" +
		"- Markers are smaller when no item has a subtitle.",
	"ListItem":      "- With an `action`, the item is a full-width button showing `actionLabel` and a chevron. It acts once the reply is finished.",
	"FollowUpBlock": "- Under a \"Related queries\" heading, as upstream.",
	"FollowUpItem":  "- Pressing it queues a `continue_conversation` event with the text, once the reply is finished.",
	"BarChart": "- `height` defaults to 200 and is clamped to 80–800 DIPs. The plot scrolls when the bars need more room.\n" +
		"- `\"stacked\"` stacks every series; `stackGroups` is accepted and not used.\n" +
		"- Each `Series` needs one finite number or `null` per label, and labels × series is at most 4096.",
	"LineChart": "- `\"linear\"` draws straight segments, `\"natural\"` a monotone curve (smooth, and it never overshoots a value), `\"step\"` steps.\n" +
		"- `null` breaks the line. Every value has a dot. The pointer or the arrow keys pick a label and show its values in a card.\n" +
		"- `height` works as in `BarChart`.",
	"HorizontalBarChart": "- 200 DIPs high; the plot scrolls when its labels need more room.\n" +
		"- Data rules are those of `BarChart`.",
	"Series": "- Goes only in `BarChart`, `LineChart` and `HorizontalBarChart`.",
	"PieChart": "- Slices run clockwise from twelve o'clock, or across the top half for `\"semiCircular\"`, beside a legend with each label's value and share.\n" +
		"- One finite, non-negative value per label, at most 4096.",
	"Form":        "- Fields stack above the buttons. Return in a single-line field presses the form's first validating button.",
	"FormControl": "- Puts the label above the field and `hint` under it, and shows the field's validation error.",
	"Input":       "- shadcn's Input, 36 DIPs tall. `password` masks the text. `email`, `number` and `url` pick the matching on-screen keyboard; `email` and `url` turn off autocapitalization and autocorrect.",
	"TextArea":    "- `rows` sets the visible height, 3 by default and at most 24; longer text scrolls.",
	"Select": "- An outlined trigger with a chevron and a menu that ticks the chosen item. The field stores the item's `value`, not its label.\n" +
		"- `size` works as `Button`'s.",
	"SelectItem":    "- Values must be unique; the Select accepts no other value.",
	"CheckBoxGroup": "- The value is `{name: true | false}` for each listed item, else its `defaultChecked`.",
	"CheckBoxItem":  "- `description` shows under the label.",
	"RadioGroup":    "- One Tab stop; the arrow keys choose. Shows `defaultValue` until the field holds a value, as upstream does.",
	"RadioItem":     "- `description` shows under the label.",
	"SwitchGroup":   "- shadcn's Switch, 32 × 18 DIPs. `variant` frames the group as `Card`'s do. The value works as `CheckBoxGroup`'s.",
	"SwitchItem":    "- The switch leads, with its label and description beside it; a click on the label flips it.",
	"Buttons":       "- A wrapping row by default; `\"column\"` stacks the buttons.",
	"Button": "- `primary` is solid, `secondary` outlined, `tertiary` bare (shadcn's ghost), and `destructive` solid in the theme's `Danger`.\n" +
		"- Sizes are 24, 32, 36 and 40 DIPs tall, as shadcn's `h-6` to `h-10`.\n" +
		"- Without an action the button is disabled; upstream sends its label to the assistant instead. Buttons act only once the reply is finished.",
}

func main() {
	out := flag.String("o", "", "write the page to this file instead of standard output")
	golden := flag.String("official", "testdata/official-library.json", "the official library golden, for the components left out")
	flag.Parse()
	page, err := render(*golden)
	if err != nil {
		log.Fatal(err)
	}
	if *out == "" {
		_, err = os.Stdout.Write(page)
	} else {
		err = os.WriteFile(*out, page, 0o644)
	}
	if err != nil {
		log.Fatal(err)
	}
}

type component struct {
	name, signature, description string
	defaults                     []string
}

var (
	contentSlot = regexp.MustCompile(`children: (\([^)]*\))\[\]`)
	rulesSlot   = regexp.MustCompile(`rules\?: (\{[^}]*\})`)
)

func render(golden string) ([]byte, error) {
	spec, err := openuilang.ParseJSON(openui.LibrarySpec())
	if err != nil {
		return nil, err
	}
	root := spec.(*openuilang.Map)
	components := field(root, "components")
	defs := field(field(root, "schema"), "$defs")
	byName := map[string]component{}
	var order []string
	for name, v := range components.All() {
		m := v.(*openuilang.Map)
		c := component{name: name, signature: text(m, "signature"), description: text(m, "description")}
		for prop, schema := range field(field(defs, name), "properties").All() {
			if d, ok := schema.(*openuilang.Map).Get("default"); ok {
				c.defaults = append(c.defaults, fmt.Sprintf("`%s: %s`", prop, openuilang.MarshalJSON(d)))
			}
		}
		byName[name] = c
		order = append(order, name)
	}
	if err := checkCoverage(order); err != nil {
		return nil, err
	}
	content := contentSlot.FindStringSubmatch(byName["Stack"].signature)
	rules := rulesSlot.FindStringSubmatch(byName["Input"].signature)
	if content == nil || rules == nil {
		return nil, fmt.Errorf("the Stack or Input signature changed shape")
	}
	shorten := strings.NewReplacer(content[1]+"[]", "Content[]", rules[1], "Rules")
	official, version, err := leftOut(golden, byName)
	if err != nil {
		return nil, err
	}

	var b bytes.Buffer
	fmt.Fprintf(&b, `---
title: Component reference
description: The %d built-in components, by the official names and positional signatures of %s.
sidebar:
  label: Components
  icon: blocks
---

<!-- Generated by go run ./internal/docgen from the catalog. Edit internal/docgen/main.go, not this page. -->

The signatures are the catalog's own, as `+"`openui.LibrarySpec()`"+` and the [system prompt](/system-prompt) give them, and match `+"`%s`"+` (`+"`TestOfficialABI`"+` checks every one). Arguments are positional: `+"`?`"+` marks an optional one, which you may leave out at the end or pass as `+"`null`"+`. A `+"`$binding<…>`"+` argument takes a `+"`$variable`"+` the component reads and writes.

Two types are shortened here:

- `+"`Content`"+` is %s. Custom components you [register](/custom-components) join it.
- `+"`Rules`"+` is `+"`%s`"+`; see [validation](/actions#validate-a-form).

Sizes are in DIPs, MyGo's device-independent pixels, with `+"[`openui.Theme`](/theme)"+`.

![The showcase example in the chat demo: a line chart of weekly installs over tabs, and a feedback form with a radio group, two ticked check boxes and a text area, beside its OpenUI Lang source.](/showcase.webp)
`, len(order), version, version, codeList(content[1]), rules[1])
	for _, g := range groups {
		fmt.Fprintf(&b, "\n## %s\n", g.name)
		if g.intro != "" {
			fmt.Fprintf(&b, "\n%s\n", g.intro)
		}
		for _, name := range g.members {
			c := byName[name]
			fmt.Fprintf(&b, "\n### %s\n\n```text\n%s\n```\n\n%s\n", name, shorten.Replace(c.signature), c.description)
			if len(c.defaults) > 0 {
				fmt.Fprintf(&b, "\nDefaults: %s.\n", strings.Join(c.defaults, ", "))
			}
			fmt.Fprintf(&b, "\n%s\n", notes[name])
		}
	}
	fmt.Fprintf(&b, `
## Limits

A reply mounts at most 4096 components, 64 levels deep. It also has a shared budget of 4096 tags in tag blocks, table cells and chart values. Content beyond either limit is hidden with a `+"`component-limit`"+` diagnostic. A program, a field's value and a tool result are each at most 1 MiB; an oversized stream is cancelled with `+"`source-limit`"+`, while a rejected edit keeps the previous reply.

## Not in this catalog

`+"`%s`"+` has %d more components, which this catalog doesn't draw. A program using one gets an `+"`unknown-component`"+` diagnostic, or you can [register your own](/custom-components) under the name:

%s.
`, version, len(official), codeList(strings.Join(official, " | ")))
	return b.Bytes(), nil
}

// checkCoverage fails when a component has no group or notes, or a group or
// note names one the catalog lacks, so the page cannot drift from it.
func checkCoverage(order []string) error {
	var grouped []string
	for _, g := range groups {
		grouped = append(grouped, g.members...)
	}
	for _, name := range order {
		if !slices.Contains(grouped, name) {
			return fmt.Errorf("%s is in no group", name)
		}
		if notes[name] == "" {
			return fmt.Errorf("%s has no notes", name)
		}
	}
	for _, name := range grouped {
		if !slices.Contains(order, name) {
			return fmt.Errorf("group member %s is not in the catalog", name)
		}
	}
	for name := range notes {
		if !slices.Contains(order, name) {
			return fmt.Errorf("notes for %s, which is not in the catalog", name)
		}
	}
	return nil
}

// leftOut returns the official components the catalog lacks, sorted, and the
// official release, from the golden.
func leftOut(path string, ours map[string]component) ([]string, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	var golden struct {
		ID         string                     `json:"id"`
		Components map[string]json.RawMessage `json:"components"`
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		return nil, "", err
	}
	var missing []string
	for name := range golden.Components {
		if _, ok := ours[name]; !ok {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	return missing, golden.ID, nil
}

// codeList formats a union such as "(A | B)" as "`A`, `B`".
func codeList(union string) string {
	names := strings.Split(strings.Trim(union, "()"), " | ")
	for i, n := range names {
		names[i] = "`" + n + "`"
	}
	return strings.Join(names, ", ")
}

func field(m *openuilang.Map, key string) *openuilang.Map {
	v, _ := m.Get(key)
	out, _ := v.(*openuilang.Map)
	if out == nil {
		log.Fatalf("the LibrarySpec has no object %q", key)
	}
	return out
}

func text(m *openuilang.Map, key string) string {
	v, _ := m.Get(key)
	s, ok := v.(openuilang.String)
	if !ok {
		log.Fatalf("the LibrarySpec has no string %q", key)
	}
	return string(s)
}
