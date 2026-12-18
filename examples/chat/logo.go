package main

import (
	"image"
	"path/filepath"

	"github.com/egoist/mygo/ui"
)

// The logos are 1300 by 194 pixels on a transparent background: the mark
// the logo's height, then the wordmark filling the rest of the width.
const (
	logoWidth  = 1300
	logoHeight = 194
	logoGap    = 34
	logoWord   = "OpenUI for MyGo"
)

// writeLogos renders logo-light.png, inked for light pages, and
// logo-dark.png, for dark ones, into dir with MyGo itself.
func writeLogos(dir string) error {
	for name, ink := range map[string]ui.Color{"logo-light.png": zinc950, "logo-dark.png": zinc50} {
		if err := writePNG(filepath.Join(dir, name), logo(ink)); err != nil {
			return err
		}
	}
	return nil
}

// logo draws the mark and the wordmark in ink, the wordmark's size
// measured in a first frame to fill the width the mark leaves.
func logo(ink ui.Color) *image.RGBA {
	const probe = 100
	var size float32
	tt := ui.NewTester(func(c *ui.Context) {
		t := *c.Theme()
		t.Background = ui.Transparent
		c.SetTheme(&t)
		if size == 0 {
			w, _ := c.MeasureText(0, ui.Span{Text: logoWord, Size: probe, Weight: 500, LetterSpacing: -probe * .02})
			size = probe * (logoWidth - logoHeight - logoGap) / w
			c.Invalidate()
			return
		}
		ui.Row(c).Fill().Gap(logoGap).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, mark).Size(logoHeight, logoHeight).Shrink(0).TextColor(ink)
			ui.Text(c, logoWord).NoWrap().FontSize(size).FontWeight(500).LetterSpacing(-size * .02).TextColor(ink)
		})
	}, logoWidth, logoHeight)
	tt.SetScale(1)
	tt.Frame()
	return tt.Image()
}
