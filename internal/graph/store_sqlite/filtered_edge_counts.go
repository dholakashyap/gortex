package store_sqlite

import (
	"database/sql"
	"encoding/json"

	"github.com/zzet/gortex/internal/graph"
)

var _ graph.FilteredEdgeCounter = (*Store)(nil)

// NodeDegreeCountsFiltered counts under the same exclusions as the filtered
// outline, without decoding an edge. The keys of excluded nodes are read once
// per statement; few nodes have an excluded kind.
func (s *Store) NodeDegreeCountsFiltered(ids []string, usageKinds []graph.EdgeKind, filter graph.OutlineEdgeFilter) ([]graph.NodeDegreeRow, error) {
	uniq := dedupeNonEmpty(ids)
	if len(uniq) == 0 {
		return nil, nil
	}
	_, usageArgs := aggDedupeEdgeKinds(usageKinds)
	inSQL, inArgs := s.filteredDegreeSQL("to_key", "from_key", ` INDEXED BY edges_by_to`, nil, filter)
	outSQL, outArgs := s.filteredDegreeSQL("from_key", "to_key", ` INDEXED BY edges_by_from`, nil, filter)
	usageSQL := `0`
	var usageBind []any
	if len(usageArgs) > 0 {
		usageSQL, usageBind = s.filteredDegreeSQL("to_key", "from_key", ` INDEXED BY edges_by_to`, usageArgs, filter)
	}
	out := make([]graph.NodeDegreeRow, 0, len(uniq))
	for start := 0; start < len(uniq); start += lookupChunkSize {
		chunk := uniq[start:min(start+lookupChunkSize, len(uniq))]
		args := append([]any(nil), inArgs...)
		args = append(args, outArgs...)
		args = append(args, usageBind...)
		args = append(args, toAnyArgs(chunk)...)
		args = append(args, s.viewGen)
		query := outlineQuery{
			sql: `SELECT n.id, ` + inSQL + `, ` + outSQL + `, ` + usageSQL + `
		FROM nodes AS n WHERE n.id IN (` + inPlaceholders(len(chunk)) + `) AND n.view_gen = ?`,
			args: args,
		}
		if err := scanOutlineQuery(s.readContext(), s.readPool(), query, func(rows *sql.Rows) error {
			var row graph.NodeDegreeRow
			if err := rows.Scan(&row.NodeID, &row.InCount, &row.OutCount, &row.UsageInCount); err != nil {
				return err
			}
			out = append(out, row)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// filteredDegreeSQL counts the edges of node n whose own end is column own and
// whose other end is column peer.
func (s *Store) filteredDegreeSQL(own, peer, hint string, kinds []any, filter graph.OutlineEdgeFilter) (string, []any) {
	q := `(SELECT COUNT(*) FROM edges AS e` + hint + ` WHERE e.` + own + ` = (SELECT key FROM symbol_ids WHERE text = n.id) AND e.view_gen = ?`
	args := []any{s.viewGen}
	if len(kinds) > 0 {
		q += ` AND e.kind IN (` + inPlaceholders(len(kinds)) + `)`
		args = append(args, kinds...)
	}
	edgeSQL, edgeArgs := outlineEdgePredicate(filter, "n", "")
	q += edgeSQL
	args = append(args, edgeArgs...)
	if len(filter.ExcludeNodeKinds) > 0 {
		data, _ := json.Marshal(filter.ExcludeNodeKinds)
		q += ` AND e.` + peer + ` NOT IN (SELECT known.key FROM nodes AS hidden INDEXED BY nodes_by_kind
			CROSS JOIN symbol_ids AS known ON known.text = hidden.id
			WHERE hidden.view_gen = ? AND hidden.kind IN (SELECT CAST(value AS TEXT) FROM json_each(?)))`
		args = append(args, s.viewGen, string(data))
	}
	viaSQL, viaArgs := outlineViaPredicate(filter.ExcludeVia)
	return q + viaSQL + `)`, append(args, viaArgs...)
}

// EdgeCountWithinFiltered resolves ids to their keys once and counts over the
// outgoing-edge index, as the filtered outline does for a node scope.
func (s *Store) EdgeCountWithinFiltered(ids []string, filter graph.OutlineEdgeFilter) (int, error) {
	uniq := dedupeNonEmpty(ids)
	if len(uniq) == 0 {
		return 0, nil
	}
	data, err := json.Marshal(uniq)
	if err != nil {
		return 0, err
	}
	// Both ends of a counted edge are in the set, so excluded node kinds leave
	// it here and need no check per edge.
	q := `WITH within AS MATERIALIZED (
		SELECT known.key FROM json_each(?) AS wanted
		CROSS JOIN symbol_ids AS known ON known.text = CAST(wanted.value AS TEXT)`
	args := []any{string(data)}
	if len(filter.ExcludeNodeKinds) > 0 {
		kinds, _ := json.Marshal(filter.ExcludeNodeKinds)
		q += ` WHERE NOT EXISTS (SELECT 1 FROM nodes AS n WHERE n.id = known.text AND n.view_gen = ?
			AND n.kind IN (SELECT CAST(value AS TEXT) FROM json_each(?)))`
		args = append(args, s.viewGen, string(kinds))
	}
	edgeSQL, edgeArgs := outlineEdgePredicate(graph.OutlineEdgeFilter{ExcludeKinds: filter.ExcludeKinds, ExcludeNodeIDs: filter.ExcludeNodeIDs}, "", "")
	viaSQL, viaArgs := outlineViaPredicate(filter.ExcludeVia)
	q += `)
		SELECT COUNT(*) FROM within AS source
		CROSS JOIN edges AS e INDEXED BY edges_by_from ON e.from_key = source.key AND e.view_gen = ?
		WHERE 1` + edgeSQL + ` AND +e.to_key IN (SELECT key FROM within)` + viaSQL
	args = append(args, s.viewGen)
	args = append(args, edgeArgs...)
	args = append(args, viaArgs...)
	total := 0
	err = scanOutlineQuery(s.readContext(), s.readPool(), outlineQuery{sql: q, args: args}, func(rows *sql.Rows) error {
		return rows.Scan(&total)
	})
	return total, err
}
