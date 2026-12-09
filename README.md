<p align="center"><img src="assets/main-full-logo.png" alt="hattical" width="400" /></p>

# hattical

**See beyond the surface.**

Open-source system and software intelligence platform. hattical correlates Linux processes, executable build information, Go module declarations, sockets and known vulnerability records in one directed, evidence-backed graph.

The backend and CLI work locally without accounts, a server or a GUI. API and export schema: `1`.

## Downloads

### Quick install (Linux x86-64)

```sh
curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh
```

The installer downloads the latest release, verifies its SHA-256 checksum, and asks whether to install the full stack (GUI + CLI), CLI only (`hat`), or GUI only (`hattical`). If `hattical` is already installed, it offers to update, reinstall/change components, or uninstall (complete purge including local data, program only, CLI only, or GUI only). For non-interactive runs, pass flags such as `--full`, `--cli`, `--gui`, `--update`, `--system`, `--uninstall`, or `--purge`:

```sh
curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --cli
curl -fsSL https://raw.githubusercontent.com/DELMEERs/hattical/main/install.sh | sh -s -- --uninstall --purge -y
```

[GitHub Releases](https://github.com/DELMEERs/hattical/releases) contains the desktop application and `hat` CLI for **Linux (x86-64 only)**, with SHA-256 checksums. Desktop builds require GTK 3 and WebKitGTK 4.1. hattical currently supports Linux exclusively.

## Build and quick start

Go 1.26.11 or newer. Linux is required for system collection. Building hattical initially downloads its own Go dependencies; scanning projects never downloads their dependencies.

```sh
go build -o bin/hat ./cmd/hat
./bin/hat                  # One-command smart scan + clean visual summary
./bin/hat demo             # Explore the built-in offline example
./bin/hat ls modules       # List modules, processes, binaries, or sockets
./bin/hat xray hattical    # Draw a visual tree by name, PID, or #short-id
./bin/hat diff             # Compare previous snapshot → latest snapshot
./bin/hat export > "$HOME/hattical-snapshot.json"
```

Every target command (`inspect`, `xray`, `impact`, `trace`, `explain`) accepts human names, PIDs, or `#short-id` prefixes—no need to copy full hashes. Pass `--json` to any command for structured machine output.

```sh
# Optional: resolve source module versions and transitive relationships from cache only.
./bin/hat scan project . --resolve-cached
# Only these explicitly public package identifiers may leave this machine.
./bin/hat vulnerabilities refresh --online --public-module github.com/spf13/cobra
```

OSV matches indicate a known advisory for a package version. They do not establish executable code reachability or exploitability. Source requirements and actual binary components are distinct facts.

## Offline demonstration

```sh
./bin/hat --db /tmp/hattical-demo.db import examples/synthetic.json
./bin/hat --db /tmp/hattical-demo.db --snapshot synthetic-demo-v1 trace demo:host demo:vulnerability --depth 10
./bin/hat --db /tmp/hattical-demo.db explain demo:process demo:binary
./bin/hat --db /tmp/hattical-demo.db impact demo:dependency --depth 10
```

The dataset is explicitly synthetic, including its fictitious advisory. Reimport into the same database is rejected rather than overwriting history. Generate it reproducibly with `go run ./examples/demo`.

## Repository

`cmd/hat` is the CLI entry point. `internal/graph`, `evidence`, `collector`, `correlation`, `xray`, `security`, `snapshot`, `storage` and `service` form the shared engine. `internal/cli` only adapts commands. `api` contains JSON Schema and TypeScript contracts; `migrations` embeds SQLite migrations; `examples` includes the offline demo; `.github/workflows` runs CI.

`cmd/hattical` starts the desktop application when built with the `desktop` tag and remains a CLI compatibility alias in the default build. See [desktop build instructions](frontend/README.md).

hattical is distributed under the [MIT license](LICENSE). See [third-party notices](THIRD_PARTY_NOTICES.md) for included assets and components.

See [CLI](docs/CLI.md), [architecture](docs/ARCHITECTURE.md), [security](docs/SECURITY.md), [limitations](docs/LIMITATIONS.md), [testing](docs/TESTING.md), and [frontend integration](docs/FRONTEND_INTEGRATION.md).
