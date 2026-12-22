// Package graph converts topologically ordered commits to independent row segments.
package graph

import (
	"math"
	"math/bits"
	"slices"
)

type Link struct {
	Lane   int
	Shared bool // The parent already has a vertical line through this row.
}

const (
	linkSharedBit uint32 = 1 << 31
	linkLaneMask  uint32 = linkSharedBit - 1
)

type packedLink uint32

func packLink(link Link) packedLink {
	v := uint32(link.Lane) & linkLaneMask
	if link.Shared {
		v |= linkSharedBit
	}
	return packedLink(v)
}

func (p packedLink) unpack() Link {
	return Link{
		Lane:   int(uint32(p) & linkLaneMask),
		Shared: uint32(p)&linkSharedBit != 0,
	}
}

type throughRun struct {
	u16Start  uint32
	u16Len    uint32
	wideStart uint32
	wideLen   uint32
}

// Row stores commit graph geometry without slice pointers so large histories
// remain compact and avoid GC scanning overhead. Tracks 0..63 are inlined in
// throughMask; higher tracks spill losslessly into Layout's compact pools.
type Row struct {
	throughMask   uint64
	Lane          int
	overflowIndex uint32 // 0 when no lane >= 64 passes through; else index+1 in Layout.throughOverflow.
	linkStart     uint32
	linkCount     uint32
	Incoming      bool
	Outgoing      bool
	Merge         bool
}

// Layout reserves at most one active column per pending parent, across pages.
type Layout struct {
	lanes           []string
	throughU16      []uint16
	throughWide     []int
	throughOverflow []throughRun
	linkPool        []packedLink
}

func (g *Layout) appendThrough(row *Row, lane int) {
	if lane >= 0 && lane < 64 {
		row.throughMask |= 1 << uint(lane)
		return
	}
	var run *throughRun
	if row.overflowIndex == 0 {
		g.throughOverflow = append(g.throughOverflow, throughRun{
			u16Start:  uint32(len(g.throughU16)),
			wideStart: uint32(len(g.throughWide)),
		})
		row.overflowIndex = uint32(len(g.throughOverflow))
	}
	run = &g.throughOverflow[row.overflowIndex-1]
	if lane >= 0 && lane <= math.MaxUint16 {
		g.throughU16 = append(g.throughU16, uint16(lane))
		run.u16Len++
	} else {
		g.throughWide = append(g.throughWide, lane)
		run.wideLen++
	}
}

func (g *Layout) appendLink(row *Row, link Link) {
	if row.linkCount == 0 {
		row.linkStart = uint32(len(g.linkPool))
	}
	g.linkPool = append(g.linkPool, packLink(link))
	row.linkCount++
}

// ForEachThrough calls fn for every straight-through lane in ascending order without allocating.
func (g *Layout) ForEachThrough(row Row, fn func(lane int)) {
	mask := row.throughMask
	for mask != 0 {
		lane := bits.TrailingZeros64(mask)
		fn(lane)
		mask &= mask - 1
	}
	if row.overflowIndex == 0 {
		return
	}
	run := g.throughOverflow[row.overflowIndex-1]
	endU16 := run.u16Start + run.u16Len
	for _, lane := range g.throughU16[run.u16Start:endU16] {
		fn(int(lane))
	}
	endWide := run.wideStart + run.wideLen
	for _, lane := range g.throughWide[run.wideStart:endWide] {
		fn(lane)
	}
}

// Through returns the straight-through lanes for row in ascending order.
func (g *Layout) Through(row Row) []int {
	count := bits.OnesCount64(row.throughMask)
	if row.overflowIndex != 0 {
		run := g.throughOverflow[row.overflowIndex-1]
		count += int(run.u16Len + run.wideLen)
	}
	if count == 0 {
		return nil
	}
	out := make([]int, 0, count)
	g.ForEachThrough(row, func(lane int) {
		out = append(out, lane)
	})
	return out
}

// ForEachLink calls fn for every secondary parent link of row without allocating.
func (g *Layout) ForEachLink(row Row, fn func(link Link)) {
	if row.linkCount == 0 {
		return
	}
	end := row.linkStart + row.linkCount
	for _, packed := range g.linkPool[row.linkStart:end] {
		fn(packed.unpack())
	}
}

// Links returns the secondary parent links for row.
func (g *Layout) Links(row Row) []Link {
	if row.linkCount == 0 {
		return nil
	}
	out := make([]Link, 0, row.linkCount)
	g.ForEachLink(row, func(link Link) {
		out = append(out, link)
	})
	return out
}

func (g *Layout) reserve(id string) int {
	for i, pending := range g.lanes {
		if pending == "" {
			g.lanes[i] = id
			return i
		}
	}
	g.lanes = append(g.lanes, id)
	return len(g.lanes) - 1
}

func (g *Layout) Next(id string, parents []string) Row {
	row := Row{Lane: -1, Merge: len(parents) > 1}
	for lane, pending := range g.lanes {
		if pending == "" {
			continue
		}
		if pending != id {
			g.appendThrough(&row, lane)
			continue
		}
		row.Lane = lane
		row.Incoming = true
	}
	if row.Lane < 0 {
		row.Lane = g.reserve(id)
	}
	// Hold the node's column until all parents have been routed. A new
	// secondary parent must not take it when the first one joins a trunk.
	for i, parent := range parents {
		if slices.Contains(parents[:i], parent) {
			continue
		}
		if lane := slices.Index(g.lanes, parent); lane >= 0 {
			g.appendLink(&row, Link{Lane: lane, Shared: true})
		} else if i == 0 {
			row.Outgoing = true
			g.lanes[row.Lane] = parent
		} else {
			g.appendLink(&row, Link{Lane: g.reserve(parent)})
		}
	}
	if !row.Outgoing {
		g.lanes[row.Lane] = ""
	}
	return row
}
