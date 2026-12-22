# Feature Completed

Shipped features registry. Complements [feature-backlog.md](./feature-backlog.md).

```bash
./scripts/record-feature-complete.sh <feature-id> [--issue N] [--note "..."]
```

---

## Recent completions

| Date | ID | Feature | GitHub | Notes |
|------|-----|---------|--------|-------|
| 2026-08-07 | `opt-richer-file-types` | Extract and index PDF, Office, images (OCR), HTML/CSV and related formats beyond the text/code allowlist | #24 | PDF/Office/HTML extractors + optional OCR; MCP 0.7.0 |
| 2026-08-07 | `opt-auto-index-watch` | Optional fsnotify (or periodic rescan) on configured watch paths to index new/changed files | #19 | fsnotify watch + optional rescan; MCP 0.6.2 |
| 2026-08-07 | `opt-index-prune` | Reconcile index vs disk: drop orphan DB rows for files missing under a root | — | index_prune MCP + CLI prune; MCP 0.6.1 |
| 2026-08-07 | `opt-rest-v1-search` | Plain REST `POST /v1/search` for app backends (e.g. Groundline) without MCP JSON-RPC | — | POST /v1/search; MCP 0.6.0 |
| 2026-08-07 | `opt-rest-v1-index` | Plain REST `POST /v1/index` twin of `index_paths` (`paths`, `force`) for app-driven ingest | — | POST /v1/index; MCP 0.6.0 |
| 2026-08-07 | `opt-remove-path` | Remove deleted files from the index (MCP tool and/or REST); prune FTS + vectors | — | remove_paths MCP + CLI; MCP 0.5.3 |
| 2026-08-07 | `opt-relative-path-resolve` | Resolve relative `search_file` / index paths against roots or workspace, not MCP process cwd | — | relative paths via PATH_BASE + roots; MCP 0.5.2 |
| 2026-08-07 | `opt-timing-metrics` | Return process timing on search/index | — | duration_ms + search_local timing |
| 2026-08-07 | `phase5-http-hardening` | Streamable HTTP, auth, benchmarks | — | serve http + healthz + benches |
| 2026-08-07 | `phase4-web-search` | LangSearch web API + search_web tool | — | search_web + web.Client cache/429 |
| 2026-07-11 | `phase1-mcp-skeleton` | MCP stdio server, search_file, index_status | — | Initial project scaffolding |
| 2026-07-12 | `phase2-local-keyword` | index_paths + search_local (BM25) | — | SQLite FTS5 index_paths search_local CLI index |
| 2026-07-12 | `phase3-hybrid-local` | In-process vectors, RRF, optional LangSearch rerank | — | Completed via spec→implement pipeline |
| 2026-08-08 | `opt-embed-worker` | Isolate/replace in-process kjarni ONNX embeds so bulk index does not pin multi-GB native RSS — prefer subprocess embed worker + optional lighter backend; keep `--skip-embed` / keyword path — [#36](https://github.com/SpektrNO/searchify/issues/36) | #36 | MCP 0.8.0: SEARCHIFY_EMBED_BACKEND=process + searchify embed |
| 2026-08-08 | `opt-better-embeddings` | Higher-quality embedding model than default MiniLM-L6 (e.g. mpnet / multilingual / selectable via config); safe re-embed of existing indexes; keep process-worker + skip-embed paths — [#42](https://github.com/SpektrNO/searchify/issues/42) | #42 | MCP 0.8.3: SEARCHIFY_EMBED_MODEL allowlist + safe re-embed |
| 2026-08-08 | `opt-better-chunking` | Improve chunking for retrieval: tunable size/overlap, structure-aware splits (headings/pages/paragraphs), fewer truncated/oversized chunks; re-index/re-embed story — [#47](https://github.com/SpektrNO/searchify/issues/47) | #47 | SEARCHIFY_CHUNK_BYTES/OVERLAP + structure-aware splits |
| 2026-08-14 | `opt-embed-engine-adapter` | Pluggable embed/vector engine behind the existing `Embedder` interface so kjarni is one backend among others (e.g. ONNX Runtime / HTTP worker with NB or multilingual models); config to select engine + model; safe re-embed on switch; keep process-worker isolation — [#54](https://github.com/SpektrNO/searchify/issues/54) | #54 | MCP 0.8.4: SEARCHIFY_EMBED_ENGINE=kjarni|ollama|http |
| 2026-09-05 | `opt-code-symbols` | Code-aware chunking + symbol/ref index: extensible `Analyzer` (Python v1 via AST worker; later Go/TS/C#); schema for `chunk_symbols` / `symbols` / `symbol_refs`; MCP `lookup_symbol` + `find_references`; enrich `search_local` with optional symbol fields; walk skips for `venv` / `__pycache__` / etc. | #60 | MCP 0.9.0: Analyzer + lookup_symbol/find_references |
| 2026-09-05 | `opt-code-symbols-go` | Go Analyzer (`go/parser` + `go/ast` in-process): units/symbols/refs for `.go`; reuse schema v4 + MCP `lookup_symbol` / `find_references`; fail-soft to text chunks | #66 | Completed via spec→implement pipeline |
| 2026-09-05 | `opt-code-symbols-ts` | TypeScript/JavaScript Analyzer (Node worker, e.g. ts-morph or equivalent): units/symbols/refs for `.ts` / `.tsx` / `.js` / `.jsx`; reuse schema + MCP tools; fail-soft when Node missing | #71 | Completed via spec→implement pipeline |
| 2026-09-05 | `opt-code-symbols-csharp` | C# Analyzer (Roslyn-oriented worker): units/symbols/refs for `.cs`; reuse schema + MCP tools; fail-soft when `dotnet` missing | #76 | Completed via spec→implement pipeline |
| 2026-10-28 | `opt-search-path-allowset` | Constrained retrieve: rank inside a caller-supplied path allow-set (`path_prefixes` / `paths`) on `POST /v1/search` and `search_local` — policy-dumb, no identity/ACL in Searchify, no post-trim starvation (Groundline identity-trimmed retrieve) | #85 | lean implement on feature/opt-search-path-allowset |
| 2026-10-28 | `opt-search-leg-scores` | Per-leg scores for Groundline evidence gate: additive `keyword_score` / `vector_score` (+ optional ranks) on search hits; keep fused `score`; omit null for missing legs; no refuse/ACL policy in Searchify | #93 | lean implement on feature/opt-search-leg-scores |
| 2026-11-09 | `opt-watch-default-branch` | Index or rescan a git working tree only while it is on the remote default branch, so a checkout does not recovery-scan every watch root | #104 | Watcher indexes a git work tree only on the remote default branch |
| 2026-11-29 | `opt-local-rerank` | Offline local rerank via kjarni-go cross-encoder (`NewReranker` / `minilm-l6-v2-cross-encoder`) for `search_local` and `POST /v1/search` when `rerank: true`; keep LangSearch as optional cloud path; isolate RSS like embed workers (process worker preferred); config selects local, langsearch, or auto — [#111](https://github.com/SpektrNO/searchify/issues/111) | #111 | MCP 0.9.4: SEARCHIFY_RERANK_BACKEND + process worker |
| 2026-12-09 | `opt-search-file-phrase` | Exact phrase support in `search_file` (line scanner): preserve `"..."` as contiguous substring match on a line (case folding per existing `case_sensitive`); keep unquoted multi-token behavior documented. Separate from FTS5 `opt-term-op` — `search_file` does not use `chunks_fts`. | #99 | MCP 0.10.0: closed quotes in search_file are one line substring |
| 2026-12-09 | `opt-term-op` | Keyword query controls for `search_local` / `POST /v1/search`: (1) **exact phrase** — preserve `"..."` as FTS5 phrase queries (adjacent tokens in one chunk; default overlap 256 bytes helps boundary cases); (2) optional `term_op=and\|or` (default `and`) to join unquoted tokens / phrase units. No free-form boolean language in the query string. Prefer hybrid when `vector_ready` for routine multi-word questions; use `or` or multiple keyword calls for alternate-name surveys. | #137 | MCP 0.11.0: FTS5 phrase and term_op on search_local / POST /v1/search |
| 2026-12-12 | `opt-rest-v1-remove` | Plain REST `POST /v1/remove` twin of `remove_paths` (`paths`) for app-driven index cleanup | #143 | POST /v1/remove twin of remove_paths |
| 2026-12-14 | `opt-folder-tree` | MCP tool (optional REST twin) to return a directory tree under `SEARCHIFY_ROOTS`: folders (and optionally files) as a nested structure, scoped by optional path/prefix and depth; respect walk excludes (`node_modules`, `SEARCHIFY_EXCLUDE_*`, etc.). Distinct from flat `list_indexed_files` (index inventory only) — this is an on-disk (or root-scoped) tree for agent navigation | #149 | MCP folder_tree + GET /v1/folder_tree; serverVersion 0.12.0 |
| 2026-12-21 | `opt-kjarni-gpu` | Optional `SEARCHIFY_EMBED_DEVICE=cpu` or `gpu` (kjarni `WithDevice`) for embed and local rerank; default CPU; document GPU prerequisites and fail clearly when GPU is unavailable — [#121](https://github.com/SpektrNO/searchify/issues/121) | #121 | MCP 0.12.1: SEARCHIFY_EMBED_DEVICE=cpu|gpu; default cpu; GPU fail-clear |
| _—_ | _pipeline completions append here (newest first)_ | | | |

---

## A. MCP foundation

| ID | Feature | Completed | Spec | Notes |
|----|---------|-----------|------|-------|
| `phase1-mcp-skeleton` | MCP stdio server, search_file, index_status | 2026-07-11 | [architecture.md](./architecture.md) | Initial project scaffolding |

## B. Local keyword index

| ID | Feature | Completed | Spec | Notes |
|----|---------|-----------|------|-------|
| `phase2-local-keyword` | index_paths + search_local (BM25) | 2026-07-12 | [handoffs/current.md](./handoffs/current.md) | SQLite FTS5 index_paths search_local CLI index |

## C. Hybrid local search

| ID | Feature | Completed | Spec | Notes |
|----|---------|-----------|------|-------|
| `phase3-hybrid-local` | In-process vectors, RRF, optional LangSearch rerank | 2026-07-12 | [handoffs/current.md](./handoffs/current.md) | Completed via spec→implement pipeline |

## D. Web search integration

| ID | Feature | Completed | Spec | Notes |
|----|---------|-----------|------|-------|
| `phase4-web-search` | LangSearch web API + search_web tool | 2026-08-07 | [handoffs/archive/2026-08-07-phase4-web-search.md](./handoffs/archive/2026-08-07-phase4-web-search.md) | search_web + web.Client cache/429 |

## E. HTTP and hardening

| ID | Feature | Completed | Spec | Notes |
|----|---------|-----------|------|-------|
| `phase5-http-hardening` | Streamable HTTP, auth, benchmarks | 2026-08-07 | [handoffs/archive/2026-08-07-phase5-http-hardening.md](./handoffs/archive/2026-08-07-phase5-http-hardening.md) | serve http + healthz + benches |

## Other

| ID | Feature | Completed | Spec | Notes |
|----|---------|-----------|------|-------|
| `opt-relative-path-resolve` | Resolve relative `search_file` / index paths against roots or workspace, not MCP process cwd | 2026-08-07 | [handoffs/archive/2026-08-07-opt-relative-path-resolve.md](./handoffs/archive/2026-08-07-opt-relative-path-resolve.md) | relative paths via PATH_BASE + roots; MCP 0.5.2 |
| `opt-remove-path` | Remove deleted files from the index (MCP tool and/or REST); prune FTS + vectors | 2026-08-07 | [handoffs/archive/2026-08-07-opt-remove-path.md](./handoffs/archive/2026-08-07-opt-remove-path.md) | remove_paths MCP + CLI; MCP 0.5.3 |
| `opt-rest-v1-search` | Plain REST `POST /v1/search` for app backends (e.g. Groundline) without MCP JSON-RPC | 2026-08-07 | [handoffs/archive/2026-08-07-opt-rest-v1.md](./handoffs/archive/2026-08-07-opt-rest-v1.md) | POST /v1/search; MCP 0.6.0 |
| `opt-rest-v1-index` | Plain REST `POST /v1/index` twin of `index_paths` (`paths`, `force`) for app-driven ingest | 2026-08-07 | [handoffs/archive/2026-08-07-opt-rest-v1.md](./handoffs/archive/2026-08-07-opt-rest-v1.md) | POST /v1/index; MCP 0.6.0 |
| `opt-index-prune` | Reconcile index vs disk: drop orphan DB rows for files missing under a root | 2026-08-07 | [handoffs/archive/2026-08-07-opt-index-prune.md](./handoffs/archive/2026-08-07-opt-index-prune.md) | index_prune MCP + CLI prune; MCP 0.6.1 |
| `opt-auto-index-watch` | Optional fsnotify (or periodic rescan) on configured watch paths to index new/changed files | 2026-08-07 | [handoffs/archive/2026-08-07-opt-auto-index-watch.md](./handoffs/archive/2026-08-07-opt-auto-index-watch.md) | fsnotify watch + optional rescan; MCP 0.6.2 |
| `opt-richer-file-types` | Extract and index PDF, Office, images (OCR), HTML/CSV and related formats beyond the text/code allowlist | 2026-08-07 | [handoffs/archive/2026-08-07-opt-richer-file-types.md](./handoffs/archive/2026-08-07-opt-richer-file-types.md) | PDF/Office/HTML extractors + optional OCR; MCP 0.7.0 |
| `opt-embed-worker` | Isolate/replace in-process kjarni ONNX embeds so bulk index does not pin multi-GB native RSS — prefer subprocess embed worker + optional lighter backend; keep `--skip-embed` / keyword path — [#36](https://github.com/SpektrNO/searchify/issues/36) | 2026-08-08 | [architecture.md](./architecture.md) | MCP 0.8.0: SEARCHIFY_EMBED_BACKEND=process + searchify embed |
| `opt-better-embeddings` | Higher-quality embedding model than default MiniLM-L6 (e.g. mpnet / multilingual / selectable via config); safe re-embed of existing indexes; keep process-worker + skip-embed paths — [#42](https://github.com/SpektrNO/searchify/issues/42) | 2026-08-08 | [architecture.md](./architecture.md) | MCP 0.8.3: SEARCHIFY_EMBED_MODEL allowlist + safe re-embed |
| `opt-better-chunking` | Improve chunking for retrieval: tunable size/overlap, structure-aware splits (headings/pages/paragraphs), fewer truncated/oversized chunks; re-index/re-embed story — [#47](https://github.com/SpektrNO/searchify/issues/47) | 2026-08-08 | [architecture.md](./architecture.md) | SEARCHIFY_CHUNK_BYTES/OVERLAP + structure-aware splits |
| `opt-embed-engine-adapter` | Pluggable embed/vector engine behind the existing `Embedder` interface so kjarni is one backend among others (e.g. ONNX Runtime / HTTP worker with NB or multilingual models); config to select engine + model; safe re-embed on switch; keep process-worker isolation — [#54](https://github.com/SpektrNO/searchify/issues/54) | 2026-08-14 | [architecture.md](./architecture.md) | MCP 0.8.4: SEARCHIFY_EMBED_ENGINE=kjarni|ollama|http |
| `opt-code-symbols` | Code-aware chunking + symbol/ref index: extensible `Analyzer` (Python v1 via AST worker; later Go/TS/C#); schema for `chunk_symbols` / `symbols` / `symbol_refs`; MCP `lookup_symbol` + `find_references`; enrich `search_local` with optional symbol fields; walk skips for `venv` / `__pycache__` / etc. | 2026-09-05 | [adr/001-code-symbols.md](./adr/001-code-symbols.md) | MCP 0.9.0: Analyzer + lookup_symbol/find_references |
| `opt-code-symbols-go` | Go Analyzer (`go/parser` + `go/ast` in-process): units/symbols/refs for `.go`; reuse schema v4 + MCP `lookup_symbol` / `find_references`; fail-soft to text chunks | 2026-09-05 | [adr/001-code-symbols.md](./adr/001-code-symbols.md) | Completed via spec→implement pipeline |
| `opt-code-symbols-ts` | TypeScript/JavaScript Analyzer (Node worker, e.g. ts-morph or equivalent): units/symbols/refs for `.ts` / `.tsx` / `.js` / `.jsx`; reuse schema + MCP tools; fail-soft when Node missing | 2026-09-05 | [adr/001-code-symbols.md](./adr/001-code-symbols.md) | Completed via spec→implement pipeline |
| `opt-code-symbols-csharp` | C# Analyzer (Roslyn-oriented worker): units/symbols/refs for `.cs`; reuse schema + MCP tools; fail-soft when `dotnet` missing | 2026-09-05 | [adr/001-code-symbols.md](./adr/001-code-symbols.md) | Completed via spec→implement pipeline |
| `opt-search-path-allowset` | Constrained retrieve: rank inside a caller-supplied path allow-set (`path_prefixes` / `paths`) on `POST /v1/search` and `search_local` — policy-dumb, no identity/ACL in Searchify, no post-trim starvation (Groundline identity-trimmed retrieve) | 2026-10-28 | [architecture.md](./architecture.md#path-allow-set-constrained-retrieve) | lean implement on feature/opt-search-path-allowset |
| `opt-search-leg-scores` | Per-leg scores for Groundline evidence gate: additive `keyword_score` / `vector_score` (+ optional ranks) on search hits; keep fused `score`; omit null for missing legs; no refuse/ACL policy in Searchify | 2026-10-28 | [architecture.md](./architecture.md#per-leg-scores) | lean implement on feature/opt-search-leg-scores |
| `opt-watch-default-branch` | Index or rescan a git working tree only while it is on the remote default branch, so a checkout does not recovery-scan every watch root | 2026-11-09 | [architecture.md](./architecture.md#default-branch-watch-opt-watch-default-branch) | Watcher indexes a git work tree only on the remote default branch |
| `opt-local-rerank` | Offline local rerank via kjarni-go cross-encoder (`NewReranker` / `minilm-l6-v2-cross-encoder`) for `search_local` and `POST /v1/search` when `rerank: true`; keep LangSearch as optional cloud path; isolate RSS like embed workers (process worker preferred); config selects local, langsearch, or auto — [#111](https://github.com/SpektrNO/searchify/issues/111) | 2026-11-29 | [architecture.md](./architecture.md) | MCP 0.9.4: SEARCHIFY_RERANK_BACKEND + process worker |
| `opt-search-file-phrase` | Exact phrase support in `search_file` (line scanner): preserve `"..."` as contiguous substring match on a line (case folding per existing `case_sensitive`); keep unquoted multi-token behavior documented. Separate from FTS5 `opt-term-op` — `search_file` does not use `chunks_fts`. | 2026-12-09 | [architecture.md](./architecture.md) | MCP 0.10.0: closed quotes in search_file are one line substring |
| `opt-term-op` | Keyword query controls for `search_local` / `POST /v1/search`: (1) **exact phrase** — preserve `"..."` as FTS5 phrase queries (adjacent tokens in one chunk; default overlap 256 bytes helps boundary cases); (2) optional `term_op=and\|or` (default `and`) to join unquoted tokens / phrase units. No free-form boolean language in the query string. Prefer hybrid when `vector_ready` for routine multi-word questions; use `or` or multiple keyword calls for alternate-name surveys. | 2026-12-09 | [architecture.md](./architecture.md) | MCP 0.11.0: FTS5 phrase and term_op on search_local / POST /v1/search |
| `opt-rest-v1-remove` | Plain REST `POST /v1/remove` twin of `remove_paths` (`paths`) for app-driven index cleanup | 2026-12-12 | [handoffs/archive/2026-12-12-opt-rest-v1-remove.md](./handoffs/archive/2026-12-12-opt-rest-v1-remove.md) | POST /v1/remove twin of remove_paths |
| `opt-folder-tree` | MCP tool (optional REST twin) to return a directory tree under `SEARCHIFY_ROOTS`: folders (and optionally files) as a nested structure, scoped by optional path/prefix and depth; respect walk excludes (`node_modules`, `SEARCHIFY_EXCLUDE_*`, etc.). Distinct from flat `list_indexed_files` (index inventory only) — this is an on-disk (or root-scoped) tree for agent navigation | 2026-12-14 | [architecture.md](./architecture.md) | MCP folder_tree + GET /v1/folder_tree; serverVersion 0.12.0 |
| `opt-kjarni-gpu` | Optional `SEARCHIFY_EMBED_DEVICE=cpu` or `gpu` (kjarni `WithDevice`) for embed and local rerank; default CPU; document GPU prerequisites and fail clearly when GPU is unavailable — [#121](https://github.com/SpektrNO/searchify/issues/121) | 2026-12-21 | [architecture.md](./architecture.md) | MCP 0.12.1: SEARCHIFY_EMBED_DEVICE=cpu|gpu; default cpu; GPU fail-clear |