package openui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	openuilang "github.com/Aniket-508/openui-go/openui-lang"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

// chartViews draws the charts. A Series is drawn by its chart.
var chartViews = map[string]renderer{
	"BarChart":           {view: renderCartesian, project: projectSeries},
	"HorizontalBarChart": {view: renderCartesian, project: projectSeries},
	"LineChart":          {view: renderCartesian, project: projectSeries},
	"Series":             {},
	"PieChart":           {view: renderPieChart, project: projectPie},
}

// projectSeries accepts a chart with string labels and series that hold
// one finite number or null per label, and at least one label.
func projectSeries(p *projector, e *element, _ string) bool {
	labels, _ := e.props.Get("labels")
	names, ok := labels.(openuilang.List)
	series := e.slot("series")
	valid := ok && len(names) > 0 && len(series) > 0 && len(names)*len(series) <= maxCells &&
		!slices.ContainsFunc(names, notString)
	for _, s := range series {
		if !valid {
			break
		}
		data, _ := s.props.Get("values")
		values, ok := data.(openuilang.List)
		valid = ok && len(values) == len(names) && !slices.ContainsFunc(values, func(v openuilang.Value) bool {
			_, ok := finite(v)
			return v != nil && !ok
		})
	}
	if !valid {
		p.reject(e, "Expected one finite number or null per "+e.kind+" label")
	}
	return valid
}

// projectPie accepts a pie with one finite, non-negative value per string
// label, and at least one label: a slice cannot be negative or missing.
func projectPie(p *projector, e *element, _ string) bool {
	labels, _ := e.props.Get("labels")
	values, _ := e.props.Get("values")
	names, ok := labels.(openuilang.List)
	shares, isList := values.(openuilang.List)
	valid := ok && isList && len(names) > 0 && len(names) == len(shares) && len(names) <= maxCells &&
		!slices.ContainsFunc(names, notString) &&
		!slices.ContainsFunc(shares, func(v openuilang.Value) bool {
			f, ok := finite(v)
			return !ok || f < 0
		})
	if !valid {
		p.reject(e, "Expected one non-negative number per PieChart label")
	}
	return valid
}

func notString(v openuilang.Value) bool {
	_, ok := v.(openuilang.String)
	return !ok
}

// paletteSteps are how far each series' grey lies from the text colour
// toward the page, strongest first and alternating dark and light, so
// that neighbors stay apart.
var paletteSteps = [...]float32{0, .6, .3, .8, .15}

// palette gives each series or slice a grey, as shadcn's neutral charts:
// the text colour mixed toward the page in Oklab, so that a chart stays
// monochrome and reads in any theme.
func palette(t *ui.Theme, n int) []ui.Color {
	colors := make([]ui.Color, n)
	for i := range colors {
		colors[i] = t.Text.MixOklab(t.Background, paletteSteps[i%len(paletteSteps)])
	}
	return colors
}

// A plot is a bar or line chart's data read from its props.
type plot struct {
	labels     []string
	names      []string
	values     [][]float64
	horizontal bool
	stacked    bool
	// line joins the values of each series with curve rather than
	// drawing bars.
	line  bool
	curve chart.Curve
}

// renderCartesian draws a bar or line chart: the series' legend above
// the plot, and the axis titles around it.
func renderCartesian(c *ui.Context, p Props) {
	t := c.Theme()
	d := plot{
		labels: p.Strings("labels"), horizontal: p.e.kind == "HorizontalBarChart",
		line: p.e.kind == "LineChart",
	}
	switch p.String("variant") {
	case "stacked":
		d.stacked = !d.line
	case "natural":
		// A monotone curve is smooth like recharts' natural spline but
		// never overshoots a value, which would misreport the data.
		d.curve = chart.CurveMonotone
	case "step":
		d.curve = chart.CurveStep
	}
	for _, series := range p.e.slot("series") {
		s := p.child(series)
		d.names = append(d.names, s.String("category"))
		d.values = append(d.values, s.Numbers("values"))
	}
	height := float32(p.Number("height"))
	if height == 0 {
		height = 200
	}
	height = min(800, max(80, height))
	colors := palette(t, len(d.names))
	p.place(ui.Column(c.Key(p.Key()))).FillWidth().Gap(t.Space(2)).Children(func() {
		ui.Row(c).Wrap().Gap(t.Space(3)).Children(func() {
			for i, name := range d.names {
				ui.Row(c).Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
					swatch(c, colors[i])
					ui.Text(c, name).FontSize(t.FontSize * .875).TextColor(t.TextMuted)
				})
			}
		})
		if y := p.String("yLabel"); y != "" {
			ui.Text(c, y).TextColor(t.TextMuted).FontSize(t.FontSize * .875)
		}
		d.draw(c, height, colors)
		if x := p.String("xLabel"); x != "" {
			ui.Text(c, x).TextColor(t.TextMuted).FontSize(t.FontSize * .875).TextAlign(ui.Center)
		}
	})
}

