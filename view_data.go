package openui

import (
	"slices"
	"strconv"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// dataViews draws tables, tags, lists and follow-ups. A ListBlock draws its
// ListItems, a FollowUpBlock its FollowUpItems.
var dataViews = map[string]renderer{
	"Table":         {view: renderTable, project: projectTable},
	"Col":           {},
	"TagBlock":      {view: renderTagBlock, project: projectTags},
	"Tag":           {view: renderTag},
	"ListBlock":     {view: renderListBlock},
	"ListItem":      {project: projectListItem},
	"FollowUpBlock": {view: renderFollowUpBlock},
	"FollowUpItem":  {},
}

// projectTable accepts a table whose columns all hold one cell per row, and
// at least one row.
func projectTable(p *projector, e *element, _ string) bool {
	cols := e.slot("columns")
	rows := -1
	valid := len(cols) > 0
	for _, col := range cols {
		data, _ := col.props.Get("data")
		items, ok := data.(openuilang.List)
		if !ok || rows >= 0 && len(items) != rows || slices.ContainsFunc(items, invalidCell) {
			valid = false
			break
		}
		rows = len(items)
	}
	if !valid || rows == 0 || rows > maxCells/len(cols) {
		p.reject(e, "Expected non-empty, equal-length Table columns with at most 4096 cells")
		return false
	}
	return p.expand(rows * len(cols))
}

// invalidCell reports a cell that is neither a string, a finite number, a
// boolean nor a component such as a Tag or a Button.
func invalidCell(v openuilang.Value) bool {
	switch v := v.(type) {
	case openuilang.String, openuilang.Bool, *openuilang.Element:
		return false
	default:
		_, ok := finite(v)
		return !ok
	}
}

func renderTable(c *ui.Context, p Props) {
	t := c.Theme()
	cols := p.e.slot("columns")
	columns := make([]ui.TableColumn, len(cols))
	cells := make([]openuilang.List, len(cols))
	for i, col := range cols {
		props := p.child(col)
		columns[i] = ui.TableColumn{ID: col.key, Title: props.String("label"), MinWidth: t.Space(22)}
		if props.String("type") == "number" {
			columns[i].Align = ui.End
		}
		cells[i] = props.Value("data").(openuilang.List)
	}
	rows := len(cells[0])
	// A nil ListState lets MyGo retain the column layout and scroll offsets
	// under the table key. Only visible cells need to be materialized.
	height := t.Space(8) * float32(1+min(rows, 8))
	p.place(ui.Table(c.Key(p.Key()), nil, columns, rows, func(row, col int) {
		if parts := cols[col].slot("data"); row < len(parts) && parts[row] != nil {
			p.s.render(c, parts[row])
			return
		}
		ui.Text(c, display(cells[col][row])).SingleLine()
	})).FillWidth().Height(height+2).Radius(t.Radius).Border(1, t.Border)
}

func projectTags(p *projector, e *element, _ string) bool {
	items, _ := (Props{e: e}).Value("tags").(openuilang.List)
	return p.expand(len(items))
}

func renderTagBlock(c *ui.Context, p Props) {
	size := p.String("size")
	items, _ := p.Value("tags").(openuilang.List)
	p.place(ui.Row(c.Key(p.Key()))).Wrap().Gap(c.Theme().Space(1.5)).FillWidth().Children(func() {
		for _, label := range items {
			tag(c, text(label), size, "neutral")
		}
	})
}

func renderTag(c *ui.Context, p Props) {
	p.place(tag(c.Key(p.Key()), p.String("text"), p.String("size"), p.String("variant")))
}

// tag draws shadcn's Badge: outlined for a neutral tag, on the muted fill in
// its status colour for the others, which the package's Theme keeps grey,
// and solid in the danger colour for danger. It keeps its text on one line
// and ends it with an ellipsis rather than stretch a table cell.
func tag(c *ui.Context, label, size, variant string) ui.Element {
	t := c.Theme()
	background, ink, border := muted(t), t.Text, muted(t)
	switch variant {
	case "neutral":
		background, border = ui.Transparent, t.Border
	case "success":
		ink = t.Success
	case "warning":
		ink = t.Warning
	case "danger":
		background, ink, border = t.Danger, onDanger(t), t.Danger
	}
	// Every variant has a border, in its fill's colour where none shows,
	// so that all of them are as tall.
	font, padY, padX := t.FontSize*.8125, t.Space(.5), t.Space(2)
	switch size {
	case "sm":
		font, padY, padX = t.FontSize*.75, t.Space(.25), t.Space(1.5)
	case "lg":
		font, padY, padX = t.FontSize*.875, t.Space(1), t.Space(3)
	}
	return ui.Row(c).AlignSelf(ui.Start).MinWidth(0).Shrink(1).Padding(padY, padX).Radius(t.Radius).
		Background(background).Border(1, border).Children(func() {
		ui.Text(c, label).SingleLine().FontSize(font).FontWeight(500).TextColor(ink)
	})
}

// projectListItem records an item with an action as a control: pressing it
// acts as a button labelled with the item's title.
func projectListItem(p *projector, e *element, form string) bool {
	action, _ := e.props.Get("action")
	plan, _ := action.(*openuilang.Plan)
	// As for a button, only a Plan acts.
	if plan == nil || plan.Len() == 0 {
		return true
	}
	title, _ := e.props.Get("title")
	p.controls[e.key] = &control{key: e.key, kind: e.kind, form: form, label: text(title), plan: plan}
	return true
}

// renderListBlock draws a list with a number or a thumbnail before each
// item. As upstream, the markers are smaller when no item has a subtitle,
// so that a list of single lines stays compact.
func renderListBlock(c *ui.Context, p Props) {
	t := c.Theme()
	items := p.e.slot("items")
	l := list{
		images: p.String("variant") == "image",
		small:  p.String("size") == "small",
		tall: slices.ContainsFunc(items, func(item *element) bool {
			return p.child(item).String("subtitle") != ""
		}),
	}
	gap := t.Space(1)
	if l.small {
		gap = t.Space(.5)
	}
	p.place(ui.Column(c.Key(p.Key()))).FillWidth().Gap(gap).Role(ui.RoleList).Children(func() {
		for i, item := range items {
			l.item(c, p.child(item), i)
		}
	})
}

// A list is how a ListBlock draws its items.
type list struct{ images, small, tall bool }

// item draws one item. An item with an action is a button the width of the
// list showing its actionLabel and a chevron; it acts once the response is
// ready.
func (l list) item(c *ui.Context, p Props, i int) {
	t := c.Theme()
	s := p.s
	title, subtitle := p.String("title"), p.String("subtitle")
	font := t.FontSize
	if l.small {
		font *= .875
	}
	content := func() {
		l.marker(c, p, i)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(t.Space(.5)).Children(func() {
			ui.Text(c, title).FontSize(font).FontWeight(500)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(font).TextColor(t.TextMuted)
			}
		})
	}
	align := ui.Center
	if l.tall {
		align = ui.Start
	}
	p.place(ui.Column(c.Key(p.Key()))).FillWidth().Role(ui.RoleListItem).Children(func() {
		b := s.controls[p.Key()]
		if b == nil || b.plan == nil {
			ui.Row(c).FillWidth().Gap(t.Space(3)).AlignItems(align).Padding(t.Space(2)).Children(content)
			return
		}
		enabled := s.phase == Ready
		row := ui.ButtonBase(c).FillWidth().Justify(ui.Start).Gap(t.Space(3)).AlignItems(align).
			Padding(t.Space(2)).Radius(t.Radius).Label(title).Description(subtitle).Disabled(!enabled)
		if enabled && row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		row.Children(func() {
			content()
			ui.Row(c).Shrink(0).Gap(t.Space(1)).AlignSelf(ui.Center).Children(func() {
				if label := p.String("actionLabel"); label != "" {
					ui.Text(c, label).NoWrap().FontSize(t.FontSize * .875).TextColor(t.TextMuted)
				}
				chevron(c, t.TextMuted)
			})
		})
		if enabled && row.Clicked() {
			s.press(p.Key())
			c.Invalidate()
		}
	})
}

