package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// A step is one timed input of a script, at T seconds on the tester's clock
// (not a sleep, so a recording is the same on any machine):
//
//   - tap moves the pointer to the widget with Key and clicks it;
//   - type types Text, a character Every seconds;
//   - key presses the key Name: Tab, Enter, Escape, Backspace, Space, Up,
//     Down, Left or Right;
//   - scroll scrolls the widget with Key by DX, DY DIPs;
//   - wait does nothing: the recording holds until T.
//
// Keys are the chrome's named keys (the header's segment-orders,
// segment-signup, segment-tickets and segment-showcase, composer, send,
// stop, copy and transcript) or a component's widget key from the session
// (openui.Props.Key), as Session.Bounds takes it.
type step struct {
	T     float64 `json:"t"`
	Type  string  `json:"type"`
	Key   string  `json:"key,omitempty"`
	Text  string  `json:"text,omitempty"`
	Every float64 `json:"every,omitempty"`
	Name  string  `json:"name,omitempty"`
	DX    float32 `json:"dx,omitempty"`
	DY    float32 `json:"dy,omitempty"`
}

var keyNames = map[string]ui.Key{
	"Tab": ui.KeyTab, "Enter": ui.KeyEnter, "Escape": ui.KeyEscape, "Backspace": ui.KeyBackspace,
	"Space": ui.KeySpace, "Up": ui.KeyUp, "Down": ui.KeyDown, "Left": ui.KeyLeft, "Right": ui.KeyRight,
}

// end is when the step's input is over.
func (s *step) end() float64 {
	if s.Type == "type" {
		return s.T + s.Every*float64(len([]rune(s.Text)))
	}
	return s.T
}

// readScript reads a script and checks each step's fields, so that a typo
// fails before a long recording starts rather than at its end.
func readScript(path string) ([]step, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var steps []step
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&steps); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	last := 0.0
	for i := range steps {
		s := &steps[i]
		var problem string
		switch {
		case s.T < last:
			problem = "steps must be in time order"
		case s.Type == "tap" && s.Key == "", s.Type == "scroll" && s.Key == "":
			problem = s.Type + " needs a key"
		case s.Type == "type" && (s.Text == "" || s.Every <= 0):
			problem = "type needs text and every"
		case s.Type == "key" && keyNames[s.Name] == 0:
			problem = fmt.Sprintf("unknown key %q", s.Name)
		case s.Type != "tap" && s.Type != "type" && s.Type != "key" && s.Type != "scroll" && s.Type != "wait":
			problem = fmt.Sprintf("unknown type %q", s.Type)
		}
		if problem != "" {
			return nil, fmt.Errorf("%s: step %d at %.2fs: %s", path, i+1, s.T, problem)
		}
		last = s.T
	}
	return steps, nil
}

// size is a -size value, WxH in DIPs.
type size struct{ w, h int }

func (s *size) String() string { return fmt.Sprintf("%dx%d", s.w, s.h) }

func (s *size) Set(value string) error {
	w, h, ok := strings.Cut(value, "x")
	var err error
	if s.w, err = strconv.Atoi(w); err == nil && ok {
		s.h, err = strconv.Atoi(h)
	}
	if err != nil || !ok || s.w <= 0 || s.h <= 0 {
		return fmt.Errorf("size %q is not WxH", value)
	}
	return nil
}

// A snap is a -snap value: a PNG to write at a time of the script, or of
// the completed Orders response when at is negative.
type snap struct {
	path string
	at   float64
}

func parseSnap(value string) (snap, error) {
	path, at, timed := strings.Cut(value, "=")
	if !timed {
		return snap{path: value, at: -1}, nil
	}
	seconds, err := strconv.ParseFloat(at, 64)
	if err != nil || !(seconds >= 0) || math.IsInf(seconds, 1) {
		return snap{}, fmt.Errorf("snap %q is not path=seconds", value)
	}
	return snap{path: path, at: seconds}, nil
}

// options are the recorder's flags.
type options struct {
	script        string
	size          size
	scale         float64
	fps           int
	from          float64
	duration      float64
	first, frames int
	pointer       bool
	video, gif    string
	gifSeconds    float64
	snaps         []snap
}

// The headless surface has no system cursor. Draw the pointer at the actual
// input position for the video only; PNGs show the application alone.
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
		painter.Fill(ui.Rect{X: x - 16, Y: y - 16, W: 32, H: 32}, ui.Hex("#71717a").Alpha(.25), 16)
	}
	var arrow ui.Path
	arrow.MoveTo(x, y).LineTo(x, y+21).LineTo(x+5, y+16).LineTo(x+9, y+24).
		LineTo(x+13, y+22).LineTo(x+9, y+14).LineTo(x+16, y+14).Close()
	painter.StrokePath(&arrow, 3, ui.Hex("#ffffff"))
	painter.FillPath(&arrow, ui.Hex("#09090b"))
}

