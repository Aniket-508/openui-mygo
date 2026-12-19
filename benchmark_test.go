package openui_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Aniket-508/openui-mygo"
	"github.com/Aniket-508/openui-mygo/examples"
	"github.com/egoist/mygo/ui"
)

func BenchmarkStreamSmallDeltas(b *testing.B) {
	var parts []string
	for src := examples.Insights; len(src) > 0; {
		n := min(12, len(src))
		parts = append(parts, src[:n])
		src = src[n:]
	}
	for _, size := range []int{1, 8} {
		b.Run(fmt.Sprintf("batch%d", size), func(b *testing.B) {
			s := openui.NewSession()
			b.ReportAllocs()
			for b.Loop() {
				id := s.Begin()
				for i := 0; i < len(parts); i += size {
					if !s.PushBatch(id, parts[i:min(i+size, len(parts))]...) {
						b.Fatal(s.Err())
					}
				}
				s.Finish(id)
			}
			if len(s.Diagnostics()) != 0 {
				b.Fatal(s.Diagnostics())
			}
		})
	}
}

func benchFrames(b *testing.B, source string) {
	b.Helper()
	s := openui.NewSession()
	s.Replace(source)
	tt := ui.NewTester(s.Render, 500, 400)
	tt.Frame()
	if len(s.Diagnostics()) != 0 {
		b.Fatal(s.Diagnostics())
	}
	b.ReportAllocs()
	for b.Loop() {
		tt.Frame()
	}
}

func BenchmarkRenderTable4096(b *testing.B) {
	benchFrames(b, `root = Table([Col("Count", [`+strings.Repeat("42,", 4095)+`42], "number")])`)
}

func BenchmarkRenderLineChart(b *testing.B) {
	benchFrames(b, `root = LineChart([`+strings.Repeat(`"day",`, 63)+`"end"], [Series("Orders", [`+strings.Repeat("1,2,", 31)+`1,2])])`)
}

func BenchmarkRenderUnchanged(b *testing.B) { benchFrames(b, examples.Signup) }

func BenchmarkEditLargeForm(b *testing.B) {
	var source strings.Builder
	source.WriteString(`root = Form("profile", Buttons([]), [FormControl("Name", name)`)
	for i := range 99 {
		fmt.Fprintf(&source, `, FormControl("Field %d", Input("field%d"))`, i, i)
	}
	source.WriteString("])\nname = Input(\"name\")")
	s := openui.NewSession()
	s.Replace(source.String())
	if len(s.Diagnostics()) != 0 {
		b.Fatal(s.Diagnostics())
	}
	value := "a"
	b.ReportAllocs()
	for b.Loop() {
		if !s.Edit("name", value) {
			b.Fatal(s.Err())
		}
		if value == "a" {
			value = "ab"
		} else {
			value = "a"
		}
	}
}

func BenchmarkStoredMessage(b *testing.B) {
	s := openui.NewSession()
	s.Replace(examples.Insights)
	if !s.Edit("picker", "east") {
		b.Fatal(s.Err())
	}
	b.ReportAllocs()
	for b.Loop() {
		s.StoredMessage()
	}
}
