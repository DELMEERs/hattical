package snapshot

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/DELMEERs/hattical/internal/collector"
	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/security"
	"io"
	"time"
)

const SchemaVersion = 1
const MaxImportBytes = 64 << 20

type Snapshot struct {
	VulnerabilityCheck *security.Result   `json:"vulnerability_check,omitempty"`
	ID                 string             `json:"id"`
	StartedAt          time.Time          `json:"started_at"`
	FinishedAt         time.Time          `json:"finished_at"`
	SchemaVersion      int                `json:"schema_version"`
	Synthetic          bool               `json:"synthetic"`
	Collectors         []collector.Report `json:"collectors"`
	Complete           bool               `json:"complete"`
	Graph              graph.Document     `json:"graph"`
}

func New(g *graph.Graph, reports []collector.Report, start time.Time) (Snapshot, error) {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return Snapshot{}, err
	}
	s := Snapshot{ID: hex.EncodeToString(id[:]), StartedAt: start.UTC(), FinishedAt: time.Now().UTC(), SchemaVersion: SchemaVersion, Collectors: reports, Complete: true, Graph: g.Document()}
	for _, r := range reports {
		s.Complete = s.Complete && r.Complete
	}
	return s, s.Validate()
}
func (s Snapshot) Validate() error {
	if s.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported snapshot schema %d", s.SchemaVersion)
	}
	if s.ID == "" || s.StartedAt.IsZero() || s.FinishedAt.Before(s.StartedAt) {
		return fmt.Errorf("invalid snapshot identity or time")
	}
	complete := true
	for _, r := range s.Collectors {
		if r.Name == "" || r.Version == "" {
			return fmt.Errorf("invalid collector report")
		}
		complete = complete && r.Complete
	}
	if s.Complete != complete {
		return fmt.Errorf("inconsistent completeness")
	}
	if len(s.Graph.Nodes) > 100000 || len(s.Graph.Edges) > 500000 || len(s.Graph.Evidence) > 500000 {
		return fmt.Errorf("snapshot too large")
	}
	g, err := graph.From(s.Graph)
	if err != nil {
		return err
	}
	if s.VulnerabilityCheck != nil {
		seen := map[string]bool{}
		for _, m := range s.VulnerabilityCheck.Matches {
			n, ok := g.Node(m.ModuleID)
			if !ok || n.Type != graph.Module || m.CheckedAt.IsZero() || seen[m.ModuleID] {
				return fmt.Errorf("invalid vulnerability check")
			}
			seen[m.ModuleID] = true
			for _, v := range m.Vulnerabilities {
				if v.ID == "" {
					return fmt.Errorf("invalid advisory ID")
				}
			}
		}
		for _, id := range s.VulnerabilityCheck.Skipped {
			n, ok := g.Node(id)
			if !ok || n.Type != graph.Module {
				return fmt.Errorf("invalid skipped module")
			}
		}
	}
	return nil
}
func Decode(r io.Reader) (Snapshot, error) {
	var s Snapshot
	b, err := io.ReadAll(io.LimitReader(r, MaxImportBytes+1))
	if err != nil {
		return s, err
	}
	if len(b) > MaxImportBytes {
		return s, fmt.Errorf("import exceeds 64 MiB")
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(&s); err != nil {
		return s, err
	}
	var extra any
	if err = d.Decode(&extra); err != io.EOF {
		return s, fmt.Errorf("trailing JSON data")
	}
	if err = s.Validate(); err != nil {
		return s, err
	}
	g, err := graph.From(s.Graph)
	if err != nil {
		return s, err
	}
	s.Graph = g.Document()
	return s, nil
}

type Changes struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Changed []string `json:"changed"`
}
type Diff struct {
	Nodes            Changes `json:"nodes"`
	Edges            Changes `json:"edges"`
	Evidence         Changes `json:"evidence"`
	RemovalConfirmed bool    `json:"removal_confirmed"`
	Note             string  `json:"note"`
}

func changes[T any](a, b []T, id func(T) string, normalize func(T) T) Changes {
	r := Changes{[]string{}, []string{}, []string{}}
	am, bm := map[string]T{}, map[string]T{}
	for _, x := range a {
		am[id(x)] = normalize(x)
	}
	for _, x := range b {
		bm[id(x)] = normalize(x)
	}
	for k, v := range bm {
		old, ok := am[k]
		if !ok {
			r.Added = append(r.Added, k)
		} else if !graph.Equal(old, v) {
			r.Changed = append(r.Changed, k)
		}
	}
	for k := range am {
		if _, ok := bm[k]; !ok {
			r.Removed = append(r.Removed, k)
		}
	}
	sortStrings(r.Added)
	sortStrings(r.Removed)
	sortStrings(r.Changed)
	return r
}
func Compare(a, b Snapshot) Diff {
	return Diff{Nodes: changes(a.Graph.Nodes, b.Graph.Nodes, func(n graph.Node) string { return n.ID }, func(n graph.Node) graph.Node { n.Evidence = nil; return n }), Edges: changes(a.Graph.Edges, b.Graph.Edges, func(e graph.Edge) string { return e.ID }, func(e graph.Edge) graph.Edge { e.Evidence = nil; return e }), Evidence: evidenceChanges(a, b), RemovalConfirmed: false, Note: "Removed means not observed in the second snapshot; disappearance is not proven, even for a complete best-effort collection."}
}
