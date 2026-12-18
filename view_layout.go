package openui

import (
	"slices"
	"strconv"

	"github.com/egoist/mygo/ui"
)

// layoutViews draws the containers, their panels and the separators.
var layoutViews = map[string]renderer{
	"Stack":         {view: renderStack},
	"Card":          {view: renderCard},
	"Tabs":          {view: renderTabs},
	"TabItem":       {view: renderTabItem},
	"Accordion":     {view: renderAccordion},
	"AccordionItem": {},
	"Steps":         {view: renderSteps},
	"StepsItem":     {},
	"Separator":     {view: renderSeparator},
}

func renderStack(c *ui.Context, p Props) {
	flex(c, p, p.place(ui.Column(c.Key(p.Key())).MinWidth(0).Shrink(1)))
}

// renderCard frames a flex layout as its variant says.
func renderCard(c *ui.Context, p Props) {
	box := p.place(ui.Column(c.Key(p.Key())).MinWidth(0).Shrink(1))
	flex(c, p, surface(c.Theme(), box, p.String("variant")))
}

// surface frames box as a Card variant: card is raised on the page, as
// shadcn's Card with its hairline border and shadow-sm, sunk is recessed
// into it on the muted fill, clear has no frame. Card, MarkDownRenderer and
// SwitchGroup share it, as upstream's variants look alike.
func surface(t *ui.Theme, box ui.Element, variant string) ui.Element {
	switch variant {
	case "card":
		box.Padding(t.Space(5)).Radius(radiusXL(t)).Background(t.Background).Border(1, t.Border).
			Shadow(0, 1, 3, 0, shade(t, .06))
	case "sunk":
		box.Padding(t.Space(4)).Radius(radiusXL(t)).Background(muted(t).Alpha(.5))
	}
	return box
}

// gaps are the flex gaps in theme spacing units, upstream's 4 to 40 pixels.
var gaps = map[string]float32{"none": 0, "xs": 1, "s": 1.5, "m": 3, "l": 5, "xl": 7, "2xl": 10}

// flex lays out the children slot by the shared direction, gap, align,
// justify and wrap params of Stack and Card.
func flex(c *ui.Context, p Props, box ui.Element) {
	t := c.Theme()
	if p.String("direction") == "row" {
		box.Row()
	}
	wrap := p.Bool("wrap")
	if wrap {
		box.Wrap()
	}
	box.Gap(t.Space(gaps[p.String("gap")]))
	switch p.String("align") {
	case "start":
		box.AlignItems(ui.Start)
	case "center":
		box.AlignItems(ui.Center)
	case "end":
		box.AlignItems(ui.End)
	case "baseline":
		box.AlignItems(ui.Baseline)
	default:
		box.AlignItems(ui.Stretch)
	}
	switch p.String("justify") {
	case "center":
		box.Justify(ui.Center)
	case "end":
		box.Justify(ui.End)
	case "between":
		// Upstream keeps wrapped rows left-aligned rather than spreading
		// the last row's items across uneven gutters.
		if !wrap {
			box.Justify(ui.SpaceBetween)
		}
	case "around":
		box.Justify(ui.SpaceAround)
	case "evenly":
		box.Justify(ui.SpaceEvenly)
	}
	box.Children(func() { p.Children("children") })
}

// renderTabs shows the selected panel. The selection is kept by tab value,
// so it survives re-parses and a tab streaming in before it.
func renderTabs(c *ui.Context, p Props) {
	tabs := p.e.slot("items")
	if len(tabs) == 0 {
		return
	}
	s := p.s
	selected, found := s.tabs[p.Key()]
	index := 0
	labels := make([]string, len(tabs))
	for i, tab := range tabs {
		item := p.child(tab)
		labels[i] = item.String("trigger")
		if found && item.String("value") == selected {
			index = i
		}
	}
	t := c.Theme()
	p.place(ui.Column(c.Key(p.Key()))).Gap(t.Space(3)).FillWidth().Children(func() {
		ui.ScrollHorizontal(c).Children(func() { tabList(c, s, &index, labels, tabs) })
		page := p.child(tabs[index])
		if value := page.String("value"); !found || selected != value {
			s.tabs[p.Key()] = value
		}
		s.render(c, tabs[index])
	})
}

