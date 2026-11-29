package software

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/DELMEERs/hattical/internal/collector"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

type cappedBuffer struct{ bytes.Buffer }

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > 8<<20 {
		return 0, fmt.Errorf("Go tool output exceeds 8 MiB")
	}
	return b.Buffer.Write(p)
}

// go mod graph and go list -m do not compile or execute project code. No fetching or toolchain download is permitted.
func runGo(ctx context.Context, dir string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	cmd.Env = []string{"GOENV=off", "GO111MODULE=on", "GOTOOLCHAIN=local", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOFLAGS=-mod=readonly", "GOTELEMETRY=off"}
	for _, key := range []string{"PATH", "HOME", "GOPATH", "GOMODCACHE", "GOCACHE", "TMPDIR"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	var out, diag cappedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &diag
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("offline Go metadata unavailable: %w: %s", err, strings.TrimSpace(diag.String()))
	}
	return out.Bytes(), nil
}

type selectedModule struct {
	Path, Version, Dir string
	Main               bool
	Replace            *selectedModule
}

func resolveCached(ctx context.Context, b *collector.Builder, dir, project string) {
	data, err := runGo(ctx, dir, "list", "-m", "-json", "all")
	if err != nil {
		b.Warn("offline_resolution", err.Error())
		return
	}
	mods := map[string]selectedModule{}
	d := json.NewDecoder(bytes.NewReader(data))
	for {
		var m selectedModule
		if err = d.Decode(&m); err == io.EOF {
			break
		} else if err != nil {
			b.Warn("offline_resolution", err.Error())
			return
		}
		mods[m.Path] = m
	}
	raw, err := runGo(ctx, dir, "mod", "graph")
	if err != nil {
		b.Warn("offline_resolution", err.Error())
		return
	}
	p := b.Proof(dir+"/go.mod + local module cache", "go list -m / go mod graph (offline, readonly)", evidence.Declared, "selected versions from the local Go toolchain; source requirements, not build membership")
	ids := map[string]string{}
	for path, m := range mods {
		if m.Main {
			ids[path] = project
			continue
		}
		if m.Replace != nil {
			m = *m.Replace
		}
		scope := ""
		if m.Version == "" {
			scope = dir + ":" + m.Path
		}
		id := ModuleID(m.Path, m.Version, scope)
		ids[path] = id
		b.Node(graph.Node{ID: id, Type: graph.Module, Name: m.Path, Metadata: graph.Metadata{Path: m.Path, Version: m.Version, Ecosystem: "Go", Scope: scope}, Evidence: []string{p}})
	}
	for _, line := range strings.Split(string(raw), "\n") {
		parts := strings.Fields(line)
		if len(parts) != 2 {
			continue
		}
		sourceParts := strings.SplitN(parts[0], "@", 2)
		a := sourceParts[0]
		selected, exists := mods[a]
		if !exists {
			continue
		}
		if !selected.Main && (len(sourceParts) != 2 || sourceParts[1] != selected.Version) {
			continue
		}
		z := strings.Split(parts[1], "@")[0]
		source, target := ids[a], ids[z]
		if source == "" || target == "" {
			continue
		}
		if err := b.G.AddEdge(graph.Edge{Source: source, Target: target, Type: graph.DependsOn, Evidence: []string{p}, Metadata: graph.Metadata{Scope: "resolved", Version: parts[1]}}); err != nil {
			b.Warn("offline_resolution", err.Error())
		}
	}
}