func swatch(c *ui.Context, color ui.Color) {
	t := c.Theme()
	ui.Box(c).Size(t.Space(2), t.Space(2)).Shrink(0).Radius(2).Background(color)
}

// extent is the value range the marks cover: each value, or each label's
// positive and negative totals when stacked. A missing value is NaN and
// covers nothing.
func (d *plot) extent() (lo, hi float64) {
	for i := range d.labels {
		var up, down float64
		for _, values := range d.values {
			v := values[i]
			switch {
			case math.IsNaN(v):
			case !d.stacked:
				lo, hi = min(lo, v), max(hi, v)
			case v < 0:
				down += v
			default:
				up += v
			}
		}
		lo, hi = min(lo, down), max(hi, up)
	}
	return lo, hi
}

// Include the zero baseline and use one scale for all series, as recharts
// does for bars and lines alike. Rescale very large or tiny domains before
// rounding ticks: even two finite endpoints can have an infinite
// difference, or a tick step that underflows to zero.
func (d *plot) scale(ticks int) (chart.Linear, float64) {
	lo, hi := d.extent()
	if lo == hi {
		hi = 1
	}
	unit := 1.0
	exp := 0
	if extent := max(-lo, hi); extent >= 1e6 || extent < .001 {
		exp = max(-323, int(math.Floor(math.Log10(extent))))
		unit = math.Pow10(exp)
	}
	scale := chart.NewLinear(lo/unit, hi/unit).Nice(ticks)
	if exp != 0 {
		suffix := "e" + strconv.Itoa(exp)
		scale.Format = func(v float64) string {
			if v == 0 {
				return "0"
			}
			return strconv.FormatFloat(v, 'g', 4, 64) + suffix
		}
	}
	return scale, unit
}

func (d *plot) draw(c *ui.Context, height float32, colors []ui.Color) {
	t := c.Theme()
	font := t.FontSize * .8
	count := 4
	if !d.horizontal {
		count = max(2, min(count, int(height/(font*3))))
	}
	scale, unit := d.scale(count)
	numbers := scale.Ticks(count)
	bands := chart.NewBand(d.labels...)
	if !d.line {
		bands = bands.Padding(.25, .125)
	}
	categories := bands.Ticks()
	axes := chart.Axes{Left: numbers, Bottom: categories}
	if d.horizontal {
		// The chart package's y axis runs up; the first group belongs on top.
		for i := range categories {
			categories[i].At = 1 - categories[i].At
		}
		axes.Left, axes.Bottom = categories, numbers
	}
	axes.Label = func(_ chart.Side, tick chart.Tick) {
		ui.Text(c, tick.Label).NoWrap().Shrink(0).FontSize(font).TextColor(t.TextMuted)
	}

	// Keep labels and grouped marks readable in a narrow host. A plot fits
	// the viewport until the ticks or marks need more room, then scrolls.
	widest := func(ticks []chart.Tick) float32 {
		var width float32
		for _, tick := range ticks {
			w, _ := c.MeasureText(0, ui.Span{Text: tick.Label, Size: font})
			width = max(width, w)
		}
		return width
	}
	left, bottom := widest(axes.Left), widest(axes.Bottom)
	group := t.Space(2)
	if !d.stacked && !d.line {
		group *= float32(len(colors))
	}
	minWidth := left + t.Space(3) + max(bottom+t.Space(2), group)*float32(len(categories))
	plotHeight := height
	var right float32
	if d.horizontal {
		right = bottom / 2
		minWidth = left + t.Space(3) + (bottom+t.Space(3))*float32(len(numbers))
		plotHeight = max(height, 3*font+max(2*font, group)*float32(len(categories)))
	}
	name := "Bar chart"
	if d.line {
		name = "Line chart"
	}
	// Percentages in the scroll direction resolve against unconstrained
	// content, not the viewport. Size the plot to the measured viewport.
	viewport := ui.ScrollBoth(c).FillWidth().Height(height)
	width := viewport.LayoutBounds().W
	if width == 0 {
		c.Invalidate()
	}
	viewport.Children(func() {
		chart.Plot(c, axes, func(area ui.Element) {
			for _, tick := range numbers {
				color := t.Border
				if tick.Value == 0 {
					color = t.TextMuted
				}
				if d.horizontal {
					chart.RuleX(c, tick.At, 1).Background(color)
				} else {
					chart.RuleY(c, tick.At, 1).Background(color)
				}
			}
			if d.line {
				d.lines(c, area, bands, scale, unit, colors)
			} else {
				d.bars(c, bands, scale, unit, colors)
			}
		}).Width(max(width, minWidth)).Height(plotHeight).Shrink(0).Gap(t.Space(1.5)).
			Padding(font, right, t.Space(1), 0).Role(ui.RoleGroup).Label(name)
	})
}

