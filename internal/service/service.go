// Package service is the versioned, transport-independent interface shared by CLI and future GUI adapters.
package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/DELMEERs/hattical/internal/collector"
	"github.com/DELMEERs/hattical/internal/collector/software"
	"github.com/DELMEERs/hattical/internal/collector/system"
	"github.com/DELMEERs/hattical/internal/correlation"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/security"
	"github.com/DELMEERs/hattical/internal/snapshot"
	"github.com/DELMEERs/hattical/internal/storage"
	"github.com/DELMEERs/hattical/internal/xray"
	"io"
	"sync"
	"time"
)

const APIVersion = "1"

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }
func Wrap(err error) error {
	if err == nil {
		return nil
	}
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	code := "operation_failed"
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		code = "cancelled"
	}
	if errors.Is(err, sql.ErrNoRows) {
		code = "not_found"
	}
	return &Error{code, err.Error()}
}

type ScanRequest struct {
	ResolveCached bool          `json:"resolve_cached"`
	System        bool          `json:"system"`
	Project       string        `json:"project,omitempty"`
	Timeout       time.Duration `json:"timeout_ns"`
}
type Progress struct {
	Stage       string                 `json:"stage"`
	Completed   int                    `json:"completed"`
	Total       int                    `json:"total"`
	Diagnostics []collector.Diagnostic `json:"diagnostics"`
}
type Service struct {
	Store *storage.Store
	mu    sync.Mutex
	jobs  map[string]*job
}
type job struct {
	status JobStatus
	cancel context.CancelFunc
}
type JobStatus struct {
	ID         string   `json:"id"`
	State      string   `json:"state"`
	Progress   Progress `json:"progress"`
	SnapshotID string   `json:"snapshot_id,omitempty"`
	Error      *Error   `json:"error,omitempty"`
}

func New(store *storage.Store) *Service { return &Service{Store: store, jobs: map[string]*job{}} }
func (s *Service) Scan(ctx context.Context, r ScanRequest, progress func(Progress)) (snapshot.Snapshot, error) {
	if !r.System && r.Project == "" {
		return snapshot.Snapshot{}, &Error{"invalid_argument", "select at least one collector"}
	}
	if r.Timeout <= 0 {
		r.Timeout = 30 * time.Second
	}
	if r.Timeout > 5*time.Minute {
		return snapshot.Snapshot{}, &Error{"invalid_argument", "timeout exceeds five minutes"}
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	start := time.Now()
	collectors := []collector.Collector{}
	if r.System {
		collectors = append(collectors, system.Collector{})
	}
	if r.Project != "" {
		collectors = append(collectors, software.Collector{Project: r.Project, ResolveCached: r.ResolveCached})
	}
	results := []collector.Result{}
	for i, c := range collectors {
		if progress != nil {
			progress(Progress{Stage: c.Name(), Completed: i, Total: len(collectors), Diagnostics: []collector.Diagnostic{}})
		}
		result := c.Collect(ctx)
		results = append(results, result)
		if progress != nil {
			progress(Progress{Stage: c.Name(), Completed: i + 1, Total: len(collectors), Diagnostics: result.Report.Diagnostics})
		}
	}
	g, reports := correlation.Merge(results...)
	v, err := snapshot.New(g, reports, start)
	if err != nil {
		return v, Wrap(err)
	}
	if err = ctx.Err(); err != nil {
		return v, Wrap(err)
	}
	if err = s.Store.Save(ctx, v); err != nil {
		return v, Wrap(err)
	}
	return v, nil
}

// StartScan's parent context must live for the desired job lifetime. Completed jobs are retained up to 100 entries.
func (s *Service) StartScan(ctx context.Context, r ScanRequest) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.jobs) >= 100 {
		for id, j := range s.jobs {
			if j.status.State != "running" {
				delete(s.jobs, id)
				break
			}
		}
	}
	if len(s.jobs) >= 100 {
		return "", &Error{"resource_limit", "too many active scan jobs"}
	}
	id := evidence.ID("job", fmt.Sprint(time.Now().UnixNano()))
	ctx, cancel := context.WithCancel(ctx)
	j := &job{status: JobStatus{ID: id, State: "running", Progress: Progress{Diagnostics: []collector.Diagnostic{}}}, cancel: cancel}
	s.jobs[id] = j
	go func() {
		defer cancel()
		v, err := s.Scan(ctx, r, func(p Progress) { s.mu.Lock(); j.status.Progress = p; s.mu.Unlock() })
		s.mu.Lock()
		defer s.mu.Unlock()
		if err != nil {
			j.status.State = "failed"
			j.status.Error = Wrap(err).(*Error)
		} else {
			j.status.State = "complete"
			j.status.SnapshotID = v.ID
		}
	}()
	return id, nil
}
func (s *Service) ScanStatus(id string) (JobStatus, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return JobStatus{}, &Error{"not_found", "scan job not found"}
	}
	r := j.status
	r.Progress.Diagnostics = append([]collector.Diagnostic{}, r.Progress.Diagnostics...)
	if r.Error != nil {
		e := *r.Error
		r.Error = &e
	}
	return r, nil
}
func (s *Service) CancelScan(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return &Error{"not_found", "scan job not found"}
	}
	j.cancel()
	return nil
}
func (s *Service) Load(ctx context.Context, id string) (snapshot.Snapshot, error) {
	v, e := s.Store.Load(ctx, id)
	return v, Wrap(e)
}
func (s *Service) Snapshots(ctx context.Context, offset, limit int) ([]storage.Summary, error) {
	v, e := s.Store.List(ctx, offset, limit)
	return v, Wrap(e)
}
func (s *Service) DeleteSnapshot(ctx context.Context, id string) error {
	return Wrap(s.Store.Delete(ctx, id))
}
func (s *Service) Import(ctx context.Context, r io.Reader) (snapshot.Snapshot, error) {
	v, err := snapshot.Decode(r)
	if err != nil {
		return v, &Error{"invalid_import", err.Error()}
	}
	return v, Wrap(s.Store.Save(ctx, v))
}
func (s *Service) Export(ctx context.Context, id string, w io.Writer) error {
	v, err := s.Load(ctx, id)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return Wrap(enc.Encode(v))
}
func (s *Service) Graph(ctx context.Context, id string) (*graph.Graph, error) {
	v, err := s.Load(ctx, id)
	if err != nil {
		return nil, err
	}
	return graph.From(v.Graph)
}
func (s *Service) Nodes(ctx context.Context, id, text string, kind graph.Kind, offset, limit int) ([]graph.Node, error) {
	g, err := s.Graph(ctx, id)
	if err != nil {
		return nil, err
	}
	r, e := g.Search(text, kind, offset, limit)
	return r, Wrap(e)
}
func (s *Service) Edges(ctx context.Context, id string, offset, limit int) ([]graph.Edge, error) {
	if offset < 0 || limit < 1 || limit > 1000 {
		return nil, &Error{"invalid_argument", "invalid pagination"}
	}
	g, err := s.Graph(ctx, id)
	if err != nil {
		return nil, err
	}
	e := g.Document().Edges
	if offset >= len(e) {
		return []graph.Edge{}, nil
	}
	return e[offset:min(offset+limit, len(e))], nil
}

