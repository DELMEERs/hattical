# Testing

Tests use temporary databases, fixture manifests, synthetic graphs and a local httptest OSV server. They do not touch the user's real hattical database or call production OSV. The optional offline resolver test runs only Go metadata commands against a temporary local-replacement project.

```sh
gofmt -l .
go vet ./...
go test ./...
go test -race ./...
go test -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
go test -run '^$' -bench . -benchmem ./internal/graph
go build ./cmd/hat
go mod verify
go run golang.org/x/vuln/cmd/govulncheck@v1.4.0 ./...
```

The graph suite covers bounds, cycles, shortest paths, reverse traversal, subgraphs, deterministic serialization, copies, invalid edges and concurrent access. Collector fixtures cover proc stat/address parsing, PID reuse, cancellation, manifest/replacement/checksum reading and build info correlation. SQLite integration covers migrations, corruption, future schemas, file permissions, atomic duplicate rejection, cache and concurrent loads. OSV tests cover privacy filtering, offline behavior, cache, retries, pagination and cancellation. Service and CLI suites exercise import, graph queries, proof lookup, snapshots, diff and export/reimport integrity.

A real-system smoke scenario can use `hat --db /tmp/a-private-test-db scan hybrid --project . --resolve-cached`. Inspect the resulting completeness and diagnostics rather than assuming full host visibility. Such a smoke scan observes live system metadata; automated deterministic fixtures remain the portable source of expected values.

See ENGINEERING_LOG.md for commands actually executed in this implementation session. Race detection only applies to executed paths. Coverage percentages and benchmark results are measurements, not quality guarantees. CI runs checks on Linux; Windows/macOS runtime behavior has not been certified.

Reproducible live smoke workflow: `python3 scripts/smoke.py` after `go build ./cmd/hat`. It prints only counts and keeps host metadata in temporary files, which are removed on completion. Optional JSON Schema QA: install `jsonschema` in a temporary Python virtual environment and run `python scripts/check_schema.py`. Regenerate the JSON Schema and TypeScript domain types with `python3 scripts/generate_contracts.py` after changing the DTO vocabulary.
