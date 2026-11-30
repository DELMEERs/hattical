package storage

import (
	"context"
	"fmt"
)

// DesktopSummary supplies the snapshot status without transferring the graph.
type DesktopSummary struct {
	Summary
	Complete  bool `json:"complete"`
	Synthetic bool `json:"synthetic"`
}

func (s *Store) ListDesktop(ctx context.Context, offset, limit int) ([]DesktopSummary, error) {
	if offset < 0 || limit < 1 || limit > 1000 {
		return nil, fmt.Errorf("invalid pagination")
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, started_at, json_extract(CAST(payload AS TEXT), '$.complete'),
			json_extract(CAST(payload AS TEXT), '$.synthetic')
		FROM snapshots ORDER BY started_at DESC, id LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DesktopSummary{}
	for rows.Next() {
		var row DesktopSummary
		if err := rows.Scan(&row.ID, &row.StartedAt, &row.Complete, &row.Synthetic); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
