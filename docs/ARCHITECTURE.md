# Architecture

The engine is a single Go process with no mandatory HTTP service or external database. CLI and future GUI adapters call `internal/service`. Domain packages have no Cobra, frontend or Wails dependency.

```mermaid
flowchart LR
 CLI[hat / Cobra] --> Service
 GUI[Future GUI adapter] --> Service
 Service --> Collectors[Linux and Go collectors]
 Collectors --> Correlation
 Correlation --> Graph[Graph and Evidence]
 Service --> XRay[X-Ray]
 XRay --> Graph
 Service --> Snapshots
 Snapshots --> SQLite
 Service --> OSV[Opt-in OSV and SQLite cache]
```

## Decisions

1. An indexed adjacency-list graph provides deterministic document exports and bounded traversals without a graph database. Graph methods guard maps with a mutex and return copies. Service queries reconstruct an immutable graph from a validated snapshot; no shared mutable graph is exposed to GUI callers.
2. Node identities hash length-delimited values, never names alone. Module identities use ecosystem, effective module path, version and a scope for unversioned/local replacements. Source `indirect`, checksums and replacement declarations belong to edges. They must not prevent matching an identical version observed in a binary.
3. Evidence is immutable by ID. Conflicting node or evidence identities produce diagnostics rather than silent overwrites. Collector merge preserves the first compatible observation, marks conflicting results incomplete, and exposes the conflict. No probabilistic confidence is invented.
4. SQLite stores a validated canonical graph document per snapshot. One transaction writes the entire payload; a timestamp index supports listing. This deliberately avoids an unnecessary relational mirror of the in-memory graph. `user_version` governs embedded migrations, newer schemas are rejected, WAL and a busy timeout coordinate access. Each Store uses one database connection.
5. Collection is sequential and context-aware. Partial collector failures do not discard other results. Cancellation returns the partial snapshot to Go callers with an error and does not commit it. Snapshot reports distinguish a finished best-effort collection from full system visibility.
6. Source manifest parsing is the default. `--resolve-cached` invokes only `go list -m -json all` and `go mod graph`, with fetching, workspace overrides, toolchain downloads, ambient GOFLAGS and persistent Go environment disabled. The Go tool may update its metadata/build cache but must not edit source manifests (`-mod=readonly`). A missing cache produces diagnostics, never a dependency download.
7. Online intelligence requires both consent and exact public module allowlisting. Hostname heuristics would disclose private repositories hosted on public services. SQLite caches positive and negative query results for 24 hours. A new refresh creates another immutable snapshot.

## Extending

Implement `collector.Collector` with `Name` and `Collect(context.Context) Result`. Return a validated document and a completeness report, and use structured diagnostics for unsupported or unavailable data. A non-Linux implementation reports unsupported system collection. New analyzers must preserve provenance and avoid executing scanned code.
