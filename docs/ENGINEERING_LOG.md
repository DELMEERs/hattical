# Engineering log and delivery report

Implementation session: 2026-11-27. Repository initially contained only a CLI print statement, an empty configuration package, assets, go.mod and directory placeholders. Git was clean. Existing assets, directories and useful entry points were preserved. No commit, push, release or deployment was performed during this implementation.

## Implemented phases

- Foundation: typed directed graph, stable hashed identities, deduplication with conflict detection, provenance, validated relation endpoint pairs, indexes, search, bounded BFS, reverse traversal, shortest paths, subgraphs and deterministic serialization.
- Hybrid collection: passive Linux procfs process/binary/socket collection, start-time rechecks, namespace/inode matching, Go binary build info, explicit project go.mod/go.sum parsing, effective replacements, optional offline Go toolchain module resolution, identity-based correlation with diagnostics.
- Intelligence: shared Inspect/Expand/Trace/Impact/Explain operations; OSV querybatch with pagination, capped payloads, HTTP timeouts, retries, exact package consent, positive/negative SQLite cache, persistent check times and advisory reconciliation in a new snapshot.
- Persistence: embedded SQLite migration, schema checks, timestamp index, private files, WAL/busy timeout, atomic immutable snapshot insert, list/load/delete, strict bounded import/export, structural diff with unobserved-removal semantics.
- Interfaces: Cobra CLI, structured errors, context cancellation, stdout/stderr separation, service DTOs, background jobs and progress polling, JSON Schema, generated TypeScript types and examples. No frontend was built.
- QA and delivery: unit/integration/CLI tests, local OSV mock, offline replacement fixture, concurrent graph/store tests, PID reuse/socket fixtures, real hybrid smoke workflow, benchmarks, CI and English documentation.

## Technical choices and repository

The architecture is CLI → service → domain packages with SQLite and optional OSV adapters. The core has no mandatory HTTP server, cloud service or GUI framework. Direct dependencies are Cobra v1.10.2, x/mod v0.43.0 and modernc SQLite v1.63.0. The SQLite driver is pure Go and does not require CGO for normal builds. Go's race detector still depends on platform support and a working C toolchain.

`cmd/hat` is the primary entry point; the previous `cmd/hattical` now delegates to the same CLI. `internal/collector/{system,software}` collects observations, `correlation` merges, `graph/evidence/xray` provides domain operations, `security` handles OSV, `snapshot/storage` persists, `service` owns workflows and `cli` adapts commands. `api`, `migrations`, `examples`, `scripts`, `docs` and `.github/workflows` contain integration and development artifacts. The original config placeholder remains untouched.

## Actual verification

Environment: Linux amd64, `go1.26.10-X:nodwarf5`; benchmark CPU reported AMD Ryzen 5 5600X, 12 logical CPUs.

| Check | Result |
| --- | --- |
| gofmt -l . | No files reported |
| git diff --check | Passed |
| go vet ./... | Passed |
| go test ./... | Passed |
| go test -race ./... | Passed; no races reported on executed paths |
| go test -coverprofile=coverage.out ./... | Passed |
| go tool cover -func=coverage.out | **76.1% total statement coverage** |
| go build ./cmd/hat | Passed |
| go mod tidy / go mod verify | Passed; all modules verified |
| govulncheck v1.4.0 ./... | No vulnerabilities found |
| JSON Schema 2020-12 validation of schema and synthetic fixture | Passed with jsonschema 4.26.0 in a temporary virtual environment |
| Live hybrid → SQLite → X-Ray/Explain → export → second-db import | Passed; exported objects exactly equal |

Final measured package coverage: CLI 76.6%; software collector 77.8%; Linux collector 76.4%; correlation 100%; evidence 100%; graph 84.6%; security 85.6%; service 79.0%; snapshot 68.2%; storage 71.0%; X-Ray 64.0%. Entry points, demo generation and collector helpers have no independent package tests and report 0% in the ordinary per-package profile, even where exercised by other packages. These measurements are not a claim of complete branch coverage. The generated `coverage.out` is ignored by Git.

