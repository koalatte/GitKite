// Package graph converts topologically ordered commits to independent row segments.
package graph

type Link struct {
	Lane  int
	Above bool
}

type Row struct {
	Lane                      int
	Incoming, Outgoing, Merge bool
	Through                   []int
	Links                     []Link
}

// Layout keeps the expected parent ID for each active column across page boundaries.
type Layout struct{ lanes []string }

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
			row.Through = append(row.Through, lane)
			continue
		}
		if row.Lane < 0 {
			row.Lane = lane
			row.Incoming = true
		} else {
			row.Links = append(row.Links, Link{Lane: lane, Above: true})
		}
		g.lanes[lane] = ""
	}
	if row.Lane < 0 {
		row.Lane = g.reserve(id)
		g.lanes[row.Lane] = ""
	}
	if len(parents) > 0 {
		row.Outgoing = true
		g.lanes[row.Lane] = parents[0]
		for _, parent := range parents[1:] {
			row.Links = append(row.Links, Link{Lane: g.reserve(parent)})
		}
	}
	return row
}
