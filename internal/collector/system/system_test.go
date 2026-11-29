//go:build linux

package system

import (
	"context"
	"fmt"
	"github.com/DELMEERs/hattical/internal/graph"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stat(pid, ppid int, start string) string {
	return fmt.Sprintf("%d (worker (test)) S %d %s %s", pid, ppid, strings.Repeat("0 ", 17), start)
}
func TestParsers(t *testing.T) {
	pid, ppid, name, state, start, e := ParseStat(stat(22, 1, "123"))
	if e != nil || pid != 22 || ppid != 1 || name != "worker (test)" || state != "S" || start != "123" {
		t.Fatal(pid, ppid, name, state, start, e)
	}
	if _, _, _, _, _, e = ParseStat("bad"); e == nil {
		t.Fatal("bad stat")
	}
	for raw, want := range map[string]string{"0100007F:01BB": "127.0.0.1:443", "00000000000000000000000001000000:0050": "[::1]:80"} {
		got, e := DecodeAddress(raw)
		if e != nil || got != want {
			t.Fatal(got, want, e)
		}
	}
	if _, e := DecodeAddress("oops"); e == nil {
		t.Fatal("bad address")
	}
}
func TestFixtureAndPIDReuse(t *testing.T) {
	dir := t.TempDir()
	write := func(path, data string) {
		t.Helper()
		p := filepath.Join(dir, path)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("sys/kernel/random/boot_id", "fixture-boot")
	write("sys/kernel/hostname", "fixture-host")
	write("sys/kernel/osrelease", "fixture-linux")
	write("22/stat", stat(22, 0, "123"))
	if e := os.MkdirAll(filepath.Join(dir, "22/fd"), 0700); e != nil {
		t.Fatal(e)
	}
	a := (Collector{dir}).Collect(context.Background())
	write("22/stat", stat(22, 0, "124"))
	b := (Collector{dir}).Collect(context.Background())
	find := func(ns []graph.Node) string {
		for _, n := range ns {
			if n.Type == graph.Process {
				return n.ID
			}
		}
		return ""
	}
	if find(a.Graph.Nodes) == "" || find(a.Graph.Nodes) == find(b.Graph.Nodes) {
		t.Fatal("PID reuse")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if (Collector{dir}).Collect(ctx).Report.Complete {
		t.Fatal("cancel complete")
	}
}

func TestSocketsAndExecutableFixture(t *testing.T) {
	dir := t.TempDir()
	write := func(path, data string) {
		t.Helper()
		p := filepath.Join(dir, path)
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write("sys/kernel/random/boot_id", "socket-fixture")
	write("sys/kernel/hostname", "fixture")
	write("sys/kernel/osrelease", "fixture")
	write("1/stat", stat(1, 0, "100"))
	write("2/stat", stat(2, 1, "200"))
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	for _, pid := range []string{"1", "2"} {
		if e = os.MkdirAll(filepath.Join(dir, pid, "ns"), 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.MkdirAll(filepath.Join(dir, pid, "fd"), 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.Symlink("net:[fixture]", filepath.Join(dir, pid, "ns/net")); e != nil {
			t.Fatal(e)
		}
		if e = os.Symlink(exe, filepath.Join(dir, pid, "exe")); e != nil {
			t.Fatal(e)
		}
	}
	if e = os.Symlink("socket:[123]", filepath.Join(dir, "2/fd/7")); e != nil {
		t.Fatal(e)
	}
	for _, protocol := range []string{"tcp", "tcp6", "udp", "udp6"} {
		write("1/net/"+protocol, "header\n")
		write("2/net/"+protocol, "header\n")
	}
	row := "0: 0100007F:AAAA 0100007F:01BB 01 0:0 0:0 0 1000 0 123\n"
	write("1/net/tcp", "header\n"+row)
	write("2/net/tcp", "header\n"+row)
	r := (Collector{dir}).Collect(context.Background())
	if !r.Report.Complete {
		t.Fatal(r.Report)
	}
	counts := map[graph.Kind]int{}
	for _, n := range r.Graph.Nodes {
		counts[n.Type]++
	}
	if counts[graph.Connection] != 1 || counts[graph.Endpoint] != 1 || counts[graph.Binary] != 1 {
		t.Fatal(counts)
	}
	relations := map[graph.Relation]int{}
	for _, e := range r.Graph.Edges {
		relations[e.Type]++
	}
	if relations[graph.Opens] != 1 || relations[graph.Executes] != 2 || relations[graph.Spawns] != 1 {
		t.Fatal(relations)
	}
}
