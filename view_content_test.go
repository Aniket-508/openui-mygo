package openui_test

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Aniket-508/openui-mygo"
	"github.com/egoist/mygo/ui"
)

func TestCardHeaderIsAHeading(t *testing.T) {
	_, tt := render(t, `root = Card([CardHeader("Orders", "Last 7 days")])`)
	if h, ok := tt.AccessByRole(ui.RoleHeading, "Orders"); !ok || h.Level != 2 || !tt.HasText("Last 7 days") {
		t.Fatalf("%+v %q", h, tt.Texts())
	}
}

func TestMarkdownLinksAskTheHost(t *testing.T) {
	s, tt := render(t, `root = MarkDownRenderer("# Notes\n\nRead **the** [guide](https://example.com/guide) or [this](javascript:alert(1)).", "card")`)
	if _, ok := tt.AccessByRole(ui.RoleHeading, "Notes"); !ok || !tt.HasText("Read the guide") {
		t.Fatalf("%q", tt.Texts())
	}
	if err := tt.Click("guide"); err != nil {
		t.Fatal(err)
	}
	events := s.DrainEvents()
	if len(events) != 1 || events[0].Type != "open_url" || events[0].Params["url"] != "https://example.com/guide" || len(tt.OpenedURLs()) != 0 {
		t.Fatalf("a link opens through the host only: %+v, opened %q", events, tt.OpenedURLs())
	}
	if err := tt.Click("this"); err != nil {
		t.Fatal(err)
	}
	if e := s.DrainEvents(); len(e) != 0 || len(s.Diagnostics()) != 1 || s.Diagnostics()[0].Code != "unsafe-url" {
		t.Fatalf("unsafe link: %+v %+v", e, s.Diagnostics())
	}
}

func TestCalloutDismissWritesItsBinding(t *testing.T) {
	const program = `root = Stack([notice, plain, hidden, Callout("warning", "Status", "Shown while $open is " + $open)])
$open = true
notice = Callout("success", "Saved", "Your **draft** is saved.", $open)
plain = Callout("info", "Tip", "No binding, no dismiss button.")
hidden = Callout("error", "Gone", "A false literal hides it.", false)`
	s := openui.NewSession()
	id := s.Begin()
	tt := ui.NewTester(s.Render, 460, 640)
	s.Push(id, program)
	tt.Frame()
	if !tt.HasText("Saved") {
		t.Fatalf("bound callout hidden mid-stream: %q", tt.Texts())
	}
	if _, ok := tt.Access("Dismiss"); ok {
		t.Fatal("a callout is dismissible before the response is ready")
	}
	s.Finish(id)
	tt.Frame()
	if !tt.HasText("Your draft is saved.") || !tt.HasText("Tip") || tt.HasText("Gone") {
		t.Fatalf("%q", tt.Texts())
	}
	if err := tt.Click("Dismiss"); err != nil {
		t.Fatal(err, tt.AccessAll())
	}
	if tt.HasText("Saved") || s.State()["$open"] != false || !tt.HasText("Shown while $open is false") {
		t.Fatalf("dismiss: %q %v", tt.Texts(), s.State())
	}
	if _, ok := tt.Access("Dismiss"); ok || !tt.HasText("Tip") {
		t.Fatal("only the bound callout dismisses")
	}
}

func TestImageShowsALocalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dot.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	pic := image.NewRGBA(image.Rect(0, 0, 3, 2))
	pic.Set(1, 1, color.RGBA{255, 0, 0, 255})
	if err := png.Encode(f, pic); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	_, tt := render(t, `root = Image("A red dot", "`+filepath.ToSlash(path)+`")`)
	frame, ok := tt.AccessByRole(ui.RoleImage, "A red dot")
	if !ok || frame.Bounds.W < 400 || frame.Bounds.W/frame.Bounds.H < 1.4 {
		t.Fatalf("picture frame: %+v", frame)
	}
	// The picture covers the frame: its red pixel, the middle of the
	// bottom row, fills the middle of the frame's lower half.
	red := func() bool {
		r, g, _, _ := tt.Image().At(int(frame.Bounds.X+frame.Bounds.W/2), int(frame.Bounds.Y+frame.Bounds.H*3/4)).RGBA()
		return r > 0xe000 && g < 0x2000
	}
	deadline := time.Now().Add(5 * time.Second)
	for !red() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
	if !red() {
		t.Fatal("the local picture never showed")
	}
}

func TestCodeBlockKeepsItsCode(t *testing.T) {
	const code = "fmt.Println(\"hi\")\n~~~\nreturn"
	_, tt := render(t, `root = CodeBlock("go", "fmt.Println(\"hi\")\n~~~\nreturn")`)
	for _, text := range []string{"go", "Println", "~~~", "return"} {
		if !tt.HasText(text) {
			t.Fatalf("missing %q: %q", text, tt.Texts())
		}
	}
	if err := tt.Click("Copy code"); err != nil {
		t.Fatal(err, tt.AccessAll())
	}
	if got := tt.Clipboard(); got != code+"\n" && got != code {
		t.Fatalf("copied %q", got)
	}
}
