package security_test

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/DELMEERs/hattical/internal/demo"
	"github.com/DELMEERs/hattical/internal/graph"
	"github.com/DELMEERs/hattical/internal/security"
	"github.com/DELMEERs/hattical/internal/storage"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestPrivacyBatchPaginationAndCache(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/querybatch" {
			t.Error(r.URL)
		}
		var body struct {
			Queries []struct {
				Package struct {
					Name string `json:"name"`
				} `json:"package"`
				PageToken string `json:"page_token"`
			} `json:"queries"`
		}
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if len(body.Queries) != 1 || body.Queries[0].Package.Name != "example.org/public" {
			t.Error("private module disclosed", body)
		}
		if body.Queries[0].PageToken == "" {
			fmt.Fprint(w, `{"results":[{"vulns":[{"id":"TEST-1"}],"next_page_token":"page2"}]}`)
		} else {
			fmt.Fprint(w, `{"results":[{"vulns":[{"id":"TEST-2"}]}]}`)
		}
	}))
	defer server.Close()
	store, e := storage.Open(filepath.Join(t.TempDir(), "cache.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	c := security.Client{HTTP: server.Client(), BaseURL: server.URL, Cache: store}
	nodes := []graph.Node{{ID: "pub", Name: "example.org/public", Type: graph.Module, Metadata: graph.Metadata{Ecosystem: "Go", Version: "v1.0.0"}}, {ID: "private", Name: "corp/private", Type: graph.Module, Metadata: graph.Metadata{Ecosystem: "Go", Version: "v1.0.0"}}}
	ctx := context.Background()
	r, e := c.Check(ctx, nodes, true, nil)
	if e != nil || calls.Load() != 0 || len(r.Skipped) != 2 {
		t.Fatal(r, e)
	}
	r, e = c.Check(ctx, nodes, false, []string{"example.org/public"})
	if e != nil || calls.Load() != 0 {
		t.Fatal(r, e)
	}
	r, e = c.Check(ctx, nodes, true, []string{"example.org/public"})
	if e != nil || len(r.Matches) != 1 || len(r.Matches[0].Vulnerabilities) != 2 || calls.Load() != 2 {
		t.Fatal(r, e, calls.Load())
	}
	r, e = c.Check(ctx, nodes, false, []string{"example.org/public"})
	if e != nil || !r.Matches[0].Cached || calls.Load() != 2 {
		t.Fatal(r, e)
	}
}
func TestRetryErrorAndApply(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(503) }))
	defer server.Close()
	c := security.Client{HTTP: server.Client(), BaseURL: server.URL}
	n := graph.Node{ID: "module", Name: "example.org/lib", Type: graph.Module, Metadata: graph.Metadata{Ecosystem: "Go", Version: "v1.0.0"}}
	if _, e := c.Check(context.Background(), []graph.Node{n}, true, []string{n.Name}); e == nil || calls.Load() != 3 {
		t.Fatal(e, calls.Load())
	}
	s, e := demo.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	g, e := graph.From(s.Graph)
	if e != nil {
		t.Fatal(e)
	}
	r := security.Result{Matches: []security.Match{{ModuleID: "demo:module", CheckedAt: s.StartedAt, Vulnerabilities: []security.Advisory{{ID: "TEST-1"}}}}}
	if e = security.Apply(g, r); e != nil {
		t.Fatal(e)
	}
	if e = g.Validate(); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e = c.Check(ctx, []graph.Node{n}, true, []string{n.Name}); e == nil {
		t.Fatal("cancellation ignored")
	}
}

func TestReconcileClearedMatch(t *testing.T) {
	s, e := demo.Snapshot()
	if e != nil {
		t.Fatal(e)
	}
	g, e := graph.From(s.Graph)
	if e != nil {
		t.Fatal(e)
	}
	next, e := security.Reconcile(g, security.Result{Matches: []security.Match{{ModuleID: "demo:dependency", CheckedAt: s.StartedAt, Vulnerabilities: []security.Advisory{}}}})
	if e != nil {
		t.Fatal(e)
	}
	if _, ok := next.Node("demo:vulnerability"); ok {
		t.Fatal("cleared advisory retained")
	}
	if _, ok := g.Node("demo:vulnerability"); !ok {
		t.Fatal("original mutated")
	}
}
