package openui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// SetImagePolicy restricts the original sources of images and list thumbnails.
// The predicate runs on the UI thread before built-in source checks and must
// not block. It applies across responses; nil restores the built-in rules.
func (s *Session) SetImagePolicy(allow func(src string) bool) {
	s.images.policy = allow
}

func (s *Session) allowImage(src string) bool {
	return s.phase == Ready && src != "" && (s.images.policy == nil || s.images.policy(src))
}

// Limit simultaneous full-resolution decodes across all windows. Never park
// a goroutine per waiting picture: only still-visible paths retry next frame.
var decodeSlots = make(chan struct{}, 2)

type imageState struct {
	policy func(string) bool
	local  map[string]*picture
	retry  bool
}

type picture struct {
	visible bool
	pending chan ui.ImageSource
	src     ui.ImageSource
}

func (s *imageState) reset() { s.local = nil }

func (s *imageState) beginFrame() {
	s.retry = false
	for _, pic := range s.local {
		pic.visible = false
	}
}

func (s *imageState) endFrame() {
	for path, pic := range s.local {
		if !pic.visible {
			delete(s.local, path)
		}
	}
}

func (s *imageState) load(c *ui.Context, path string) ui.ImageSource {
	if pic := s.local[path]; pic != nil {
		pic.visible = true
		if pic.pending != nil {
			select {
			case pic.src = <-pic.pending:
				pic.pending = nil
			default:
			}
		}
		return pic.src
	}
	select {
	case decodeSlots <- struct{}{}:
		if s.local == nil {
			s.local = make(map[string]*picture)
		}
		// A retired response drops its channel. A late result can neither
		// block the decoder nor overwrite the next response's picture.
		result := make(chan ui.ImageSource, 1)
		s.local[path] = &picture{visible: true, pending: result}
		go func() {
			src, _ := decodeFile(path)
			result <- src
			<-decodeSlots
			c.Invalidate()
		}()
	default:
		if !s.retry {
			s.retry = true
			c.After(32 * time.Millisecond)
		}
	}
	return nil
}
