//go:build linux

// Package system observes procfs. It never reads cmdline, environ, or traffic payloads.
package system

import (
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/DELMEERs/hattical/internal/collector"
	"github.com/DELMEERs/hattical/internal/collector/software"
	"github.com/DELMEERs/hattical/internal/evidence"
	"github.com/DELMEERs/hattical/internal/graph"
)

type Collector struct{ Proc string }

func (c Collector) Name() string { return "linux-system" }

type proc struct {
	pid, ppid                  int
	start, name, state, id, ns string
	sockets                    []string
}

func ParseStat(s string) (pid, ppid int, name, state, start string, err error) {
	l, r := strings.Index(s, "("), strings.LastIndex(s, ")")
	if l < 1 || r <= l {
		err = fmt.Errorf("invalid proc stat")
		return
	}
	pid, err = strconv.Atoi(strings.TrimSpace(s[:l]))
	if err != nil {
		return
	}
	name = s[l+1 : r]
	fields := strings.Fields(s[r+1:])
	if len(fields) < 20 {
		err = fmt.Errorf("short proc stat")
		return
	}
	state = fields[0]
	ppid, err = strconv.Atoi(fields[1])
	start = fields[19]
	if _, e := strconv.ParseUint(start, 10, 64); e != nil {
		err = e
	}
	return
}
func (c Collector) Collect(ctx context.Context) collector.Result {
	b := collector.New(c.Name())
	if runtime.GOOS != "linux" {
		b.Warn("unsupported", "system collector requires Linux")
		return b.Result()
	}
	root := c.Proc
	if root == "" {
		root = "/proc"
	}
	read := func(p string) string {
		data, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			b.Warn("unavailable", p+": "+err.Error())
			return ""
		}
		return strings.TrimSpace(string(data))
	}
	boot := read("sys/kernel/random/boot_id")
	if boot == "" {
		return b.Result()
	}
	hostName := read("sys/kernel/hostname")
	if hostName == "" {
		hostName = "local host"
	}
	host := evidence.ID("host", boot)
	proof := b.Proof(root, "procfs", evidence.Observed, "point-in-time best effort; namespaces and permissions limit visibility")
	b.Node(graph.Node{ID: host, Type: graph.Host, Name: hostName, Metadata: graph.Metadata{OS: runtime.GOOS, BootID: boot, Version: read("sys/kernel/osrelease")}, Evidence: []string{proof}})
	entries, err := os.ReadDir(root)
	if err != nil {
		b.Warn("procfs", err.Error())
		return b.Result()
	}
	procs := map[int]proc{}
	binaries := map[string]bool{}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			b.Warn("cancelled", err.Error())
			break
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid < 1 {
			continue
		}
		base := filepath.Join(root, entry.Name())
		stat, err := os.ReadFile(filepath.Join(base, "stat"))
		if err != nil {
			b.Warn("process_race", "process stat unavailable")
			continue
		}
		_, ppid, name, state, start, err := ParseStat(string(stat))
		if err != nil {
			b.Warn("parse", err.Error())
			continue
		}
		p := proc{pid: pid, ppid: ppid, name: name, state: state, start: start, id: evidence.ID("process", host, start, entry.Name())}
		p.ns, _ = os.Readlink(filepath.Join(base, "ns/net"))
		// Open exe before rechecking start time to avoid correlating reused PIDs.
		f, openErr := os.Open(filepath.Join(base, "exe"))
		var binary graph.Node
		if openErr == nil {
			st, e := f.Stat()
			path, pe := os.Readlink(filepath.Join(base, "exe"))
			if e == nil && pe == nil {
				if sys, ok := st.Sys().(*syscall.Stat_t); ok {
					binary = graph.Node{ID: evidence.ID("binary", host, fmt.Sprint(sys.Dev), fmt.Sprint(sys.Ino), fmt.Sprint(st.Size()), fmt.Sprint(st.ModTime().UnixNano())), Type: graph.Binary, Name: filepath.Base(path), Metadata: graph.Metadata{Path: path}, Evidence: []string{proof}}
				}
			}
		}
		fds, e := os.ReadDir(filepath.Join(base, "fd"))
		if e != nil {
			b.Warn("permission", "process fd directory unavailable")
		}
		for _, fd := range fds {
			target, e := os.Readlink(filepath.Join(base, "fd", fd.Name()))
			if e == nil && strings.HasPrefix(target, "socket:[") {
				p.sockets = append(p.sockets, strings.TrimSuffix(strings.TrimPrefix(target, "socket:["), "]"))
			}
		}
		again, e := os.ReadFile(filepath.Join(base, "stat"))
		_, _, _, _, start2, parseErr := ParseStat(string(again))
		if e != nil || parseErr != nil || start2 != start {
			if f != nil {
				f.Close()
			}
			b.Warn("process_race", "process changed during collection")
			continue
		}
		b.Node(graph.Node{ID: p.id, Type: graph.Process, Name: name, Metadata: graph.Metadata{PID: pid, PPID: ppid, StartTicks: start, BootID: boot, State: state, Namespace: p.ns}, Evidence: []string{proof}})
		b.Edge(host, p.id, graph.Runs, proof)
		procs[pid] = p
		if binary.ID != "" {
			b.Node(binary)
			b.Edge(p.id, binary.ID, graph.Executes, proof)
			if !binaries[binary.ID] {
				software.AddBuildInfo(b, binary.ID, filepath.Join(base, "exe"), f)
				binaries[binary.ID] = true
			}
		}
		if f != nil {
			if err := f.Close(); err != nil {
				b.Warn("close", err.Error())
			}
		}
	}
	for _, p := range procs {
		if parent, ok := procs[p.ppid]; ok {
			a, _ := strconv.ParseUint(parent.start, 10, 64)
			z, _ := strconv.ParseUint(p.start, 10, 64)
			if a <= z {
				b.Edge(parent.id, p.id, graph.Spawns, proof)
			}
		}
	}
	// Each network namespace is read through one available process, then socket inodes match fd observations.
	namespaces := map[string][]proc{}
	for _, p := range procs {
		if p.ns != "" {
			namespaces[p.ns] = append(namespaces[p.ns], p)
		}
	}
	for ns, ps := range namespaces {
		for _, protocol := range []string{"tcp", "tcp6", "udp", "udp6"} {
			if ctx.Err() != nil {
				b.Warn("cancelled", ctx.Err().Error())
				return b.Result()
			}
			var data []byte
			var source string
			for _, p := range ps {
				source = filepath.Join(root, strconv.Itoa(p.pid), "net", protocol)
				data, err = os.ReadFile(source)
				if err == nil {
					break
				}
			}
			if err != nil {
				b.Warn("network", "namespace table unavailable")
				continue
			}
			scanner := bufio.NewScanner(strings.NewReader(string(data)))
			scanner.Scan()
			for scanner.Scan() {
				fields := strings.Fields(scanner.Text())
				if len(fields) < 10 {
					b.Warn("network_parse", "short socket row")
					continue
				}
				local, e1 := DecodeAddress(fields[1])
				remote, e2 := DecodeAddress(fields[2])
				if e1 != nil || e2 != nil {
					b.Warn("network_parse", "invalid socket address")
					continue
				}
				inode := fields[9]
				if inode == "0" {
					continue
				}
				id := evidence.ID("connection", host, ns, protocol, inode, local, remote)
				ep := b.Proof(source, "procfs socket table + fd inode", evidence.Observed, "socket ownership is best effort, not an atomic system snapshot")
				b.Node(graph.Node{ID: id, Type: graph.Connection, Name: protocol + " " + local + " → " + remote, Metadata: graph.Metadata{Protocol: protocol, Local: local, Remote: remote, Namespace: ns, State: fields[3]}, Evidence: []string{ep}})
				_, remotePort, _ := net.SplitHostPort(remote)
				if remotePort == "0" {
					for _, p := range ps {
						for _, socket := range p.sockets {
							if socket == inode {
								b.Edge(p.id, id, graph.Opens, ep)
								break
							}
						}
					}
					continue
				}
				endpoint := evidence.ID("endpoint", protocol, remote)
				b.Node(graph.Node{ID: endpoint, Type: graph.Endpoint, Name: remote, Metadata: graph.Metadata{Remote: remote, Protocol: protocol}, Evidence: []string{ep}})
				b.Edge(id, endpoint, graph.ConnectsTo, ep)
				for _, p := range ps {
					for _, s := range p.sockets {
						if s == inode {
							b.Edge(p.id, id, graph.Opens, ep)
							break
						}
					}
				}
			}
			if err := scanner.Err(); err != nil {
				b.Warn("network_parse", err.Error())
			}
		}
	}
	return b.Result()
}
func DecodeAddress(s string) (string, error) {
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid address")
	}
	b, err := hex.DecodeString(parts[0])
	if err != nil || (len(b) != 4 && len(b) != 16) {
		return "", fmt.Errorf("invalid IP")
	}
	for i := 0; i < len(b); i += 4 {
		b[i], b[i+3] = b[i+3], b[i]
		b[i+1], b[i+2] = b[i+2], b[i+1]
	}
	port, err := strconv.ParseUint(parts[1], 16, 16)
	if err != nil {
		return "", err
	}
	return net.JoinHostPort(net.IP(b).String(), strconv.Itoa(int(port))), nil
}
