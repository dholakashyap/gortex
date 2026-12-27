package mcp

import "github.com/zzet/gortex/internal/graph"

var _ graph.NodeDegreeAggregator = (*contractCoreEdges)(nil)

// NodeDegreeCounts counts over the filtered adjacency. A selected backend that
// can apply the exclusions counts without loading an edge; composed and overlay
// readers count a batch of filtered edges at a time. Rows follow the order of
// ids, so a caller that cuts a ranking gets the same ties as from a loop.
func (r *contractCoreEdges) NodeDegreeCounts(ids []string, usageKinds []graph.EdgeKind) []graph.NodeDegreeRow {
	counter, ok := r.Reader.(graph.FilteredEdgeCounter)
	if !ok {
		return r.nodeDegreeCountsFromAdjacency(ids, usageKinds)
	}
	rows, err := counter.NodeDegreeCountsFiltered(ids, usageKinds, r.deadCodeFilter())
	recordContractCoreReadError(r.ctx, err)
	byID := make(map[string]graph.NodeDegreeRow, len(rows))
	for _, row := range rows {
		byID[row.NodeID] = row
	}
	out := rows[:0]
	for _, id := range ids {
		if row, found := byID[id]; found {
			out = append(out, row)
			delete(byID, id)
		}
	}
	return out
}

func (r *contractCoreEdges) nodeDegreeCountsFromAdjacency(ids []string, usageKinds []graph.EdgeKind) []graph.NodeDegreeRow {
	usage := make(map[graph.EdgeKind]bool, len(usageKinds))
	for _, kind := range usageKinds {
		usage[kind] = true
	}
	seen := make(map[string]bool, len(ids))
	out := make([]graph.NodeDegreeRow, 0, len(ids))
	for start := 0; start < len(ids); start += scopedEdgeCountBatch {
		if r.ctx != nil && r.ctx.Err() != nil {
			return out
		}
		batch := ids[start:min(start+scopedEdgeCountBatch, len(ids))]
		nodes := r.GetNodesByIDs(batch)
		in, outgoing := r.GetInEdgesByNodeIDs(batch), r.GetOutEdgesByNodeIDs(batch)
		for _, id := range batch {
			if nodes[id] == nil || seen[id] {
				continue
			}
			seen[id] = true
			row := graph.NodeDegreeRow{NodeID: id, InCount: len(in[id]), OutCount: len(outgoing[id])}
			for _, edge := range in[id] {
				if usage[edge.Kind] {
					row.UsageInCount++
				}
			}
			out = append(out, row)
		}
	}
	return out
}

// edgeCountWithin counts the filtered edges between ids on a selected backend
// that can apply the exclusions, and reports whether it could.
func (r *contractCoreEdges) edgeCountWithin(ids []string) (int, bool) {
	counter, ok := r.Reader.(graph.FilteredEdgeCounter)
	if !ok {
		return 0, false
	}
	total, err := counter.EdgeCountWithinFiltered(ids, r.deadCodeFilter())
	recordContractCoreReadError(r.ctx, err)
	return total, true
}
