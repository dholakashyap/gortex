package storetest

import (
	"reflect"
	"sort"
	"testing"

	"github.com/zzet/gortex/internal/graph"
)

// RunFilteredEdgeCounts compares the filtered counts with a loop that loads
// every edge and asks the filter about it.
func RunFilteredEdgeCounts(t *testing.T, factory Factory) {
	t.Helper()
	s := factory(t)
	counter, ok := s.(graph.FilteredEdgeCounter)
	if !ok {
		t.Skip("backend does not implement graph.FilteredEdgeCounter")
	}
	via := map[string]any{"via": "spring.Bean"}
	s.AddBatch([]*graph.Node{
		{ID: "a", Kind: graph.KindFunction, FilePath: "a.go"},
		{ID: "b", Kind: graph.KindFunction, FilePath: "b.go"},
		{ID: "idle", Kind: graph.KindFunction, FilePath: "b.go"},
		{ID: "table", Kind: graph.KindTable, FilePath: "schema.sql"},
		{ID: "contract", Kind: graph.KindContract, FilePath: "api.yaml"},
		{ID: "config", Kind: graph.KindConfigKey, FilePath: "config.yaml"},
	}, []*graph.Edge{
		{From: "a", To: "b", Kind: graph.EdgeCalls},
		{From: "a", To: "b", Kind: graph.EdgeCalls, Line: 2, Meta: via},
		{From: "a", To: "b", Kind: graph.EdgeReferences, Meta: map[string]any{"via": "other"}},
		{From: "a", To: "a", Kind: graph.EdgeCalls},
		{From: "a", To: "missing", Kind: graph.EdgeCalls},
		{From: "missing", To: "b", Kind: graph.EdgeCalls},
		{From: "a", To: "table", Kind: graph.EdgeProvides}, // shared kind remains visible
		{From: "a", To: "contract", Kind: graph.EdgeProvides},
		{From: "contract", To: "b", Kind: graph.EdgeReferences},
		{From: "a", To: "config", Kind: graph.EdgeReadsConfig},
		{From: "a", To: "b", Kind: graph.EdgeMatches},
	})
	ids := []string{"b", "a", "a", "idle", "table", "contract", "config", "missing", ""}
	usage := []graph.EdgeKind{graph.EdgeCalls, graph.EdgeReferences}
	core := graph.OutlineEdgeFilter{
		ExcludeKinds:     []graph.EdgeKind{graph.EdgeMatches, graph.EdgeBridges, graph.EdgeHandlesRoute, graph.EdgeReadsConfig},
		ExcludeNodeKinds: []graph.NodeKind{graph.KindContract, graph.KindContractBridge, graph.KindConfigKey},
		ExcludeVia:       "spring.Bean",
	}
	byID := core
	byID.ExcludeNodeKinds, byID.ExcludeNodeIDs = nil, map[string]bool{"contract": true, "a": false}
	for name, filter := range map[string]graph.OutlineEdgeFilter{"none": {}, "core": core, "identities": byID} {
		t.Run(name, func(t *testing.T) {
			allowed := func(edges []*graph.Edge) (kept []*graph.Edge) {
				for _, e := range edges {
					if filter.Allows(e, s.GetNode(e.From), s.GetNode(e.To)) {
						kept = append(kept, e)
					}
				}
				return kept
			}
			within, wantTotal := map[string]bool{}, 0
			for _, id := range ids {
				within[id] = true
			}
			var want []graph.NodeDegreeRow
			for id := range within {
				out := allowed(s.GetOutEdges(id))
				for _, e := range out {
					if within[e.To] {
						wantTotal++
					}
				}
				if s.GetNode(id) == nil {
					continue
				}
				in := allowed(s.GetInEdges(id))
				row := graph.NodeDegreeRow{NodeID: id, InCount: len(in), OutCount: len(out)}
				for _, e := range in {
					if e.Kind == graph.EdgeCalls || e.Kind == graph.EdgeReferences {
						row.UsageInCount++
					}
				}
				want = append(want, row)
			}
			got, err := counter.NodeDegreeCountsFiltered(ids, usage, filter)
			if err != nil {
				t.Fatal(err)
			}
			for _, rows := range [][]graph.NodeDegreeRow{got, want} {
				sort.Slice(rows, func(i, j int) bool { return rows[i].NodeID < rows[j].NodeID })
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("degrees = %+v, want %+v", got, want)
			}
			total, err := counter.EdgeCountWithinFiltered(ids, filter)
			if err != nil {
				t.Fatal(err)
			}
			if total != wantTotal {
				t.Errorf("edges within = %d, want %d", total, wantTotal)
			}
		})
	}
}
