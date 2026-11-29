// Package demo constructs an offline synthetic graph, never a claim about a real system.
package demo

import (
	"github.com/DELMEERs/hattical/internal/collector"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/snapshot"
	"time"
)

func Snapshot() (snapshot.Snapshot, error) {
	g := graph.New()
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p := evidence.New("synthetic fixture", "constructed demonstration", evidence.Declared, at, "SYNTHETIC: no real vulnerability or real host claim")
	if err := g.AddEvidence(p); err != nil {
		return snapshot.Snapshot{}, err
	}
	for _, n := range []graph.Node{{ID: "demo:host", Type: graph.Host, Name: "synthetic workstation"}, {ID: "demo:init", Type: graph.Process, Name: "synthetic init"}, {ID: "demo:process", Type: graph.Process, Name: "synthetic worker"}, {ID: "demo:binary", Type: graph.Binary, Name: "synthetic Go worker"}, {ID: "demo:module", Type: graph.Module, Name: "example.org/synthetic/lib", Metadata: graph.Metadata{Version: "v1.0.0", Ecosystem: "Go"}}, {ID: "demo:dependency", Type: graph.Module, Name: "example.org/synthetic/dep", Metadata: graph.Metadata{Version: "v2.0.0", Ecosystem: "Go"}}, {ID: "demo:vulnerability", Type: graph.Vulnerability, Name: "SYNTHETIC-0001", Metadata: graph.Metadata{Applicability: "unknown"}}, {ID: "demo:connection", Type: graph.Connection, Name: "synthetic TCP socket"}, {ID: "demo:endpoint", Type: graph.Endpoint, Name: "192.0.2.1:443"}, {ID: "demo:project", Type: graph.Project, Name: "synthetic project"}} {
		n.Metadata.Synthetic = true
		n.Evidence = []string{p.ID}
		if err := g.AddNode(n); err != nil {
			return snapshot.Snapshot{}, err
		}
	}
	for _, e := range []graph.Edge{{Source: "demo:host", Target: "demo:init", Type: graph.Runs}, {Source: "demo:host", Target: "demo:process", Type: graph.Runs}, {Source: "demo:init", Target: "demo:process", Type: graph.Spawns}, {Source: "demo:process", Target: "demo:binary", Type: graph.Executes}, {Source: "demo:binary", Target: "demo:module", Type: graph.ContainsModule}, {Source: "demo:module", Target: "demo:dependency", Type: graph.DependsOn}, {Source: "demo:dependency", Target: "demo:vulnerability", Type: graph.AffectedBy}, {Source: "demo:process", Target: "demo:connection", Type: graph.Opens}, {Source: "demo:connection", Target: "demo:endpoint", Type: graph.ConnectsTo}, {Source: "demo:project", Target: "demo:module", Type: graph.DependsOn}} {
		e.Evidence = []string{p.ID}
		if err := g.AddEdge(e); err != nil {
			return snapshot.Snapshot{}, err
		}
	}
	s := snapshot.Snapshot{ID: "synthetic-demo-v1", StartedAt: at, FinishedAt: at, SchemaVersion: 1, Synthetic: true, Complete: true, Collectors: []collector.Report{{Name: "synthetic", Version: "1", Complete: true, Diagnostics: []collector.Diagnostic{}}}, Graph: g.Document()}
	return s, s.Validate()
}
