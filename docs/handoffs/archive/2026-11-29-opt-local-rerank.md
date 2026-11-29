# Handoff: Offline local rerank (kjarni cross-encoder)

**Status:** done  
**Created:** 2026-11-29  
**Specifier:** spec complete  
**Developer:** implementer

## GitHub tracking

| Field | Value |
|-------|-------|
| Feature id | `opt-local-rerank` |
| Parent issue | #111 — https://github.com/SpektrNO/searchify/issues/111 |
| Open tasks | _(none)_ |
| Closed | `spec` (#112), `engine` (#113), `verify` (#114), `docs` (#115) |

Task order: `spec` → `engine` → `verify` → `docs` (no `audit` task for this feature)

## Intent

Add offline local cross-encoder rerank via kjarni-go (`NewReranker` / default MiniLM cross-encoder) for `search_local` and `POST /v1/search` when `rerank: true`, keep LangSearch as an optional cloud path, and isolate ONNX RSS from the long-lived MCP/HTTP process the same way embed workers do (process worker preferred), selectable via config (`local` | `langsearch` | `auto`).

## Context (current behavior)

- Today `rerank: true` always calls LangSearch `POST /v1/rerank` through `internal/web.Client` / `rank.RerankWithClient`.
- `executeSearchLocal` **rejects** `rerank=true` when `LANGSEARCH_API_KEY` is unset (before search).
- Candidates are the already-trimmed search hits (≤ `limit`, hard max 50); docs = hit `snippet` strings; scores on hits become LangSearch relevance scores.
- Timing already exposes `timing.rerank_ms`.
- kjarni-go **v0.8.2** (already required): `kjarni.NewReranker(opts...)` loads the default cross-encoder (Searcher name `minilm-l6-v2-cross-encoder` / cache folder `cross-encoder_ms-marco-MiniLM-L-6-v2`). API: `Rerank` / `RerankTopK` → `{Index, Score, Document}`; `Close()`.
- Embed precedent (`opt-embed-worker`): `SEARCHIFY_EMBED_BACKEND=process` spawns short-lived `searchify embed --file` so the parent never loads ONNX.

## Technical contract

| Area | Requirement |
|------|-------------|
| MCP `search_local` | Keep input `rerank` (bool, default `false`). Update jsonschema / tool description: rerank uses configured backend (local kjarni and/or LangSearch), not “LangSearch only”. Response shape unchanged (`count`, `results[]`, `duration_ms`, `timing` incl. `rerank_ms`). Hit `score` becomes the chosen reranker’s relevance score; per-leg fields (`keyword_*` / `vector_*`) stay as pre-rerank decorations when present. |
| REST `POST /v1/search` | Same `rerank` bool and semantics as MCP (already shares `executeSearchLocal`). Error mapping: actionable 400-class messages for missing/misconfigured backend (extend `isClientSearchError` as needed). |
| CLI process worker | Add `searchify rerank` worker subcommand used only by the process-local backend (mirrors `embed` / `extract`). Prefer JSON stdin → JSON stdout (query + documents + optional `top_n`); progress/diagnostics on stderr. Parent never imports/loads kjarni when local mode is `process`. |
| Provider config | New env `SEARCHIFY_RERANK_BACKEND` ∈ `local` \| `langsearch` \| `auto` (case-insensitive; trim). **Default: `auto`.** Invalid value → fail at `config.Load` with clear list of allowed values. |
| Local isolation | New env `SEARCHIFY_RERANK_LOCAL_BACKEND` ∈ `process` \| `onnx`. **Default: `process`.** Only applies when the selected provider is local. `process` = spawn `searchify rerank` (parent never loads ONNX). `onnx` = in-process `kjarni.NewReranker` inside the MCP/`serve` process (lower latency, RSS risk — same trade-off as embed `onnx`). |
| Provider semantics | See [Provider selection](#provider-selection-searchify_rerank_backend) below. |
| Candidate set | Unchanged: after keyword/vector/hybrid (+ path allow-set), take up to `limit` hits; pass snippets as documents; return up to `top_n=limit` (or all if limit ≤ 0). Empty results → skip rerank (no error). |
| kjarni API | Use `kjarni.NewReranker(kjarni.WithQuiet(true))` (+ later-compatible options only if already wired for embed; do **not** invent cache/device knobs here — see Out of scope). Prefer `RerankTopK` when `top_n < len(docs)`, else `Rerank`. Map `Index` → original hit; set `Score` from kjarni `Score` (float64 on `search.Result`). Always `Close()` the in-process reranker when done (or per worker process exit). |
| LangSearch path | Preserve existing `web.Client.Rerank` / model `langsearch-reranker-v1` behavior when provider is `langsearch` (or `auto` fallback). |
| `index_status` | Additive fields: `rerank_backend` (effective configured value), `rerank_local_backend` (configured local isolation), `local_rerank_available` (bool: process worker + binary resolvable, or onnx path constructible — best-effort; do not download models just to probe). Soften status `message` when local rerank can satisfy `rerank=true` without LangSearch (do not claim “rerank unavailable” solely because the key is missing). Keep `langsearch_configured`. |
| Env surface | Document in README / `.env.example` / CLI help: `SEARCHIFY_RERANK_BACKEND`, `SEARCHIFY_RERANK_LOCAL_BACKEND`; clarify `LANGSEARCH_API_KEY` still required for `search_web` and for `langsearch` / `auto`-fallback rerank. |
| MCP version | Bump `serverVersion` (patch or minor under current `0.9.x` policy used in-repo). |
| Architecture | Must not contradict hybrid/RRF/path-allowset/leg-score contracts. **Docs task** updates `docs/architecture.md` Rank row + diagram edge (rerank is no longer LangSearch-only) and Optional scale note for local rerank RSS. |
| Performance | No hard p95 SLA. Process mode: accept cold-start model load per spawn; document that `onnx` is the latency escape hatch for long-lived serve. Prefer not loading the cross-encoder when `rerank=false`. |
| Acceptance | See [Acceptance criteria](#acceptance-criteria). |

### Provider selection (`SEARCHIFY_RERANK_BACKEND`)

When `rerank=false` → no rerank; env unused for that request.

When `rerank=true`:

| Value | Behavior |
|-------|----------|
| `local` | Always use kjarni local path (`SEARCHIFY_RERANK_LOCAL_BACKEND`). **Never** call LangSearch. Fail with actionable error if worker spawn / model load / score fails. Do **not** require `LANGSEARCH_API_KEY`. |
| `langsearch` | Current cloud path only. Require `LANGSEARCH_API_KEY` (same error text family as today). Ignore local backend for the request. |
| `auto` (default) | Prefer **local** when the local path can be used (process executable resolvable, or onnx constructible). If local init/run fails **and** `LANGSEARCH_API_KEY` is set → fall back to LangSearch once and surface cloud errors if that also fails. If local cannot be used and key is missing → error explaining both: set `SEARCHIFY_RERANK_BACKEND=local` after fixing local, or set `LANGSEARCH_API_KEY`, or set backend to `langsearch`. Do **not** silently skip rerank. |

Pre-flight gate today (`LANGSEARCH_API_KEY is required when rerank=true`) must be replaced by provider-aware checks (key only required for `langsearch`, or for `auto` when local is unavailable).

### Process worker contract (`searchify rerank`)

**Preferred shape** (implementer may adjust names if documented consistently):

- Invocation: `searchify rerank` (no path args; payload on stdin).
- Stdin JSON example: `{"query":"…","documents":["…"],"top_n":10}`
- Stdout JSON example: `{"results":[{"index":1,"score":0.87},…]}` (sorted by relevance, highest first; `index` = input document index).
- Non-zero exit on failure; error text on stderr.
- Worker forces in-process kjarni load in the child only (parent sets env override analogous to embed forcing `SEARCHIFY_EMBED_BACKEND=onnx` in the child).
- Cancelation: honor `context` / kill on parent cancel like embed/extract workers.
- Tests: injectable spawn hook (mirror `spawnEmbedForTest`) so unit tests never need real ONNX.

### MCP / REST input (unchanged fields)

```json
{
  "query": "how are realms partitioned",
  "limit": 10,
  "mode": "hybrid",
  "rerank": true,
  "snippet_max": 300,
  "path_prefixes": null,
  "paths": null
}
```

`rerank` remains the only per-request switch; backend selection is **config/env only** (no per-request `rerank_backend` in v1).

## Touchpoints

Best guess — implementer confirms:

- `internal/config` — parse/validate new env vars; defaults
- `internal/rank` — pluggable rerank facade (local + LangSearch); keep thin LangSearch wrappers
- New local kjarni adapter + process spawn (likely under `internal/rank` and/or `internal/local` / `cmd/searchify`)
- `cmd/searchify` — `rerank` subcommand + help text for new env vars
- `internal/mcp/tools_search_local.go`, `rest_v1.go`, `tools_index_status.go`, `server.go` (version)
- Tests: provider selection matrix; process spawn injection; LangSearch path regression; no key + `local` succeeds path (mocked); `auto` fallback
- Docs (later task): README, architecture, troubleshooting (local vs LangSearch 500s), `.env.example`

Must not contradict [architecture.md](../architecture.md) search modes, path allow-set, or per-leg score semantics. Flag: architecture currently states rerank “delegates to `internal/web`” — update in `docs` task, not by silently changing search math.

## Out of scope

- `opt-kjarni-model-cache` (#116) — `WithCacheDir` / `WithModelPath` pinning
- `opt-kjarni-gpu` (#121) — `SEARCHIFY_EMBED_DEVICE` / `WithDevice`
- Selecting alternate cross-encoder model IDs beyond kjarni’s default `NewReranker()`
- Per-request backend override in MCP/REST body
- Persistent long-lived rerank daemon (beyond short-lived process spawn or in-process `onnx`)
- Rerank result caching / quota dashboards
- Changing RRF, hybrid fusion, candidate generation, or `limit` max
- `search_web` behavior changes
- Closing parent feature issue #111 (PR `Closes #111` only in Phase 3)

## Risks / notes

- **Cold start:** process-per-request loads the cross-encoder each time → multi-second `rerank_ms` possible; document; `onnx` for serve latency.
- **RSS:** in-process `onnx` can pin multi-GB native memory in the MCP/HTTP process — same class of issue as embed; default stays `process`.
- **Auto fallback:** first local failure then cloud can add latency; acceptable for v1; errors must name which backend failed.
- **Snippets as docs:** unchanged from LangSearch path; short `snippet_max` may weaken cross-encoder quality — not fixed here.

## Acceptance criteria

1. `SEARCHIFY_RERANK_BACKEND=local` + `rerank: true` reorders hits **without** `LANGSEARCH_API_KEY` (mocked or real kjarni in integration).
2. `SEARCHIFY_RERANK_BACKEND=langsearch` + `rerank: true` without key → clear error (regression of today’s gate).
3. `SEARCHIFY_RERANK_BACKEND=auto` (default): uses local when available; falls back to LangSearch when local cannot run and key is set; errors clearly when neither works.
4. Default `SEARCHIFY_RERANK_LOCAL_BACKEND=process`: parent process does not load kjarni/ONNX for rerank; child `searchify rerank` does (assert via injectable spawn / env override pattern like embed).
5. `SEARCHIFY_RERANK_LOCAL_BACKEND=onnx` runs in-process (for latency / tests).
6. `rerank: false` unchanged; hybrid/keyword/vector without rerank never touch kjarni or LangSearch rerank.
7. MCP `search_local` and REST `POST /v1/search` share behavior; `timing.rerank_ms` set when rerank runs.
8. `index_status` reports new rerank fields; message does not claim rerank impossible when local can serve it.
9. `go test ./...` green; Windows build still considered (no cgo — kjarni purego already).
10. Invalid `SEARCHIFY_RERANK_BACKEND` / `SEARCHIFY_RERANK_LOCAL_BACKEND` fail at config load with allowed values listed.

---

## Implementation result

### Changes

- `SEARCHIFY_RERANK_BACKEND=local|langsearch|auto` (default **auto**) and `SEARCHIFY_RERANK_LOCAL_BACKEND=process|onnx` (default **process**) in `internal/config`.
- `internal/rank.Service` facade: local process/onnx + LangSearch; auto prefer-local with named fallback errors; injectable `SpawnProcess` / `RunONNX` for tests.
- CLI `searchify rerank`: JSON stdin → JSON stdout; child loads kjarni in-process only.
- MCP/REST: provider-aware preflight; `rerankResults` uses facade; `index_status` adds `rerank_backend`, `rerank_local_backend`, `local_rerank_available`; softened LangSearch-missing message; MCP **0.9.4**.
- Docs: README env + `search_local` semantics; architecture Rank row + diagram + optional-scale note; troubleshooting local vs LangSearch; `.env.example`.

### Verification

- [x] `go test ./...` (config/rank/mcp provider matrix + spawn injection + LangSearch gate regression)
- [x] `go build -o bin/searchify ./cmd/searchify`
- [ ] Manual: real kjarni process/onnx rerank on a corpus (downloads cross-encoder on first use; multi-second cold start in process mode)

### Deviations from spec

- None

### Follow-ups

- `opt-kjarni-model-cache` / `opt-kjarni-gpu` remain separate backlog items.

---

## Handoff summary (for developer)

- Implement provider env `SEARCHIFY_RERANK_BACKEND=local|langsearch|auto` (default **auto**) and local isolation `SEARCHIFY_RERANK_LOCAL_BACKEND=process|onnx` (default **process**).
- Wire `rerank: true` on MCP `search_local` + REST `POST /v1/search` through a facade: kjarni `NewReranker` locally, LangSearch unchanged as cloud path; replace the hard “key required” preflight with provider-aware rules.
- Prefer short-lived `searchify rerank` JSON worker so the long-lived server never loads ONNX (embed-worker pattern); keep `onnx` for in-process latency.
- Extend `index_status`; bump MCP version; leave model-cache/GPU/model-picker to later backlog items.
- Acceptance: local works offline, langsearch regression holds, auto fallback + clear errors, process spawn injectable in tests, `go test ./...` green.
