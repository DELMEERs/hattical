package cli

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/service"
)

// AmbiguousNodeError lists matching candidates when a human query matches multiple graph nodes.
type AmbiguousNodeError struct {
	Query      string
	Candidates []graph.Node
}

func (e *AmbiguousNodeError) Error() string {
	parts := make([]string, 0, min(len(e.Candidates), 5))
	for i, c := range e.Candidates {
		if i >= 5 {
			parts = append(parts, fmt.Sprintf("+%d more", len(e.Candidates)-5))
			break
		}
		detail := nodeDetail(c)
		if detail != "" {
			parts = append(parts, fmt.Sprintf("%s (%s, %s)", shortID(c.ID), c.Type, detail))
		} else {
			parts = append(parts, fmt.Sprintf("%s (%s)", shortID(c.ID), c.Type))
		}
	}
	return fmt.Sprintf("multiple nodes match %q: %s", sanitize(e.Query), strings.Join(parts, "; "))
}

func resolveSnapshotID(ctx context.Context, s *service.Service, raw string) (string, error) {
	q := strings.TrimSpace(raw)
	switch strings.ToLower(q) {
	case "", "latest", "last", "head":
		return "", nil
	case "demo", "synthetic":
		return "synthetic-demo-v1", nil
	case "prev", "previous", "~1", "head~1":
		rows, err := s.Snapshots(ctx, 0, 2)
		if err != nil {
			return "", err
		}
		if len(rows) < 2 {
			return "", &service.Error{Code: "not_found", Message: "no previous snapshot available yet"}
		}
		return rows[1].ID, nil
	}

	clean := strings.TrimPrefix(q, "#")
	rows, err := s.Snapshots(ctx, 0, 1000)
	if err != nil {
		return q, nil
	}
	for _, row := range rows {
		if row.ID == q || row.ID == clean {
			return row.ID, nil
		}
	}
	lower := strings.ToLower(clean)
	var matches []string
	for _, row := range rows {
		if strings.HasPrefix(strings.ToLower(row.ID), lower) {
			matches = append(matches, row.ID)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return "", &service.Error{
			Code:    "invalid_argument",
			Message: fmt.Sprintf("ambiguous snapshot prefix %q (matches %s and %s)", sanitize(raw), shortID(matches[0]), shortID(matches[1])),
		}
	}
	return q, nil
}

func resolveDiffSnapshots(ctx context.Context, s *service.Service, args []string) (string, string, error) {
	switch len(args) {
	case 0:
		rows, err := s.Snapshots(ctx, 0, 2)
		if err != nil {
			return "", "", err
		}
		if len(rows) < 2 {
			return "", "", &service.Error{
				Code:    "invalid_argument",
				Message: "need at least two snapshots to compare (run 'hat' again to capture another snapshot)",
			}
		}
		return rows[1].ID, rows[0].ID, nil
	case 1:
		a, err := resolveSnapshotID(ctx, s, args[0])
		if err != nil {
			return "", "", err
		}
		rows, err := s.Snapshots(ctx, 0, 1)
		if err != nil {
			return "", "", err
		}
		if len(rows) == 0 {
			return "", "", &service.Error{Code: "not_found", Message: "no snapshots stored yet"}
		}
		return a, rows[0].ID, nil
	default:
		a, err := resolveSnapshotID(ctx, s, args[0])
		if err != nil {
			return "", "", err
		}
		b, err := resolveSnapshotID(ctx, s, args[1])
		if err != nil {
			return "", "", err
		}
		return a, b, nil
	}
}

// resolveNodeID resolves an exact ID, #short-hash, PID, module basename, or node name substring.
func resolveNodeID(g *graph.Graph, raw string) (string, error) {
	q := strings.TrimSpace(raw)
	if q == "" {
		return "", &service.Error{Code: "invalid_argument", Message: "target node name, PID, or ID is required"}
	}
	if _, ok := g.Node(q); ok {
		return q, nil
	}

	doc := g.Document()
	clean := strings.TrimPrefix(q, "#")
	lower := strings.ToLower(clean)

	// Optional "kind:query" filter (e.g., "project:hattical", "process:hat", "module:cobra").
	var kindFilter graph.Kind
	if idx := strings.IndexByte(clean, ':'); idx > 0 {
		prefix := clean[:idx]
		rest := strings.TrimSpace(clean[idx+1:])
		if prefix != "pid" && rest != "" {
			if k, ok := matchKindWord(prefix); ok {
				// Only apply as kind:name filter if it doesn't already prefix-match raw IDs like "process:8f3c".
				hasIDPrefix := false
				for _, n := range doc.Nodes {
					if strings.HasPrefix(strings.ToLower(n.ID), lower) {
						hasIDPrefix = true
						break
					}
				}
				if !hasIDPrefix {
					kindFilter = k
					q = rest
					clean = strings.TrimPrefix(rest, "#")
					lower = strings.ToLower(clean)
				}
			}
		}
	}
	candidates := doc.Nodes
	if kindFilter != "" {
		filtered := make([]graph.Node, 0, len(doc.Nodes))
		for _, n := range doc.Nodes {
			if n.Type == kindFilter {
				filtered = append(filtered, n)
			}
		}
		candidates = filtered
	}

	// 1. Explicit or numeric PID lookup (e.g., "1420" or "pid:1420").
	pidStr := ""
	explicitPID := false
	if strings.HasPrefix(lower, "pid:") || strings.HasPrefix(lower, "pid=") {
		pidStr = strings.TrimSpace(clean[4:])
		explicitPID = true
	} else if isDigits(clean) {
		pidStr = clean
	}
	if pidStr != "" {
		if pid, err := strconv.Atoi(pidStr); err == nil && pid > 0 {
			var pidMatches []graph.Node
			for _, n := range candidates {
				if n.Type == graph.Process && n.Metadata.PID == pid {
					pidMatches = append(pidMatches, n)
				}
			}
			if len(pidMatches) == 1 {
				return pidMatches[0].ID, nil
			}
			if len(pidMatches) > 1 {
				return "", &AmbiguousNodeError{Query: raw, Candidates: pidMatches}
			}
			if explicitPID {
				return "", &service.Error{Code: "not_found", Message: fmt.Sprintf("no process with PID %d in snapshot", pid)}
			}
		}
	}

	// 2. Full ID prefix or hash suffix prefix (e.g., "#8f3c2a" or "process:8f3c").
	var idMatches []graph.Node
	for _, n := range candidates {
		idLower := strings.ToLower(n.ID)
		if strings.HasPrefix(idLower, lower) {
			idMatches = append(idMatches, n)
			continue
		}
		if len(lower) >= 4 {
			if idx := strings.IndexByte(idLower, ':'); idx >= 0 && strings.HasPrefix(idLower[idx+1:], lower) {
				idMatches = append(idMatches, n)
			}
		}
	}
	if len(idMatches) == 1 {
		return idMatches[0].ID, nil
	}
	if len(idMatches) > 1 {
		return "", &AmbiguousNodeError{Query: raw, Candidates: idMatches}
	}

	// 3. Exact name match (case-sensitive, then case-insensitive).
	var exactCase, exactFold []graph.Node
	for _, n := range candidates {
		if n.Name == q {
			exactCase = append(exactCase, n)
		}
		if strings.EqualFold(n.Name, q) {
			exactFold = append(exactFold, n)
		}
	}
	if len(exactCase) == 1 {
		return exactCase[0].ID, nil
	}
	if len(exactFold) == 1 {
		return exactFold[0].ID, nil
	}
	if len(exactFold) > 1 {
		return "", &AmbiguousNodeError{Query: raw, Candidates: exactFold}
	}

	// 4. Last path segment match (e.g., "cobra" -> "github.com/spf13/cobra").
	var baseMatches []graph.Node
	for _, n := range candidates {
		base := path.Base(strings.ReplaceAll(n.Name, "\\", "/"))
		if strings.EqualFold(base, q) {
			baseMatches = append(baseMatches, n)
		}
	}
	if len(baseMatches) == 1 {
		return baseMatches[0].ID, nil
	}

	// 5. Substring match across node name or path.
	var subMatches []graph.Node
	for _, n := range candidates {
		if strings.Contains(strings.ToLower(n.Name), lower) ||
			(n.Metadata.Path != "" && strings.Contains(strings.ToLower(n.Metadata.Path), lower)) {
			subMatches = append(subMatches, n)
		}
	}
	if len(subMatches) == 1 {
		return subMatches[0].ID, nil
	}
	if len(subMatches) > 1 {
		return "", &AmbiguousNodeError{Query: raw, Candidates: subMatches}
	}

	return "", &service.Error{Code: "not_found", Message: fmt.Sprintf("node %q not found in snapshot", sanitize(raw))}
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
