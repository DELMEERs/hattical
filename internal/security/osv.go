// Package security queries OSV only after explicit online consent and package allowlisting.
package security

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/DELMEERs/hattical/internal/collector"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
	"golang.org/x/mod/semver"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Cache interface {
	GetCache(context.Context, string) ([]byte, time.Time, error)
	PutCache(context.Context, string, []byte, time.Time) error
}
type Client struct {
	HTTP    *http.Client
	BaseURL string
	Cache   Cache
	TTL     time.Duration
}
type Package struct {
	Name      string `json:"name"`
	Ecosystem string `json:"ecosystem"`
}
type query struct {
	Package   Package `json:"package"`
	Version   string  `json:"version"`
	PageToken string  `json:"page_token,omitempty"`
}
type Advisory struct {
	ID       string `json:"id"`
	Modified string `json:"modified"`
}
type Match struct {
	ModuleID        string     `json:"module_id"`
	CheckedAt       time.Time  `json:"checked_at"`
	Cached          bool       `json:"cached"`
	Vulnerabilities []Advisory `json:"vulnerabilities"`
}
type Result struct {
	Matches     []Match                `json:"matches"`
	Skipped     []string               `json:"skipped"`
	Diagnostics []collector.Diagnostic `json:"diagnostics"`
}

func (c *Client) post(ctx context.Context, in, out any) error {
	data, err := json.Marshal(in)
	if err != nil {
		return err
	}
	base := c.BaseURL
	if base == "" {
		base = "https://api.osv.dev"
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/v1/querybatch", bytes.NewReader(data))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err == nil {
			b, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20+1))
			resp.Body.Close()
			if readErr != nil {
				return readErr
			}
			if len(b) > 8<<20 {
				return fmt.Errorf("OSV response too large")
			}
			if resp.StatusCode == 200 {
				return json.Unmarshal(b, out)
			}
			if resp.StatusCode != 429 && resp.StatusCode < 500 {
				return fmt.Errorf("OSV HTTP %d", resp.StatusCode)
			}
			err = fmt.Errorf("OSV HTTP %d", resp.StatusCode)
		}
		if attempt == 2 {
			return err
		}
		timer := time.NewTimer(time.Duration(attempt+1) * 100 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return fmt.Errorf("OSV request failed")
}

