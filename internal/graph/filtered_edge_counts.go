package graph

// FilteredEdgeCounter counts edges under the adjacency exclusions of a
// composed reader, so an adjacency wrapper can answer degree and total counts
// without loading the edges. Overlays omit this capability: their counts come
// from the overlaid adjacency.
type FilteredEdgeCounter interface {
	// NodeDegreeCountsFiltered is NodeDegreeAggregator.NodeDegreeCounts over
	// the edges filter allows.
	NodeDegreeCountsFiltered(ids []string, usageKinds []EdgeKind, filter OutlineEdgeFilter) ([]NodeDegreeRow, error)
	// EdgeCountWithinFiltered counts the edges filter allows whose endpoints
	// are both in ids. A repeated id counts once.
	EdgeCountWithinFiltered(ids []string, filter OutlineEdgeFilter) (int, error)
}

var _ FilteredEdgeCounter = (*Graph)(nil)

// NodeDegreeCountsFiltered is the in-memory reference implementation.
func (g *Graph) NodeDegreeCountsFiltered(ids []string, usageKinds []EdgeKind, filter OutlineEdgeFilter) ([]NodeDegreeRow, error) {
	usage := make(map[EdgeKind]bool, len(usageKinds))
	for _, kind := range usageKinds {
		usage[kind] = true
	}
	seen := make(map[string]bool, len(ids))
	out := make([]NodeDegreeRow, 0, len(ids))
	for _, id := range ids {
		if id == "" || seen[id] || g.GetNode(id) == nil {
			continue
		}
		seen[id] = true
		row := NodeDegreeRow{NodeID: id}
		for _, e := range g.GetInEdges(id) {
			if g.filterAllows(filter, e) {
				row.InCount++
				if usage[e.Kind] {
					row.UsageInCount++
				}
			}
		}
		for _, e := range g.GetOutEdges(id) {
			if g.filterAllows(filter, e) {
				row.OutCount++
			}
		}
		out = append(out, row)
	}
	return out, nil
}

// EdgeCountWithinFiltered is the in-memory reference implementation.
func (g *Graph) EdgeCountWithinFiltered(ids []string, filter OutlineEdgeFilter) (int, error) {
	within := make(map[string]bool, len(ids))
	for _, id := range ids {
		within[id] = true
	}
	total := 0
	for id := range within {
		for _, e := range g.GetOutEdges(id) {
			if within[e.To] && g.filterAllows(filter, e) {
				total++
			}
		}
	}
	return total, nil
}

func (g *Graph) filterAllows(filter OutlineEdgeFilter, e *Edge) bool {
	return e != nil && filter.Allows(e, g.GetNode(e.From), g.GetNode(e.To))
}