// box finds a keyed widget of the chrome or the response, in window DIPs.
func (a *chat) box(key string) (ui.Rect, bool) {
	if r, ok := a.boxes[key]; ok && r.W > 0 && r.H > 0 {
		return r, true
	}
	return a.session.Bounds(key)
}

// glide is how many frames the pointer takes to reach what it taps.
const glide = 9

func (o options) at(seconds float64) int { return int(seconds*float64(o.fps) + .5) }

// prepare resolves the exclusive end before opening output files or FFmpeg.
func (o *options) prepare(steps []step) error {
	if o.duration == 0 && len(steps) > 0 {
		o.duration = steps[len(steps)-1].end() + 1
	}
	if o.fps <= 0 || !(o.from >= 0 && o.from < o.duration) || math.IsInf(o.duration, 1) {
		return fmt.Errorf("need positive -fps and 0 <= -from < script end (got %d, %g, %g)", o.fps, o.from, o.duration)
	}
	o.frames = int(math.Ceil(o.duration * float64(o.fps)))
	o.first = o.at(o.from)
	if o.first < 0 || o.first >= o.frames || int64(o.frames) > math.MaxInt64/int64(time.Second) {
		return fmt.Errorf("invalid or empty frame range [%g, %g) at %d fps", o.from, o.duration, o.fps)
	}
	for _, s := range o.snaps {
		if s.at < 0 || s.at >= o.duration || o.at(s.at) >= o.frames {
			return fmt.Errorf("-snap %s needs a time within the script, as path=seconds", s.path)
		}
	}
	return nil
}

// play runs the script through a headless tester for o.duration seconds,
// handing each frame from o.from on to frame when it is set and writing
// o.snaps on the way. A step whose key shows nothing fails it.
func (a *chat) play(steps []step, o options, frame func(*image.RGBA) error) error {
	p := pointer{x: float32(o.size.w) * .38, y: float32(o.size.h) * .32}
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Box(c).Fill().DrawOver(p.draw).Children(func() { a.view(c) })
	}, o.size.w, o.size.h, ui.TesterOptions{Now: time.Unix(1, 0)})
	tt.SetScale(float32(o.scale))
	at := o.at
	start := tt.Now()
	snaps := o.snaps
	next := 0
	// gliding is the tap the pointer is moving to, from fromX, fromY.
	var gliding *step
	var fromX, fromY float32
	// typing is the type step under way, typed how many of its characters
	// are typed: the i-th is due i times its Every after its T.
	var typing *step
	var text []rune
	var typed, releaseAt int
	for n := range o.frames {
		tt.Advance(start.Add(time.Second * time.Duration(n) / time.Duration(o.fps)).Sub(tt.Now()))
		if p.pressed && n == releaseAt {
			p.pressed = false
			tt.Release(p.x, p.y)
		}
		for next < len(steps) {
			s := &steps[next]
			left := at(s.T) - n
			if s.Type == "tap" && left <= glide {
				box, ok := a.box(s.Key)
				if !ok {
					return fmt.Errorf("%.2fs: nothing shows key %q", s.T, s.Key)
				}
				if gliding != s {
					gliding, fromX, fromY = s, p.x, p.y
				}
				u := 1 - float32(min(max(left, 0), glide))/glide
				u = u * u * (3 - 2*u)
				p.visible = o.pointer
				p.x, p.y = fromX+(box.X+box.W/2-fromX)*u, fromY+(box.Y+box.H/2-fromY)*u
				tt.Move(p.x, p.y)
			}
			if left > 0 {
				break
			}
			switch s.Type {
			case "tap":
				p.pressed, releaseAt = true, n+2
				tt.Press(p.x, p.y)
			case "type":
				typing, text, typed = s, []rune(s.Text), 0
			case "key":
				tt.Key(0, keyNames[s.Name])
			case "scroll":
				box, ok := a.box(s.Key)
				if !ok {
					return fmt.Errorf("%.2fs: nothing shows key %q", s.T, s.Key)
				}
				tt.Scroll(box.X+box.W/2, box.Y+box.H/2, s.DX, s.DY)
			}
			next++
		}
		for typing != nil && typed < len(text) && at(typing.T+float64(typed)*typing.Every) <= n {
			tt.Type(string(text[typed]))
			typed++
		}
		tt.Frame()
		for len(snaps) > 0 && at(snaps[0].at) <= n {
			visible := p.visible
			p.visible = false
			tt.Frame()
			if err := writePNG(snaps[0].path, tt.Image()); err != nil {
				return err
			}
			p.visible = visible
			tt.Frame()
			snaps = snaps[1:]
		}
		if frame != nil && n >= o.first {
			if err := frame(tt.Image()); err != nil {
				return err
			}
		}
	}
	return nil
}

