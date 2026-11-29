// Package software reads Go manifests and binary build information without executing code.
package software

import (
	"bufio"
	"context"
	"debug/buildinfo"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/DELMEERs/hattical/internal/collector"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
	"golang.org/x/mod/modfile"
)

type Collector struct {
	Project       string
	ResolveCached bool
}

func (c Collector) Name() string { return "go-project" }
func ModuleID(path, version, scope string) string {
	return evidence.ID("module", "Go", path, version, scope)
}
func (c Collector) Collect(ctx context.Context) collector.Result {
	b := collector.New(c.Name())
	dir, err := filepath.Abs(c.Project)
	if err != nil {
		b.Warn("path", err.Error())
		return b.Result()
	}
	if err := ctx.Err(); err != nil {
		b.Warn("cancelled", err.Error())
		return b.Result()
	}
	data, err := readLimited(filepath.Join(dir, "go.mod"))
	if err != nil {
		b.Warn("manifest", err.Error())
		return b.Result()
	}
	f, err := modfile.Parse("go.mod", data, nil)
	if err != nil || f.Module == nil {
		b.Warn("manifest", "invalid go.mod syntax or missing module directive")
		return b.Result()
	}
	p := b.Proof(filepath.Join(dir, "go.mod"), "modfile.Parse", evidence.Declared, "requirements are declarations, not a resolved dependency graph")
	project := evidence.ID("project", dir)
	b.Node(graph.Node{ID: project, Type: graph.Project, Name: f.Module.Mod.Path, Metadata: graph.Metadata{Path: dir, Scope: "source"}, Evidence: []string{p}})
	sums := map[string]string{}
	if data, err := readLimited(filepath.Join(dir, "go.sum")); err == nil {
		scanner := bufio.NewScanner(strings.NewReader(string(data)))
		for scanner.Scan() {
			parts := strings.Fields(scanner.Text())
			if len(parts) != 3 {
				b.Warn("checksum", "malformed go.sum entry")
				continue
			}
			if !strings.HasSuffix(parts[1], "/go.mod") {
				sums[parts[0]+"@"+parts[1]] = parts[2]
			}
		}
		if err := scanner.Err(); err != nil {
			b.Warn("checksum", err.Error())
		}
	} else if !os.IsNotExist(err) {
		b.Warn("checksum", err.Error())
	}
	for _, r := range f.Require {
		if err := ctx.Err(); err != nil {
			b.Warn("cancelled", err.Error())
			break
		}
		path, version := r.Mod.Path, r.Mod.Version
		replacement := ""
		scope := ""
		for _, rep := range f.Replace {
			if rep.Old.Path == path && (rep.Old.Version == "" || rep.Old.Version == version) {
				replacement = rep.New.Path + "@" + rep.New.Version
				path, version = rep.New.Path, rep.New.Version
				if version == "" {
					scope = dir + ":" + path
				}
				break
			}
		}
		id := ModuleID(path, version, scope)
		b.Node(graph.Node{ID: id, Type: graph.Module, Name: path, Metadata: graph.Metadata{Path: path, Version: version, Ecosystem: "Go", Scope: scope}, Evidence: []string{p}})
		proofs := []string{p}
		if sums[path+"@"+version] != "" {
			proofs = append(proofs, b.Proof(filepath.Join(dir, "go.sum"), "checksum record", evidence.Declared, "checksum does not establish dependency membership"))
		}
		if err := b.G.AddEdge(graph.Edge{Source: project, Target: id, Type: graph.DependsOn, Evidence: proofs, Metadata: graph.Metadata{Indirect: r.Indirect, Replacement: replacement, Checksum: sums[path+"@"+version]}}); err != nil {
			b.Warn("edge", err.Error())
		}
	}
	if c.ResolveCached && ctx.Err() == nil {
		resolveCached(ctx, b, dir, project)
	}
	return b.Result()
}
func readLimited(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("manifest must be a regular file, not a symlink or special file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > 8<<20 {
		return nil, fmt.Errorf("manifest is not a regular file or exceeds 8 MiB")
	}
	data, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if len(data) > 8<<20 {
		return nil, fmt.Errorf("manifest exceeds 8 MiB")
	}
	return data, err
}

// AddBuildInfo reads an already opened executable, keeping identity tied to that file.
func AddBuildInfo(b *collector.Builder, binary, source string, f *os.File) {
	info, err := buildinfo.Read(f)
	if err != nil {
		return
	}
	AddInfo(b, binary, source, info)
}
func AddInfo(b *collector.Builder, binary, source string, info *debug.BuildInfo) {
	p := b.Proof(source, "debug/buildinfo.Read", evidence.Observed, "modules included in build; reachability unknown")
	mods := append([]*debug.Module{&info.Main}, info.Deps...)
	for _, m := range mods {
		scope := ""
		replacement := ""
		if m.Replace != nil {
			replacement = m.Replace.Path + "@" + m.Replace.Version
			m = m.Replace
		}
		if m.Path == "" {
			continue
		}
		if m.Version == "" || m.Version == "(devel)" {
			scope = binary
		}
		id := ModuleID(m.Path, m.Version, scope)
		b.Node(graph.Node{ID: id, Type: graph.Module, Name: m.Path, Metadata: graph.Metadata{Path: m.Path, Version: m.Version, Ecosystem: "Go", Scope: scope}, Evidence: []string{p}})
		if err := b.G.AddEdge(graph.Edge{Source: binary, Target: id, Type: graph.ContainsModule, Evidence: []string{p}, Metadata: graph.Metadata{Replacement: replacement}}); err != nil {
			b.Warn("edge", err.Error())
		}
	}
}