// bars draws one bar per value: side by side in a label's band when
// grouped, one on another across the band when stacked.
func (d *plot) bars(c *ui.Context, bands chart.Band, scale chart.Linear, unit float64, colors []ui.Color) {
	step := bands.Width()
	if !d.stacked {
		step /= float32(len(colors))
	}
	for i, label := range d.labels {
		var up, down float64
		for j, values := range d.values {
			v := values[i]
			if math.IsNaN(v) {
				continue
			}
			start := bands.Band(i).Lo
			base := 0.0
			switch {
			case !d.stacked:
				start += float32(j) * step
			case v < 0:
				base, down = down, down+v
			default:
				base, up = up, up+v
			}
			x := chart.Span{Lo: start + .04*step, Hi: start + .96*step}
			y := scale.Span(base/unit, (base+v)/unit)
			if d.horizontal {
				x, y = y, chart.Span{Lo: 1 - x.Hi, Hi: 1 - x.Lo}
			}
			text := fmt.Sprintf("%s, %s: %g", d.names[j], label, v)
			chart.Rect(c, x, y).Background(colors[j]).Radius(2).Role(ui.RoleImage).Label(text).Tooltip(text)
		}
	}
}

// lines draws each series as a line through its values at the middles of
// the labels' bands, broken where a value is missing, with a dot on each
// value so that one between two gaps still shows. The pointer and the
// arrow keys choose a label, whose values show in a card by its rule.
func (d *plot) lines(c *ui.Context, area ui.Element, bands chart.Band, scale chart.Linear, unit float64, colors []ui.Color) {
	t := c.Theme()
	xs := make([]float32, len(d.labels))
	for i := range xs {
		xs[i] = bands.At(i)
	}
	ys := make([][]float32, len(d.values))
	for j, values := range d.values {
		ys[j] = make([]float32, len(values))
		for i, v := range values {
			ys[j][i] = float32(math.NaN())
			if !math.IsNaN(v) {
				ys[j][i] = scale.At(v / unit)
			}
		}
	}
	reading := func(j, i int) string {
		return d.names[j] + " " + strconv.FormatFloat(d.values[j][i], 'g', -1, 64)
	}
	describe := func(i int) string {
		parts := make([]string, 0, len(d.values))
		for j := range d.values {
			if !math.IsNaN(d.values[j][i]) {
				parts = append(parts, reading(j, i))
			}
		}
		return d.labels[i] + ": " + strings.Join(parts, ", ")
	}
	selected := ui.Local(area, "selected", func() int { return -1 })
	chart.Select(c, area, selected, xs, describe)
	chosen := *selected
	if chosen >= 0 {
		chart.RuleX(c, xs[chosen], 1).Background(t.TextMuted)
	}
	curve := d.curve
	chart.Rect(c, chart.Span{Hi: 1}, chart.Span{Hi: 1}).Draw(func(painter *ui.Painter, r ui.Rect) {
		for j := range ys {
			painter.StrokePath(chart.Line(r, xs, ys[j], curve), 2, colors[j])
		}
	})
	for j, values := range d.values {
		for i, v := range values {
			if math.IsNaN(v) {
				continue
			}
			size := t.Space(1.5)
			if i == chosen {
				size = t.Space(2.5)
			}
			chart.Point(c, xs[i], ys[j][i], size, size).Radius(size / 2).Background(colors[j]).
				Role(ui.RoleImage).Label(fmt.Sprintf("%s, %s: %g", d.names[j], d.labels[i], v))
		}
	}
	if chosen < 0 {
		return
	}
	// The card opens away from the nearer edge so that it stays inside.
	side := ui.Start
	if xs[chosen] > .5 {
		side = ui.End
	}
	chart.Anchor(c, xs[chosen], 1, side, ui.Start, func() {
		card := ui.Column(c).Gap(t.Space(1)).Padding(t.Space(1.5), t.Space(2)).Margin(0, t.Space(2)).
			Radius(t.Radius).Background(t.Background).Border(1, t.Border).Shadow(0, 4, 6, 0, shade(t, .07))
		card.Children(func() {
			ui.Text(c, d.labels[chosen]).NoWrap().FontSize(t.FontSize * .875).FontWeight(600)
			for j, values := range d.values {
				if math.IsNaN(values[chosen]) {
					continue
				}
				ui.Row(c).Gap(t.Space(1.5)).AlignItems(ui.Center).Children(func() {
					swatch(c, colors[j])
					ui.Text(c, reading(j, chosen)).NoWrap().FontSize(t.FontSize * .875)
				})
			}
		})
	})
}

