package openui

import (
	"fmt"
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

func renderBarChart(c *ui.Context, e *element) {
	if len(e.Children) == 0 || len(e.Labels) == 0 {
		return
	}
	t := c.Theme()
	height := float32(e.Height)
	if height == 0 {
		height = 200
	}
	height = min(800, max(80, height))
	colors := make([]ui.Color, len(e.Children))
	colors[0] = t.Accent
	for i := 1; i < len(colors); i++ {
		colors[i] = ui.Oklch(.66, .16, 45+137.5*float32(i-1))
	}
	ui.Column(c.Key(e.Key)).FillWidth().Gap(t.Space(2)).Children(func() {
		ui.Row(c).Wrap().Gap(t.Space(3)).Children(func() {
			for i, series := range e.Children {
				ui.Row(c.Key(series.Key)).Gap(t.Space(1.5)).Children(func() {
					ui.Box(c).Size(t.Space(2.5), t.Space(2.5)).Radius(2).Background(colors[i])
					ui.Text(c, series.Category).FontWeight(500)
				})
			}
		})
		if e.YLabel != "" {
			ui.Text(c, e.YLabel).TextColor(t.TextMuted).FontSize(t.FontSize * .875)
		}
		renderPlot(c, e, height, colors)
		if e.XLabel != "" {
			ui.Text(c, e.XLabel).TextColor(t.TextMuted).FontSize(t.FontSize * .875).TextAlign(ui.Center)
		}
	})
}

// Include the zero baseline and use one scale for all series. Rescale very
// large or tiny domains before rounding ticks: even two finite endpoints
// can have an infinite difference, or a tick step that underflows to zero.
func barScale(e *element, ticks int) (chart.Linear, float64) {
	var lo, hi float64
	for _, series := range e.Children {
		for _, v := range series.Values[:min(len(series.Values), len(e.Labels))] {
			lo, hi = min(lo, v), max(hi, v)
		}
	}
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

func renderPlot(c *ui.Context, e *element, height float32, colors []ui.Color) {
	t := c.Theme()
	horizontal := e.Variant == "horizontal"
	font := t.FontSize * .8
	count := 4
	if !horizontal {
		count = max(2, min(count, int(height/(font*3))))
	}
	scale, unit := barScale(e, count)
	numbers := scale.Ticks(count)
	bands := chart.NewBand(e.Labels...).Padding(.25, .125)
	categories := bands.Ticks()
	axes := chart.Axes{Left: numbers, Bottom: categories}
	if horizontal {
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
	// the viewport until the ticks or bars need more room, then scrolls.
	widest := func(ticks []chart.Tick) float32 {
		var width float32
		for _, tick := range ticks {
			w, _ := c.MeasureText(0, ui.Span{Text: tick.Label, Size: font})
			width = max(width, w)
		}
		return width
	}
	left, bottom := widest(axes.Left), widest(axes.Bottom)
	group := float32(len(colors)) * t.Space(2)
	minWidth := left + t.Space(3) + max(bottom+t.Space(2), group)*float32(len(categories))
	plotHeight := height
	var right float32
	if horizontal {
		right = bottom / 2
		minWidth = left + t.Space(3) + (bottom+t.Space(3))*float32(len(numbers))
		plotHeight = max(height, 3*font+max(2*font, group)*float32(len(categories)))
	}
	// Percentages in the scroll direction resolve against unconstrained
	// content, not the viewport. Size the plot to the measured viewport.
	viewport := ui.ScrollBoth(c).FillWidth().Height(height)
	width := viewport.LayoutBounds().W
	if width == 0 {
		c.Invalidate()
	}
	viewport.Children(func() {
		chart.Plot(c, axes, func(ui.Element) {
			for _, tick := range numbers {
				color := t.Border
				if tick.Value == 0 {
					color = t.TextMuted
				}
				if horizontal {
					chart.RuleX(c, tick.At, 1).Background(color)
				} else {
					chart.RuleY(c, tick.At, 1).Background(color)
				}
			}
			step := bands.Width() / float32(len(colors))
			for j, series := range e.Children {
				for i, v := range series.Values[:min(len(series.Values), len(categories))] {
					start := bands.Band(i).Lo + float32(j)*step
					x := chart.Span{Lo: start + .04*step, Hi: start + .96*step}
					y := scale.Span(0, v/unit)
					if horizontal {
						x, y = y, chart.Span{Lo: 1 - x.Hi, Hi: 1 - x.Lo}
					}
					label := fmt.Sprintf("%s, %s: %g", series.Category, e.Labels[i], v)
					chart.Rect(c, x, y).Background(colors[j]).Radius(2).Role(ui.RoleImage).Label(label).Tooltip(label)
				}
			}
		}).Width(max(width, minWidth)).Height(plotHeight).Shrink(0).Gap(t.Space(1.5)).
			Padding(font, right, t.Space(1), 0).Role(ui.RoleGroup).Label("Bar chart")
	})
}
