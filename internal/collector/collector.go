// Package collector defines cancellable collectors and partial-result diagnostics.
package collector

import (
	"context"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
	"time"
)

type Diagnostic struct {
	Collector string `json:"collector"`
	Code      string `json:"code"`
	Message   string `json:"message"`
}
type Report struct {
	Name        string       `json:"name"`
	Version     string       `json:"version"`
	Complete    bool         `json:"complete"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}
type Result struct {
	Graph  graph.Document `json:"graph"`
	Report Report         `json:"report"`
}
type Collector interface {
	Name() string
	Collect(context.Context) Result
}
type Builder struct {
	G      *graph.Graph
	Report Report
	At     time.Time
}

func New(name string) *Builder {
	return &Builder{G: graph.New(), Report: Report{Name: name, Version: "1", Complete: true, Diagnostics: []Diagnostic{}}, At: time.Now().UTC()}
}
func (b *Builder) Warn(code, message string) {
	b.Report.Complete = false
	b.Report.Diagnostics = append(b.Report.Diagnostics, Diagnostic{b.Report.Name, code, message})
}
func (b *Builder) Proof(source, method string, category evidence.Category, detail string) string {
	e := evidence.New(source, method, category, b.At, detail)
	if err := b.G.AddEvidence(e); err != nil {
		b.Warn("evidence", err.Error())
	}
	return e.ID
}
func (b *Builder) Node(n graph.Node) {
	if err := b.G.AddNode(n); err != nil {
		b.Warn("conflict", err.Error())
	}
}
func (b *Builder) Edge(a, c string, t graph.Relation, proof string) {
	if err := b.G.AddEdge(graph.Edge{Source: a, Target: c, Type: t, Evidence: []string{proof}}); err != nil {
		b.Warn("edge", err.Error())
	}
}
func (b *Builder) Result() Result { return Result{b.G.Document(), b.Report} }