// record plays the script, encoding the video, the GIF and the snaps.
// Every file is written beside its destination first, so a failed step or
// encoder leaves the previous files as they were.
func (a *chat) record(o options) error {
	steps, err := readScript(o.script)
	if err != nil {
		return err
	}
	if err := o.prepare(steps); err != nil {
		return err
	}
	var done []func() error
	commit := func(tmp, dst string) { done = append(done, func() error { return os.Rename(tmp, dst) }) }
	var temps []string
	defer func() {
		for _, t := range temps {
			_ = os.RemoveAll(t)
		}
	}()
	pending := func(dst string) (string, error) {
		dir, err := os.MkdirTemp(filepath.Dir(dst), ".record-")
		if err != nil {
			return "", err
		}
		temps = append(temps, dir)
		return filepath.Join(dir, filepath.Base(dst)), nil
	}
	snaps := make([]snap, len(o.snaps))
	for i, s := range o.snaps {
		tmp, err := pending(s.path)
		if err != nil {
			return err
		}
		snaps[i] = snap{path: tmp, at: s.at}
		commit(tmp, s.path)
	}
	slices.SortStableFunc(snaps, func(a, b snap) int { return cmp.Compare(a.at, b.at) })
	o.snaps = snaps
	movie := ""
	switch {
	case o.video != "":
		if movie, err = pending(o.video); err != nil {
			return err
		}
		commit(movie, o.video)
	case o.gif != "":
		if movie, err = pending(o.gif + ".mp4"); err != nil {
			return err
		}
	}
	if movie == "" {
		if err := a.play(steps, o, nil); err != nil {
			return err
		}
	} else if err := a.encode(steps, o, movie); err != nil {
		return err
	}
	if o.gif != "" {
		tmp, err := pending(o.gif)
		if err != nil {
			return err
		}
		if err := gif(movie, tmp, o.gifSeconds); err != nil {
			return err
		}
		commit(tmp, o.gif)
	}
	for _, f := range done {
		if err := f(); err != nil {
			return err
		}
	}
	return nil
}

// encode plays the script into an H.264 MP4 at path.
func (a *chat) encode(steps []step, o options, path string) error {
	w, h := int(float64(o.size.w)*o.scale+.5), int(float64(o.size.h)*o.scale+.5)
	// Each streamed line scrolls a whole panel by a line or more, beyond
	// x264's default ±16 pixel motion search; a wider search encodes those
	// frames as moves instead of new pictures, halving the file.
	encoder := exec.Command("ffmpeg", "-v", "error", "-f", "rawvideo", "-pixel_format", "rgba",
		"-video_size", fmt.Sprintf("%dx%d", w, h), "-framerate", strconv.Itoa(o.fps), "-i", "pipe:0",
		"-c:v", "libx264", "-crf", "18", "-preset", "slow", "-x264-params", "me=umh:merange=96",
		"-pix_fmt", "yuv420p", "-movflags", "+faststart", path)
	encoder.Stderr = os.Stderr
	pipe, err := encoder.StdinPipe()
	if err != nil {
		return err
	}
	if err := encoder.Start(); err != nil {
		return err
	}
	playErr := a.play(steps, o, func(img *image.RGBA) error {
		if b := img.Bounds(); b.Dx() != w || b.Dy() != h {
			return fmt.Errorf("frame is %dx%d, not %dx%d", b.Dx(), b.Dy(), w, h)
		}
		_, err := pipe.Write(img.Pix)
		return err
	})
	// Closing stdin ends the stream; Wait reports any encoder failure.
	_ = pipe.Close()
	return errors.Join(playErr, encoder.Wait())
}

// gif writes the first seconds of the movie as a looping GIF, 960 pixels
// wide at 10 frames a second with one palette for the whole clip.
func gif(movie, path string, seconds float64) error {
	cmd := exec.Command("ffmpeg", "-v", "error", "-t", strconv.FormatFloat(seconds, 'f', -1, 64), "-i", movie, "-vf",
		"fps=10,scale=960:-2:flags=lanczos,split[a][b];[a]palettegen[p];[b][p]paletteuse=dither=bayer:bayer_scale=4:diff_mode=rectangle",
		"-loop", "0", path)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// still writes a PNG of each completed Orders response asked for.
func (a *chat) still(o options) error {
	tt := ui.NewTesterWith(a.view, o.size.w, o.size.h, ui.TesterOptions{Now: time.Unix(1, 0)})
	tt.SetScale(float32(o.scale))
	tt.Advance(time.Duration(strings.Count(a.selected.source, "\n")+1) * lineDelay)
	for _, s := range o.snaps {
		if s.at >= 0 {
			return fmt.Errorf("-snap %s=%g needs -script", s.path, s.at)
		}
		if err := writePNG(s.path, tt.Image()); err != nil {
			return err
		}
	}
	return nil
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
