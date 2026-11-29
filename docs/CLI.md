# hat CLI

Run `hat --help` and `hat COMMAND --help` for flags. English is the default. No color escape sequences are used, so NO_COLOR is respected without special handling.

| Command | Behavior |
| --- | --- |
| version / doctor | Version and local capabilities, without creating a database |
| scan system | Read Linux procfs and Go build information of accessible executables |
| scan project PATH | Parse explicitly selected go.mod/go.sum |
| scan hybrid --project PATH | Combine system and project collectors |
| map | Paginated node listing, optionally --type and --search |
| inspect NODE | Node metadata and evidence |
| xray NODE | Bounded outgoing neighbors, optionally --reverse |
| trace SOURCE TARGET | Directed shortest path within query bounds |
| impact NODE | Bounded reverse traversal (potential impact, not proven exploitability) |
| explain SOURCE TARGET | Explain direct observed edges |
| evidence ID | Retrieve one provenance record |
| snapshot list/show ID/delete ID | Manage local history; deletion is explicit and noninteractive |
| diff A B | Added, unobserved and changed IDs for nodes/edges/evidence |
| vulnerabilities list | Known advisory nodes in the selected snapshot |
| vulnerabilities refresh --online --public-module PATH | Check allowlisted Go module versions via OSV, save a new snapshot |
| export --format json | Export selected/latest snapshot to stdout |
| import FILE | Strictly validate and atomically store a snapshot |

Persistent flags: `--db PATH`, `--snapshot ID` (latest by default), `--json`, `--depth N` (3), `--limit N` (100), `--offset N` (0), `--type KIND`, `--search TEXT`, `--reverse`. Scan flags: `--timeout 30s` (maximum five minutes), `--resolve-cached` (optional local Go metadata resolution).

JSON output is written to stdout, diagnostics/errors to stderr. Default node listings use tab-separated ID/type/name rows; complex objects use indented JSON even without `--json`, keeping provenance visible. Global flags are relevant only to applicable commands. Export is always JSON. No `hat ui` exists.

Exit status: 0 success (including partial collection, indicated by `complete: false`); 1 operation or command parsing failure; 2 service argument/import validation failure; 130 context cancellation/deadline. A trace that finds no bounded path returns empty nodes/edges with truncation information and status 0. No snapshot or a missing snapshot is an error. Use `--json` to inspect the structured error envelope on stderr.