// tabList draws shadcn's TabsList: the tabs on a muted track 36 DIPs tall,
// the chosen one raised on the page's colour. Each tab is the box of its
// TabItem.
func tabList(c *ui.Context, s *Session, index *int, labels []string, items []*element) {
	t := c.Theme()
	inset := t.Space(.75)
	tabs := ui.TabsBase(c, index, len(labels))
	tabs.List.AlignSelf(ui.Start).Height(t.Space(9)).Padding(inset).Radius(radiusLG(t)).Background(muted(t)).Children(func() {
		for i, label := range labels {
			tab := s.place(items[i].key, tabs.Tab(i).FillHeight().Padding(0, t.Space(3)).Radius(t.Radius-2).
				AlignItems(ui.Center).Justify(ui.Center))
			ink := t.TextMuted
			switch {
			case i == *index:
				tab.Background(t.Background).Shadow(0, 1, 2, 0, shade(t, .05))
				ink = t.Text
			case tab.Hovered():
				ink = t.Text
			}
			tab.Children(func() { ui.Text(c, label).NoWrap().FontWeight(500).TextColor(ink) })
		}
	})
}

func renderTabItem(c *ui.Context, p Props) {
	panel := ui.Column(c.Key(p.Key())).Gap(c.Theme().Space(3)).Role(ui.RoleTabPanel).Label(p.String("trigger"))
	panel.Children(func() { p.Children("content") })
}

// renderAccordion shows one section open at a time, the first until the
// user picks another or closes it. The choice is kept by section value
// under the accordion's key, "" when all are closed, so it survives
// re-parses and edits of the program; a value no section has any more
// opens the first again.
func renderAccordion(c *ui.Context, p Props) {
	items := p.e.slot("items")
	if len(items) == 0 {
		return
	}
	s := p.s
	chosen, found := s.tabs[p.Key()]
	open := 0
	switch {
	case found && chosen == "":
		open = -1
	case found:
		open = max(0, slices.IndexFunc(items, func(item *element) bool { return p.child(item).String("value") == chosen }))
	}
	p.place(ui.Accordion(c.Key(p.Key()), func() {
		for i, item := range items {
			section := p.child(item)
			expanded := i == open
			toggled := section.place(ui.AccordionItem(c.Key(item.key), section.String("trigger"), &expanded, func() {
				ui.Column(c).Gap(c.Theme().Space(3)).FillWidth().Children(func() { section.Children("content") })
			})).Changed()
			if toggled {
				s.tabs[p.Key()] = ""
				if expanded {
					s.tabs[p.Key()] = section.String("value")
				}
				c.Invalidate()
			}
		}
	})).FillWidth()
}

// renderSteps numbers the steps down a line that joins their markers, as
// upstream does. Details are Markdown, as upstream renders them.
func renderSteps(c *ui.Context, p Props) {
	items := p.e.slot("items")
	if len(items) == 0 {
		return
	}
	t := c.Theme()
	marker := t.Space(6)
	p.place(ui.Column(c.Key(p.Key()))).FillWidth().Role(ui.RoleList).Children(func() {
		for i, item := range items {
			step := p.child(item)
			last := i == len(items)-1
			step.place(ui.Row(c.Key(item.key))).Gap(t.Space(3)).FillWidth().AlignItems(ui.Stretch).Role(ui.RoleListItem).Children(func() {
				ui.Column(c).AlignItems(ui.Center).Shrink(0).AccessHidden(true).Children(func() {
					ui.Box(c).Size(marker, marker).Radius(marker / 2).Background(muted(t)).
						AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Text(c, strconv.Itoa(i+1)).FontSize(t.FontSize * .85).FontWeight(500).TextColor(t.Text)
					})
					if !last {
						ui.Box(c).Width(1).Grow(1).MinHeight(t.Space(2)).Background(t.Border)
					}
				})
				content := ui.Column(c).Gap(t.Space(1)).Grow(1).Shrink(1).MinWidth(0).PaddingTop(t.Space(.5))
				if !last {
					content.PaddingBottom(t.Space(5))
				}
				content.Children(func() {
					ui.Text(c, step.String("title")).FontWeight(600).MinWidth(0)
					p.s.prose(c, content, step.String("details"), t.FontSize*.875, t.TextMuted)
				})
			})
		}
	})
}

// renderSeparator draws a hairline across a column, or down a row when
// vertical. As Radix's, it is a separator of its orientation to assistive
// technology unless decorative, which hides it.
func renderSeparator(c *ui.Context, p Props) {
	t := c.Theme()
	line := p.place(ui.Box(c.Key(p.Key()))).Background(t.Border).Shrink(0).AlignSelf(ui.Stretch)
	orientation := ui.Horizontal
	if p.String("orientation") == "vertical" {
		orientation = ui.Vertical
		line.Width(1).MinHeight(t.Space(4))
	} else {
		line.Height(1)
	}
	if p.Bool("decorative") {
		line.AccessHidden(true)
	} else {
		line.Role(ui.RoleSeparator).Orientation(orientation)
	}
}