type Summary struct {
	Nodes     int  `json:"nodes"`
	Edges     int  `json:"edges"`
	Evidence  int  `json:"evidence"`
	Complete  bool `json:"complete"`
	Synthetic bool `json:"synthetic"`
}

func (s *Service) Summary(ctx context.Context, id string) (Summary, error) {
	v, e := s.Load(ctx, id)
	return Summary{len(v.Graph.Nodes), len(v.Graph.Edges), len(v.Graph.Evidence), v.Complete, v.Synthetic}, e
}
func (s *Service) Inspect(ctx context.Context, sid, id string) (xray.Inspection, error) {
	g, e := s.Graph(ctx, sid)
	if e != nil {
		return xray.Inspection{}, e
	}
	r, e := (xray.Engine{G: g}).Inspect(id)
	return r, Wrap(e)
}
func (s *Service) Query(ctx context.Context, sid, mode, a, b string, q graph.Query) (graph.Walk, error) {
	g, e := s.Graph(ctx, sid)
	if e != nil {
		return graph.Walk{}, e
	}
	engine := xray.Engine{G: g}
	var r graph.Walk
	switch mode {
	case "expand":
		r, e = engine.Expand(a, q)
	case "impact":
		r, e = engine.Impact(a, q)
	case "trace":
		r, e = engine.Trace(a, b, q)
	default:
		return r, &Error{"invalid_argument", "unknown query mode"}
	}
	return r, Wrap(e)
}
func (s *Service) Subgraph(ctx context.Context, sid, id string, q graph.Query) (graph.Document, bool, error) {
	g, e := s.Graph(ctx, sid)
	if e != nil {
		return graph.Document{}, false, e
	}
	return g.Subgraph(id, q)
}
func (s *Service) Evidence(ctx context.Context, sid, id string) (evidence.Evidence, error) {
	g, e := s.Graph(ctx, sid)
	if e != nil {
		return evidence.Evidence{}, e
	}
	p, ok := g.Evidence(id)
	if !ok {
		return p, &Error{"not_found", "evidence not found"}
	}
	return p, nil
}
func (s *Service) Explain(ctx context.Context, sid, a, b string) (xray.Explanation, error) {
	g, e := s.Graph(ctx, sid)
	if e != nil {
		return xray.Explanation{}, e
	}
	r, e := (xray.Engine{G: g}).Explain(a, b)
	return r, Wrap(e)
}
func (s *Service) Diff(ctx context.Context, a, b string) (snapshot.Diff, error) {
	x, err := s.Load(ctx, a)
	if err != nil {
		return snapshot.Diff{}, err
	}
	y, err := s.Load(ctx, b)
	if err != nil {
		return snapshot.Diff{}, err
	}
	return snapshot.Compare(x, y), nil
}
func (s *Service) Refresh(ctx context.Context, sid string, online bool, public []string) (snapshot.Snapshot, security.Result, error) {
	v, err := s.Load(ctx, sid)
	if err != nil {
		return v, security.Result{}, err
	}
	g, err := graph.From(v.Graph)
	if err != nil {
		return v, security.Result{}, err
	}
	client := security.Client{Cache: s.Store}
	result, err := client.Check(ctx, v.Graph.Nodes, online, public)
	if err != nil {
		return v, result, Wrap(err)
	}
	if g, err = security.Reconcile(g, result); err != nil {
		return v, result, Wrap(err)
	}
	updated, err := snapshot.New(g, v.Collectors, time.Now())
	if err != nil {
		return v, result, Wrap(err)
	}
	updated.Synthetic = v.Synthetic
	updated.VulnerabilityCheck = &result
	return updated, result, Wrap(s.Store.Save(ctx, updated))
}
