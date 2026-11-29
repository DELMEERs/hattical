// Package correlation merges only identity-compatible observations.
package correlation

import (
	"github.com/DELMEERs/hattical/internal/collector"
	"github.com/DELMEERs/hattical/internal/graph"
)

func Merge(results ...collector.Result) (*graph.Graph, []collector.Report) {
	g := graph.New()
	reports := []collector.Report{}
	for _, r := range results {
		report := r.Report
		add := func(err error) {
			if err != nil {
				report.Complete = false
				report.Diagnostics = append(report.Diagnostics, collector.Diagnostic{Collector: report.Name, Code: "correlation_conflict", Message: err.Error()})
			}
		}
		for _, e := range r.Graph.Evidence {
			add(g.AddEvidence(e))
		}
		for _, n := range r.Graph.Nodes {
			add(g.AddNode(n))
		}
		for _, e := range r.Graph.Edges {
			add(g.AddEdge(e))
		}
		reports = append(reports, report)
	}
	return g, reports
}
