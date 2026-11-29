# Frontend integration contract v1

No UI, HTTP server or framework bridge is included. The Go `internal/service` package is the authoritative in-process API. An adapter living inside this Go module can expose selected methods to Wails later, while keeping all graph and storage logic in the service. The TypeScript types in `api/types/hattical.ts` and `api/schemas/snapshot.schema.json` describe the domain payloads. Durations in Go request DTOs serialize as nanoseconds; a bridge may provide an explicit millisecond wrapper.

## Operations

| Go method | Contract |
| --- | --- |
| Scan(ctx, ScanRequest, progress) | Synchronous, cancellable collection; returns snapshot plus error on cancellation |
| StartScan / ScanStatus / CancelScan | Background scan job, polling progress/diagnostics; bounded to 100 retained jobs |
| Load / Snapshots / DeleteSnapshot | Load full snapshot, paginated history, explicit deletion |
| Summary / Nodes / Edges | Counts, filtered node pages, edge pages |
| Graph / Subgraph | Reconstructed validated graph / bounded serializable subgraph |
| Inspect / Query / Explain | Node provenance; expand/trace/impact; direct edge explanations |
| Evidence | Resolve one provenance ID |
| Refresh | Explicit online/public module policy, cached OSV matching, a new snapshot |
| Diff / Import / Export | Structural comparison and validated JSON exchange |

Node/list pages require offset ≥0 and limit 1–1,000. Graph queries require depth 0–32 and limit 1–10,000; truncation is explicit. Full snapshot load/export is intentionally separate from paginated display operations and is limited by import/storage caps. Capture a snapshot ID when opening a graph; querying `latest` repeatedly may switch snapshots after another scan.

Expected error codes: `invalid_argument`, `invalid_import`, `not_found`, `resource_limit`, `cancelled`, `operation_failed`. The DTO is `{code, message}`; the CLI wraps it as `{error: {...}}` on stderr. Some domain errors are wrapped as operation_failed; adapters should not infer specific codes from message text. An empty bounded trace is a valid result. Partial scan success is represented by collector reports and `complete: false`, not a fabricated complete graph.

Example Go calls:

```go
id, err := core.StartScan(appContext, service.ScanRequest{System: true, Project: selectedDirectory})
status, err := core.ScanStatus(id)
page, err := core.Nodes(ctx, status.SnapshotID, "", graph.Process, 0, 100)
walk, err := core.Query(ctx, status.SnapshotID, "expand", nodeID, "", graph.Query{Depth: 3, Limit: 200})
```

These illustrate separate requests; production code must handle each error and wait for state `complete` before using SnapshotID. Job progress is a current stage record, not a persistent event log. Polling clients should append/deduplicate diagnostics as stages change.

## Cytoscape mapping

Map each node to `{data: {id, label: name, type, metadata, evidence}}` and each edge to `{data: {id, source, target, type, metadata, evidence}}`. IDs and edges already have graph-compatible form. Keep evidence in a separate lookup. Render the synthetic flag prominently, and keep missing data, inferred claims and advisory applicability visibly distinct.

## Wails lifecycle

Create Store and Service at application startup. Keep an application context alive for background scans; never use a bridge request's short-lived context for an intended background job. Cancel jobs during shutdown, wait for terminal states, then close Store. UI callbacks/pollers must marshal updates onto the frontend's execution mechanism. Do not expose arbitrary database or filesystem paths from untrusted renderer content. Preserve explicit directory selection and public module disclosure consent.

Schema changes require a new schema/API version and migration policy. There is no current network wire protocol, so transport envelopes and frontend event bindings remain adapter work. The core DTOs and example fixture are usable now.
