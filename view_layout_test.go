package openui_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

const accordion = `root = Stack([intro, faq])
intro = TextContent("FAQ")
faq = Accordion([returns, shipping])
returns = AccordionItem("returns", "Returns", [TextContent("Thirty days to return.")])
shipping = AccordionItem("shipping", "Shipping", [TextContent("Ships in two days.")])`

func expanded(t *testing.T, tt *ui.Tester, name string) bool {
	t.Helper()
	info, ok := tt.AccessByRole(ui.RoleDisclosure, name)
	if !ok {
		t.Fatalf("no section %q: %+v", name, tt.AccessAll())
	}
	return info.Expanded
}

func TestAccordionKeepsOpenSectionAcrossReparses(t *testing.T) {
	s, tt := render(t, accordion)
	if !expanded(t, tt, "Returns") || expanded(t, tt, "Shipping") || !tt.HasText("Thirty days") {
		t.Fatalf("the first section should start open: %q", tt.Texts())
	}
	if err := tt.Click("Shipping"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if expanded(t, tt, "Returns") || !expanded(t, tt, "Shipping") || !tt.HasText("Ships in two days") {
		t.Fatalf("one section at a time: %q", tt.Texts())
	}
	// An edit of a sibling, and a section streaming in before the open one,
	// keep the user's choice.
	edited := strings.Replace(accordion, `"FAQ"`, `"Questions"`, 1)
	edited = strings.Replace(edited, "[returns, shipping]", "[warranty, returns, shipping]", 1) +
		"\nwarranty = AccordionItem(\"warranty\", \"Warranty\", [TextContent(\"One year.\")])"
	if !s.Update(edited) {
		t.Fatal(s.Diagnostics())
	}
	tt.Frame()
	if !tt.HasText("Questions") || !expanded(t, tt, "Shipping") || expanded(t, tt, "Warranty") {
		t.Fatalf("lost the open section: %q", tt.Texts())
	}
	if err := tt.Click("Shipping"); err != nil {
		t.Fatal(err)
	}
	s.Update(accordion)
	tt.Frame()
	if expanded(t, tt, "Returns") || expanded(t, tt, "Shipping") {
		t.Fatal("closing every section should stick")
	}
}

func TestAccordionStreamsWithFirstSectionOpen(t *testing.T) {
	s := openui.NewSession()
	id := s.Begin()
	tt := ui.NewTester(s.Render, 460, 640)
	cut := strings.Index(accordion, "shipping = ")
	if cut < 0 {
		t.Fatal("no shipping statement")
	}
	s.Push(id, accordion[:cut])
	tt.Frame()
	if !expanded(t, tt, "Returns") {
		t.Fatal("first section closed mid-stream")
	}
	s.Push(id, accordion[cut:])
	s.Finish(id)
	tt.Frame()
	if !expanded(t, tt, "Returns") || expanded(t, tt, "Shipping") {
		t.Fatalf("finish moved the open section: %+v", tt.AccessAll())
	}
}

func TestStepsNumberEachStep(t *testing.T) {
	_, tt := render(t, `root = Steps([StepsItem("Install", "Run **go get**."), StepsItem("Build", "Then build.")])`)
	roles := make(map[ui.Role]int)
	for _, a := range tt.AccessAll() {
		roles[a.Role]++
	}
	for _, text := range []string{"1", "2", "Install", "Run go get.", "Build", "Then build."} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q in %q", text, tt.Texts())
		}
	}
	if roles[ui.RoleList] != 1 || roles[ui.RoleListItem] != 2 {
		t.Fatalf("%d lists of %d items", roles[ui.RoleList], roles[ui.RoleListItem])
	}
}

func TestSeparatorOrientationAndDecoration(t *testing.T) {
	_, tt := render(t, `root = Stack([TextContent("a"), Separator(), Stack([TextContent("b"), Separator("vertical", true), TextContent("c")], "row")])`)
	var separators []ui.AccessInfo
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleSeparator {
			separators = append(separators, a)
		}
	}
	if len(separators) != 1 || separators[0].Bounds.H != 1 || separators[0].Bounds.W < 100 {
		t.Fatalf("want one full-width horizontal separator, the decorative one hidden: %+v", separators)
	}
}