// marker draws an item's number or its image. An image from anywhere but
// the web, or none, shows as an empty frame named by its alt text.
func (l list) marker(c *ui.Context, p Props, i int) {
	t := c.Theme()
	side := t.Space(6)
	if l.tall {
		side = t.Space(10)
	}
	if l.small {
		side *= .8
	}
	if !l.images {
		ui.Row(c).Size(side, side).Shrink(0).Justify(ui.Center).AlignItems(ui.Center).
			Radius(t.Radius).Background(muted(t)).Children(func() {
			ui.Text(c, strconv.Itoa(i+1)).FontSize(t.FontSize * .875).FontWeight(500).TextColor(t.Text)
		})
		return
	}
	image, _ := p.Value("image").(*openuilang.Map)
	var src, alt openuilang.Value
	if image != nil {
		src, _ = image.Get("src")
		alt, _ = image.Get("alt")
	}
	var frame ui.Element
	if url := text(src); p.s.allowImage(url) && safeURL(url) {
		frame = netimage.Image(c, url, netimage.Options{MaxSide: int(3 * side), Placeholder: muted(t)})
	} else {
		frame = ui.Box(c).Background(muted(t))
	}
	frame.Size(side, side).Shrink(0).Radius(t.Radius).Clip().Role(ui.RoleImage).Label(text(alt))
}