// Check requires an exact allowlist. Hostname-based guesses cannot reliably identify private modules.
func (c *Client) Check(ctx context.Context, nodes []graph.Node, online bool, public []string) (Result, error) {
	r := Result{Matches: []Match{}, Skipped: []string{}, Diagnostics: []collector.Diagnostic{}}
	allow := map[string]bool{}
	for _, p := range public {
		allow[p] = true
	}
	type pending struct {
		node graph.Node
		key  string
		q    query
	}
	todo := []pending{}
	ttl := c.TTL
	if ttl == 0 {
		ttl = 24 * time.Hour
	}
	for _, n := range nodes {
		if n.Type != graph.Module {
			continue
		}
		if !allow[n.Name] || n.Metadata.Ecosystem != "Go" || !semver.IsValid(n.Metadata.Version) || n.Metadata.Scope != "" {
			r.Skipped = append(r.Skipped, n.ID)
			continue
		}
		key := evidence.ID("osv", n.Metadata.Ecosystem, n.Name, n.Metadata.Version)
		if c.Cache != nil {
			if b, at, err := c.Cache.GetCache(ctx, key); err == nil && time.Since(at) < ttl {
				var v []Advisory
				if json.Unmarshal(b, &v) == nil {
					r.Matches = append(r.Matches, Match{n.ID, at, true, v})
					continue
				}
			}
		}
		if !online {
			r.Skipped = append(r.Skipped, n.ID)
			continue
		}
		todo = append(todo, pending{n, key, query{Package: Package{n.Name, "Go"}, Version: n.Metadata.Version}})
	}
	for start := 0; start < len(todo); start += 100 {
		end := min(start+100, len(todo))
		batch := todo[start:end]
		queries := []query{}
		for _, p := range batch {
			queries = append(queries, p.q)
		}
		all := make([][]Advisory, len(batch))
		active := make([]int, len(batch))
		for i := range active {
			active[i] = i
		}
		done := false
		for page := 0; page < 100; page++ {
			var response struct {
				Results []struct {
					Vulns []Advisory `json:"vulns"`
					Next  string     `json:"next_page_token"`
				} `json:"results"`
			}
			if err := c.post(ctx, struct {
				Queries []query `json:"queries"`
			}{queries}, &response); err != nil {
				return r, err
			}
			if len(response.Results) != len(active) {
				return r, fmt.Errorf("OSV result count mismatch")
			}
			nextQueries := []query{}
			nextActive := []int{}
			for i, result := range response.Results {
				idx := active[i]
				all[idx] = append(all[idx], result.Vulns...)
				if result.Next != "" {
					q := queries[i]
					q.PageToken = result.Next
					nextQueries = append(nextQueries, q)
					nextActive = append(nextActive, idx)
				}
			}
			queries, active = nextQueries, nextActive
			done = len(active) == 0
			if done {
				break
			}
		}
		if !done {
			return r, fmt.Errorf("OSV pagination limit exceeded")
		}
		at := time.Now().UTC()
		for i, p := range batch {
			v := all[i]
			if v == nil {
				v = []Advisory{}
			}
			for _, a := range v {
				if a.ID == "" {
					return r, fmt.Errorf("OSV returned empty advisory ID")
				}
			}
			if c.Cache != nil {
				b, err := json.Marshal(v)
				if err != nil {
					return r, err
				}
				if err = c.Cache.PutCache(ctx, p.key, b, at); err != nil {
					return r, err
				}
			}
			r.Matches = append(r.Matches, Match{p.node.ID, at, false, v})
		}
	}
	return r, nil
}
func Apply(g *graph.Graph, r Result) error {
	for _, m := range r.Matches {
		for _, v := range m.Vulnerabilities {
			source := "https://osv.dev/vulnerability/" + url.PathEscape(v.ID)
			p := evidence.New(source, "OSV package/version query", evidence.Declared, m.CheckedAt, "known advisory match; exploitability and code reachability unknown")
			if err := g.AddEvidence(p); err != nil {
				return err
			}
			id := evidence.ID("vulnerability", v.ID)
			if err := g.AddNode(graph.Node{ID: id, Type: graph.Vulnerability, Name: v.ID, Metadata: graph.Metadata{URL: source, Applicability: "unknown"}, Evidence: []string{p.ID}}); err != nil {
				return err
			}
			if err := g.AddEdge(graph.Edge{Source: m.ModuleID, Target: id, Type: graph.AffectedBy, Evidence: []string{p.ID}}); err != nil {
				return err
			}
		}
	}
	return nil
}

// Reconcile replaces advisory edges only for successfully checked modules.
// Older immutable snapshots retain the earlier observations.
func Reconcile(g *graph.Graph, r Result) (*graph.Graph, error) {
	checked := map[string]bool{}
	for _, m := range r.Matches {
		checked[m.ModuleID] = true
	}
	d := g.Document()
	edges := []graph.Edge{}
	referenced := map[string]bool{}
	for _, e := range d.Edges {
		if e.Type == graph.AffectedBy && checked[e.Source] {
			continue
		}
		edges = append(edges, e)
		referenced[e.Target] = true
		referenced[e.Source] = true
	}
	nodes := []graph.Node{}
	for _, n := range d.Nodes {
		if n.Type == graph.Vulnerability && !referenced[n.ID] {
			continue
		}
		nodes = append(nodes, n)
	}
	d.Nodes, d.Edges = nodes, edges
	next, err := graph.From(d)
	if err != nil {
		return nil, err
	}
	if err = Apply(next, r); err != nil {
		return nil, err
	}
	return next, nil
}
