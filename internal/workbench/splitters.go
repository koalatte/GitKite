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
}

func (s *sideSplit) divider(label string, before, after float32, collapseAt func(float32) bool, collapse func()) {
	ui.Splitter(&s.SplitterState).Label(label).SplitterThickness(handleWidth).Mins(before, after)
	e, ok := ui.Canvas().PointerOn(s.ID)
	if !ok {
		return
	}
	if e.Kind == gfx.PointerDown && e.Button <= gfx.PointerButtonPrimary {
		s.startPos, s.startRatio = s.Pos, s.Ratio
	}
	if e.Kind == gfx.PointerUp && s.Dragging() && collapseAt(e.X) {
		ui.After(func() {
			s.Pos, s.Ratio = s.startPos, s.startRatio
			collapse()
		})
	}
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
