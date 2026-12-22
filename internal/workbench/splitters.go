package workbench

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	minHistoryWidth   = 280
	minSidebarWidth   = 160
	minDetailWidth    = 272
	minMetadataHeight = 24
)

// Keep the pre-drag size so reopening a collapsed pane restores a usable width.
type sideSplit struct {
	ui.SplitterState
	startPos, startRatio float32
	startPointer         float32
	current, span        float32
	before, after        float32
	dragging             bool
	collapseAt           func(float32) bool
	collapse             func()
	handlers             ui.Handlers
	prepared             bool
}

func (s *sideSplit) prepare() {
	if s.prepared {
		return
	}
	s.prepared = true
	s.handlers = ui.Handlers{
		Role:   gfx.RoleSlider,
		Cursor: gfx.PointerCursorResizeHorizontal,
		Pointer: func(e gfx.PointerEvent) gfx.EventResult {
			switch e.Kind {
			case gfx.PointerDown:
				if e.Button > gfx.PointerButtonPrimary {
					return gfx.EventResult{}
				}
				s.dragging = true
				s.startPointer = e.X
				s.startPos, s.startRatio = s.current, s.Ratio
				if s.Pos == 0 {
					s.Pos = s.current
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			case gfx.PointerMove:
				if !s.dragging {
					return gfx.EventResult{}
				}
				next := max(s.before, min(s.span-s.after, s.startPos+e.X-s.startPointer))
				changed := next != s.Pos
				s.Pos = next
				if s.span > 0 {
					s.Ratio = next / s.span
				}
				return gfx.EventResult{Handled: true, Repaint: changed}
			case gfx.PointerUp:
				if !s.dragging {
					return gfx.EventResult{}
				}
				s.dragging = false
				if s.collapseAt != nil && s.collapseAt(e.X) {
					s.Pos, s.Ratio = s.startPos, s.startRatio
					if s.collapse != nil {
						s.collapse()
					}
				}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
			return gfx.EventResult{}
		},
	}
}

func (s *sideSplit) divider(label string, current, span, before, after float32, collapseAt func(float32) bool, collapse func()) {
	s.prepare()
	s.current, s.span = current, span
	s.before, s.after = before, after
	s.collapseAt, s.collapse = collapseAt, collapse
	ui.Key(label)
	c := paintColors()
	control := ui.Control(label, &s.handlers).
		Size(handleWidth, 0).FillHeight().Shrink(0)
	id := control.N().ID
	s.ID = id
	dragging := s.dragging
	control.Draw(func(dc *ui.DrawContext) {
		progress := float32(1)
		if !dragging {
			target := float32(0)
			if dc.Canvas.Hovered() == id {
				target = 1
			}
			progress = dc.Canvas.Animate(id, 0, target, gfx.DefaultMotion())
		}
		if progress <= 0.01 {
			return
		}
		thickness := 2 * progress
		bar := dc.Rect.Centered(thickness, max(24, dc.Rect.Height-20))
		dc.Canvas.Rounded(bar, thickness/2, c.blue.WithAlpha(0.75*progress))
	})
}

// Content determines the starting height. A drag takes over from the actual
// rendered height, including any clipping by the current window.
type heightSplit struct {
	state  ui.SplitterState
	height float32
	manual bool
}

func (s *heightSplit) divider(top ui.Box, label string, before, after float32) {
	top.Draw(func(d *ui.DrawContext) { s.height = d.Rect.Height })
	if e, ok := ui.Canvas().PointerOn(s.state.ID); ok && e.Kind == gfx.PointerDown && e.Button <= gfx.PointerButtonPrimary {
		s.state.Pos = s.height
		s.manual = true
	}
	if s.manual {
		top.Height(s.state.Pos).MaxHeight(0).Grow(0).Shrink(0)
	}
	ui.Splitter(&s.state).Label(label).SplitterThickness(handleWidth).Mins(before, after)
}
