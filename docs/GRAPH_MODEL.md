# Graph model v1

Node kinds: `host`, `process`, `binary`, `connection`, `endpoint`, `project`, `module`, `vulnerability`. Every node has an ID, kind, display name, typed metadata and evidence references. Empty metadata means unknown. Metadata keys and their scalar types are defined in the JSON Schema and Go `graph.Metadata` type.

| Relation | Allowed endpoints |
| --- | --- |
| RUNS | host → process |
| SPAWNS | process → process |
| EXECUTES | process → binary |
| OPENS | process → connection |
| CONNECTS_TO | connection → endpoint |
| DEPENDS_ON | project/module → module |
| CONTAINS_MODULE | project/binary → module |
| AFFECTED_BY | module → vulnerability |

Edges contain metadata as well as evidence IDs. `scope: resolved` distinguishes an offline Go toolchain result from a manifest requirement. For a resolved module dependency, edge metadata `version` retains the original requirement token from `go mod graph`; the target node contains the selected version. Checksums support provenance but do not prove membership, and go.sum entries alone never create module dependencies.

Host identity is scoped to a Linux boot ID. Process identity combines boot-scoped host, PID and start ticks. Binary identity combines host, device, inode, size and modification time from an opened executable. Connections include namespace, protocol, inode and endpoints. Endpoint identity is protocol/address; project identity is absolute directory; versioned modules share identity across source/build observations. Local and development modules are scoped, because a path or `(devel)` version alone cannot prove content equality. Edge IDs include source, relation, target and relation scope.

The binary identity is a practical file fingerprint, not a cryptographic content proof. In-place binary mutation or inode reuse can still introduce uncertainty. Host IDs intentionally change after reboot. A source directory is not linked to a running executable by name.

Algorithms include search/filter with pagination, outgoing/incoming BFS, reverse impact traversal, directed shortest path, and evidence-complete subgraphs. Traversal limits: depth 0–32, nodes 1–10,000, edges at most min(8 × node limit, 50,000). Boundary truncation is explicit. Filtering applies to traversed node kinds; the root remains present. Traversals terminate on cycles. Path absence within limits is not proof that no wider path exists.

Document exports sort nodes, edges, evidence and evidence references by identity. A graph export is deterministic for the same observations; a new scan has new times and evidence IDs. Repeated identical imports are rejected at snapshot level, while graph inserts merge identical observations and proof references.