The final real smoke run (`python3 scripts/smoke.py`) used new temporary databases and observed 25 nodes / 37 edges with `complete: true` and zero diagnostic lines in the visible sandbox system. That describes the accessible environment, not proof of complete visibility into the physical host. No production OSV package query was made; API behavior was verified with local mock servers. govulncheck's own vulnerability database access is a separate dependency safety check.

## Benchmarks

Command: `go test -run '^$' -bench . -benchmem ./internal/graph`. Single local sample, run concurrently with other checks; values are not a regression threshold or representative product SLA.

| Operation | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| BFS, 1,000-node binary-tree graph | 2,053,049 | 3,739,633 | 5,080 |
| Serialize synthetic 10-node / 10-edge graph | 165,604 | 34,507 | 42 |

## Review findings and corrections

- Moved source-specific indirect/replace/checksum attributes onto edges so module identities correlate with binary build observations without conflicting metadata.
- Added process start-time revalidation and namespace-local socket matching. Suppressed remote endpoint claims for sockets without a remote port.
- Limited query edge count as well as node/depth counts; preserved deterministic traversal ordering and copied data at graph boundaries.
- Fixed OSV pagination to continue only unfinished batch entries. Added reconciliation so a successfully rechecked module does not retain cleared advisory edges in the new snapshot. Earlier snapshots remain immutable.
- Persisted advisory check results, timestamps, cache use and skipped module IDs; validated their graph references on import.
- Restricted offline resolved graph edges to selected source versions, preventing projection of requirements from unselected versions. Rejected manifest symlinks/special files before reading and suppressed raw parser input in diagnostics.
- Preserved partial collector reports, made cancelled scans noncommitting, and bounded background job retention.
- Initial Go dependency downloads failed due sandbox networking and a transient IPv6 route failure. A retry using permitted network access completed without disabling checksum verification. Test commands required access to the standard Go build cache outside the workspace.

## Known limitations and remaining debt

See LIMITATIONS.md for the full supported boundary. Important remaining work: stronger binary content identity, atomic process/socket observations, workspace support, full OSV advisory details and upstream source metadata, explicit cache bypass, streaming or cached graph reconstruction for large snapshots, cross-platform collectors, CycloneDX export and a Wails adapter. Source declarations are not compiled membership; advisory matches are not exploitability findings; snapshot removals are not confirmed disappearance.

The backend is usable now from the CLI and ready for a thin in-module GUI adapter. It is a tested first implementation, not a claim that all long-term platform goals or security hardening are finished. CI configuration is provided but no remote GitHub Actions run was triggered or observed.

## Build, demonstration and next step

```sh
go build -o bin/hat ./cmd/hat
./bin/hat scan hybrid --project .
./bin/hat map --json
./bin/hat --db /tmp/hattical-demo.db import examples/synthetic.json
./bin/hat --db /tmp/hattical-demo.db trace demo:host demo:vulnerability --depth 10
```

Commands are documented in CLI.md. The recommended next stage is the supplied Figma design and a Wails adapter consuming service DTOs, alongside the identity/race hardening described above. Keep explicit directory selection, provenance inspection and public-module consent in the future integration.

## Primary references consulted

- [Cobra package documentation](https://pkg.go.dev/github.com/spf13/cobra)
- [modernc SQLite driver documentation](https://pkg.go.dev/modernc.org/sqlite)
- [Go modfile parser](https://pkg.go.dev/golang.org/x/mod/modfile)
- [Go binary build information](https://pkg.go.dev/debug/buildinfo)
- [Linux procfs documentation](https://docs.kernel.org/filesystems/proc.html)
- [OSV API](https://google.github.io/osv.dev/api/) and [querybatch pagination](https://google.github.io/osv.dev/post-v1-querybatch/)
