# hat CLI

`hat` is designed around a one-command, human-first workflow: run `hat` with no arguments to scan and immediately see a clean visual summary with smooth progress animation and zero diagnostic noise.

Run `hat --help` and `hat <command> --help` for flags. Colors and animations automatically activate only on interactive TTY terminals and cleanly disable when piped, when `NO_COLOR` or `TERM=dumb` is set, or with `--no-color` / `--no-anim` / `--json`.

## Quick start

```sh
hat                        # Smart scan (system + ./go.mod if present) & visual summary
hat demo                   # Load and explore the built-in offline example
hat status                 # View the latest snapshot summary without rescanning
hat map modules            # Filter nodes by kind or search query (alias: hat ls)
hat inspect cobra          # Inspect by name, PID, #short-id, or full ID
hat xray workstation       # Draw an outgoing dependency & connection tree
hat impact cobra           # Draw an upstream impact tree
hat trace host CVE-ID      # Show shortest directed path between two items
hat diff                   # Compare previous snapshot → latest snapshot
hat history                # List saved snapshots
```

## Command reference

| Command | Aliases | Behavior |
| --- | --- | --- |
| `hat` | — | Smart local scan (system, plus `.` if `go.mod` exists) and visual dashboard |
| `hat demo` | — | Save/load the offline synthetic dataset and display its summary |
| `hat status` | `summary`, `overview` | Display dashboard of the selected/latest snapshot (JSON: counts summary) |
| `hat version` / `hat doctor` | — | Version and local capability checks without creating a database |
| `hat scan [PATH]` | — | Auto-scan with no args, or scan a Go project directory (`--system` for hybrid) |
| `hat scan system` | — | Read Linux procfs and Go build information of accessible executables |
| `hat scan project PATH` | — | Parse explicitly selected `go.mod` / `go.sum` |
| `hat scan hybrid [--project] PATH` | — | Combine system and project collectors |
| `hat map [QUERY]` | `ls`, `list`, `find` | List nodes; optional positional kind (`processes`, `modules`, `sockets`, `vulns`) or search query |
| `hat inspect TARGET` | `show`, `info` | Node metadata, direct connections and provenance |
| `hat xray TARGET` | `tree` | Bounded neighbor tree, optionally `--reverse` |
| `hat trace SOURCE TARGET` | `path` | Directed shortest path chain within query bounds |
| `hat impact TARGET` | `who` | Bounded reverse traversal tree (structural correlation, not proven exploitability) |
| `hat explain SOURCE TARGET` | `why` | Explain direct observed edges and their evidence |
| `hat evidence ID` | — | Retrieve one provenance record (accepts full ID or prefix) |
| `hat history` / `hat snapshot [list\|show\|delete]` | `snapshots` | Manage local history; accepts `latest`, `prev`, `#prefix`, or full ID |
| `hat diff [A] [B]` | — | Compare two snapshots (`prev` → `latest` by default) |
| `hat vulns [list]` | `vulnerabilities`, `advisories` | Known advisory nodes in the selected snapshot |
| `hat vulns refresh --online --public-module PATH` | `check` | Check allowlisted Go module versions via OSV, save a new snapshot |
| `hat export --format json` | — | Export selected/latest snapshot JSON to stdout |
| `hat import FILE` | — | Strictly validate and atomically store a JSON snapshot |

## Smart target & snapshot resolution

Every target argument (`TARGET`, `SOURCE`, `SNAPSHOT`) accepts human-friendly references in addition to full IDs:
- **Node name or unique substring**: `hat inspect firefox`, `hat xray cobra`, `hat trace workstation SYNTHETIC-0001`
- **Process ID**: `hat inspect 1420` or `hat xray pid:1420`
- **Short tag**: `#8f3c2a` (shown in muted text next to items)
- **Snapshot shortcuts**: `latest`, `prev`, or a short ID prefix (`#751f05e5`)

If a name matches multiple items, `hat` lists the matching candidates with their `#short-id` and PID/version so you can pick unambiguously.

## Flags & machine output

Persistent flags: `--db PATH`, `-s/--snapshot ID` (`latest` by default), `--json`, `--no-color`, `--no-anim`, `-v/--verbose`, `-d/--depth N` (`3`), `-n/--limit N` (`100`), `--offset N` (`0`), `-t/--type KIND`, `-q/--search TEXT`, `-r/--reverse`. Scan flags: `--timeout 30s` (max `5m`), `--resolve-cached` (local Go cache metadata resolution).

In human mode, routine collector permission skips are quietly summarized in a single status note (pass `-v` to view grouped diagnostic notes). Pass `--json` to emit deterministic JSON on `stdout` and structured error envelopes on `stderr`.

Exit status: `0` success (including partial collection, indicated by `complete: false`); `1` operation or command parsing failure; `2` service argument, ambiguity, or import validation failure; `130` context cancellation/deadline.
