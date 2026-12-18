package main

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	fps = 24
	// duration is the video's length in seconds: the last cue plus a beat.
	duration = 34
)

// Times are seconds on the MyGo tester clock, not sleeps. Target visible
// controls by label so a layout change cannot silently click something else.
type cue struct {
	at                          float64
	click, typeText, want, shot string
	tab                         bool
}

var walkthrough = []cue{
	{at: 2.65, click: "All stores", want: "Orders: 421"},
	{at: 3.55, click: "East coast"},
	{at: 4.25, want: "Orders: 245", shot: "orders"},
	{at: 5.05, click: "Table"},
	{at: 6.65, click: "Chart", want: "38"},
	{at: 7.95, click: "Message"},
	{at: 8.1, typeText: "Make a signup form."},
	{at: 9.8, click: "Send"},
	{at: 11.75, click: "Submit"},
	{at: 12.7, want: "This field is required.", typeText: "Alex Park"},
	{at: 13.55, tab: true},
	{at: 13.85, typeText: "alex@example.com"},
	{at: 15.65, click: "Submit"},
	{at: 16.4, want: "Received locally: Sign me up", shot: "signup"},
	{at: 17.9, click: "Tickets"},
	{at: 20.6, click: "Add guest", want: "Total: $48"},
	{at: 21.35, click: "Add guest", want: "Total: $72"},
	{at: 22.85, click: "Confirm selection", want: "Total: $96"},
	{at: 23.65, want: "Received locally: Passes selected: 4", shot: "tickets"},
	{at: 24.45, click: "Showcase"},
	{at: 29.6, click: "Notes", want: "Complete"},
	{at: 30.6, click: "How do I try it?", want: "Why native?"},
	{at: 31.7, click: "Feedback", want: "Run the chat example from the repository root:"},
	{at: 32.7, click: "Forms", want: "Pick at least one"},
	{at: 33.4, want: "Form state", shot: "showcase"},
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		return errors.Join(err, f.Close())
	}
	return f.Close()
}

// The headless surface has no system cursor. Draw the pointer at the actual
// input position for the video only; PNGs use the unadorned application view.
type pointer struct {
	x, y             float32
	visible, pressed bool
}

func (p *pointer) draw(painter *ui.Painter, _ ui.Rect) {
	if !p.visible {
		return
	}
	x, y := p.x, p.y
	if p.pressed {
		painter.Fill(ui.Rect{X: x - 19, Y: y - 19, W: 38, H: 38}, ui.RGBA(94, 76, 229, .3), 19)
	}
	var arrow ui.Path
	arrow.MoveTo(x, y).LineTo(x, y+21).LineTo(x+5, y+16).LineTo(x+9, y+24).
		LineTo(x+13, y+22).LineTo(x+9, y+14).LineTo(x+16, y+14).Close()
	painter.StrokePath(&arrow, 3, white)
	painter.FillPath(&arrow, ink)
}

func (a *chat) play(dir string, video io.Writer) error {
	p := pointer{x: width * .38, y: height * .32}
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Fill().DrawOver(p.draw).Children(func() { a.view(c) })
	}, width, height, ui.TesterOptions{Now: time.Unix(1, 0)})
	tt.SetScale(1.5)
	start := tt.Now()
	next := 0
	var fromX, fromY float32
	var typing []rune
	var keyAt, releaseAt int
	for frame := range duration * fps {
		tt.Advance(start.Add(time.Second * time.Duration(frame) / fps).Sub(tt.Now()))
		if p.pressed && frame == releaseAt {
			p.pressed = false
			tt.Release(p.x, p.y)
		}
		if next < len(walkthrough) {
			step := walkthrough[next]
			left := int(step.at*fps+.5) - frame
			if step.click != "" && left <= 9 {
				box, ok := tt.Find(step.click)
				if !ok || box.W <= 0 || box.H <= 0 {
					return fmt.Errorf("%.2fs: cannot find %q", step.at, step.click)
				}
				if left == 9 {
					fromX, fromY = p.x, p.y
				}
				u := 1 - float32(left)/9
				u = u * u * (3 - 2*u)
				p.visible = true
				p.x, p.y = fromX+(box.X+box.W/2-fromX)*u, fromY+(box.Y+box.H/2-fromY)*u
				tt.Move(p.x, p.y)
				tt.Frame()
			}
			if left == 0 {
				if _, ok := tt.Find(step.want); step.want != "" && !ok {
					return fmt.Errorf("%.2fs: missing %q in %q", step.at, step.want, tt.Texts())
				}
				switch {
				case step.click != "":
					p.pressed, releaseAt = true, frame+2
					tt.Press(p.x, p.y)
				case step.typeText != "":
					typing, keyAt = []rune(step.typeText), frame
				case step.tab:
					tt.Key(0, ui.KeyTab)
				case step.shot != "":
					p.visible = false
					tt.Frame()
					if err := writePNG(filepath.Join(dir, step.shot+".png"), tt.Image()); err != nil {
						return err
					}
					p.visible = true
					tt.Frame()
				}
				next++
			}
		}
		if len(typing) > 0 && frame >= keyAt {
			tt.Type(string(typing[0]))
			typing = typing[1:]
			keyAt += 1 + len(typing)%2
		}
		if _, err := video.Write(tt.Image().Pix); err != nil {
			return err
		}
	}
	return nil
}

func (a *chat) record(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Keep previous captures intact if an interaction or encoder fails.
	tmp, err := os.MkdirTemp(dir, ".capture-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	movie := filepath.Join(tmp, "demo.mp4")
	// Each streamed line scrolls a whole panel by a line or more, beyond
	// x264's default ±16 pixel motion search; a wider search encodes those
	// frames as moves instead of new pictures, halving the file.
	encoder := exec.Command("ffmpeg", "-v", "error", "-f", "rawvideo", "-pixel_format", "rgba",
		"-video_size", fmt.Sprintf("%dx%d", width*3/2, height*3/2), "-framerate", fmt.Sprint(fps), "-i", "pipe:0",
		"-c:v", "libx264", "-crf", "15", "-preset", "slow", "-x264-params", "me=umh:merange=96",
		"-pix_fmt", "yuv420p", "-movflags", "+faststart", movie)
	encoder.Stderr = os.Stderr
	pipe, err := encoder.StdinPipe()
	if err != nil {
		return err
	}
	if err := encoder.Start(); err != nil {
		return err
	}
	playErr := a.play(tmp, pipe)
	// Closing stdin ends the stream; Wait reports any encoder failure.
	_ = pipe.Close()
	err = encoder.Wait()
	if playErr != nil {
		return playErr
	}
	if err != nil {
		return err
	}
	gif := exec.Command("ffmpeg", "-v", "error", "-t", "7.6", "-i", movie, "-vf",
		"fps=10,scale=960:-2:flags=lanczos,split[a][b];[a]palettegen[p];[b][p]paletteuse=dither=bayer:bayer_scale=4:diff_mode=rectangle",
		"-loop", "0", filepath.Join(tmp, "preview.gif"))
	gif.Stderr = os.Stderr
	if err := gif.Run(); err != nil {
		return err
	}
	for _, name := range []string{"orders.png", "signup.png", "tickets.png", "showcase.png", "demo.mp4", "preview.gif"} {
		if err := os.Rename(filepath.Join(tmp, name), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}
