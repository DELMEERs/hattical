# Evidence

`observed` records directly read system/build metadata. `declared` records manifest statements or external advisory claims. `inferred` is reserved for analytical conclusions; current collectors do not use it to disguise unverified connections.

Every evidence record has `id`, `source`, `method`, UTC `observed_at`, `category`, `collector_version` and optional nonsecret `detail`. Each node and edge must reference at least one existing evidence record. Imports validate references and allowed endpoint pairs. Contradictory observations are reported as conflicts, not assigned arbitrary credibility scores.

Linux process/socket relations are best-effort observations, not an atomic kernel snapshot. Process start ticks are checked again after file/descriptor reads to reduce PID reuse errors. Socket ownership uses namespace-local inode matches and remains vulnerable to races between table and descriptor reads. Missing or inaccessible records mark partial collection; their absence cannot establish absence of risk.

X-Ray Inspect returns the node and its direct provenance. Explain returns direct edges between two nodes and the union of referenced evidence. Trace returns a path of evidence-backed edges, not an assertion of causation or exploitability. Resolve proof IDs through `hat evidence ID` or `Service.Evidence`.