// renderFollowUpBlock draws suggestions for the user's next message under a
// heading, as upstream does. Pressing one sends its text to the assistant.
func renderFollowUpBlock(c *ui.Context, p Props) {
	t := c.Theme()
	s := p.s
	p.place(ui.Column(c.Key(p.Key()))).FillWidth().Children(func() {
		ui.Text(c, "Related queries").FontSize(t.FontSize*.875).TextColor(t.TextMuted).Padding(t.Space(2), 0)
		ui.Divider(c)
		ui.Column(c).FillWidth().MarginTop(t.Space(1)).Children(func() {
			for i, item := range p.e.slot("items") {
				if i > 0 {
					ui.Divider(c)
				}
				s.followUpItem(c, p.child(item))
			}
		})
	})
}

func (s *Session) followUpItem(c *ui.Context, p Props) {
	t := c.Theme()
	label := p.String("text")
	enabled := s.phase == Ready && label != ""
	row := p.place(ui.ButtonBase(c.Key(p.Key()))).FillWidth().Justify(ui.SpaceBetween).Gap(t.Space(2)).
		Padding(t.Space(2), t.Space(1)).Radius(t.Radius).Label(label).Disabled(!enabled)
	if enabled && row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Text(c, label).Grow(1).Shrink(1).MinWidth(0)
		chevron(c, t.TextMuted)
	})
	if enabled && row.Clicked() {
		s.followUp(label)
		c.Invalidate()
	}
}

// followUp sends a suggestion as the user's next message: the default
// action, which upstream's FollowUpItem triggers with its text.
func (s *Session) followUp(message string) {
	if s.rendering {
		s.interactions = append(s.interactions, func() { s.followUp(message) })
		return
	}
	if s.phase != Ready {
		return
	}
	s.actionIssue = nil
	s.apply(s.runtime.Act(message, "", nil))
	s.refresh()
}

// chevron draws the arrow that marks a row the user can press.
func chevron(c *ui.Context, color ui.Color) {
	t := c.Theme()
	ui.Box(c).Size(t.Space(2.5), t.Space(2.5)).Shrink(0).Draw(func(painter *ui.Painter, r ui.Rect) {
		var arrow ui.Path
		arrow.MoveTo(r.X+r.W*.3, r.Y).LineTo(r.X+r.W*.7, r.Y+r.H/2).LineTo(r.X+r.W*.3, r.Y+r.H)
		painter.StrokePath(&arrow, 1.5, color)
	})
}