// renderPieChart draws the slices clockwise from twelve o'clock, or across
// the top half from nine to three o'clock when semicircular, beside a
// legend of each label's value and share. The slice or legend row under
// the pointer stands out.
func renderPieChart(c *ui.Context, p Props) {
	t := c.Theme()
	labels, values, printed := p.Strings("labels"), p.Numbers("values"), p.Strings("values")
	colors := palette(t, len(values))
	semi := p.String("appearance") == "semiCircular"
	outer := t.Space(22)
	var inner float32
	if p.String("variant") == "donut" {
		inner = outer * .6
	}
	var total float64
	positive := 0
	for _, v := range values {
		total += v
		if v > 0 {
			positive++
		}
	}
	pad := 0.0
	if positive > 1 {
		pad = .02
	}
	turn := chart.Slice{End: 2 * math.Pi}
	pie := chart.Pie(values, pad)
	if semi {
		turn = chart.Slice{Start: 1.5 * math.Pi, End: 2.5 * math.Pi}
		for i, s := range pie {
			pie[i] = chart.Slice{Start: turn.Start + s.Start/2, End: turn.Start + s.End/2, Pad: s.Pad / 2}
		}
	}
	summary := make([]string, len(labels))
	for i := range labels {
		summary[i] = labels[i] + ": " + printed[i]
	}
	height := 2 * outer
	if semi {
		height = outer
	}
	p.place(ui.Row(c.Key(p.Key()))).FillWidth().Wrap().AlignItems(ui.Center).Gap(t.Space(6)).Children(func() {
		ring := ui.Box(c).Size(2*outer, height).Shrink(0).Role(ui.RoleImage).Label(strings.Join(summary, ", "))
		hover := -1
		if x, y, over := ring.PointerPosition(); over {
			hover = sliceAt(pie, x-outer, y-outer, inner, outer)
		}
		ui.Column(c).Grow(1).Shrink(1).MinWidth(t.Space(40)).Gap(t.Space(.5)).Children(func() {
			for i, label := range labels {
				row := ui.Row(c).FillWidth().Gap(t.Space(2)).AlignItems(ui.Center).
					Padding(t.Space(1), t.Space(2)).Radius(t.Radius)
				if row.Hovered() {
					hover = i
				}
				if i == hover {
					row.Background(muted(t))
				}
				row.Children(func() {
					swatch(c, colors[i])
					ui.Text(c, label).Grow(1).Shrink(1).MinWidth(0)
					ui.Text(c, printed[i]).NoWrap().FontWeight(500)
					if total > 0 {
						share := strconv.FormatFloat(values[i]/total*100, 'g', 3, 64) + "%"
						ui.Text(c, share).NoWrap().TextColor(t.TextMuted).FontSize(t.FontSize * .875)
					}
				})
			}
		})
		if hover >= 0 {
			ring.Tooltip(summary[hover])
		}
		ring.Draw(func(painter *ui.Painter, r ui.Rect) {
			cx, cy := r.X+outer, r.Y+outer
			if total == 0 {
				// Nothing to divide: show where the pie would be.
				painter.FillPath(chart.Sector(cx, cy, inner, outer-t.Space(1), turn), muted(t))
				return
			}
			for i, s := range pie {
				radius := outer - t.Space(1)
				if i == hover {
					radius = outer
				}
				painter.FillPath(chart.Sector(cx, cy, inner, radius, s), colors[i])
			}
		})
	})
}

// sliceAt returns the slice under the point (x, y) from the pie's center,
// or -1. Unlike chart.SliceAt, it finds slices past a full turn, as those
// of a semicircle's right half are.
func sliceAt(pie []chart.Slice, x, y, inner, outer float32) int {
	if r := float32(math.Hypot(float64(x), float64(y))); r < inner || r > outer {
		return -1
	}
	a := math.Atan2(float64(x), -float64(y))
	for i, s := range pie {
		if a >= s.Start && a < s.End || a+2*math.Pi >= s.Start && a+2*math.Pi < s.End {
			return i
		}
	}
	return -1
}
