# Handoff: Optional kjarni GPU (`SEARCHIFY_EMBED_DEVICE`)

**Status:** done  
**Created:** 2026-12-21  
**Specifier:** spec complete  
**Developer:** complete

## GitHub tracking

| Field | Value |
|-------|-------|
| Feature id | `opt-kjarni-gpu` |
| Parent issue | #121 — https://github.com/SpektrNO/searchify/issues/121 |
| Open tasks | _(none — spec/engine/verify/docs closed)_ |
| Closed | `spec` (#122), `engine` (#123), `verify` (#124), `docs` (#125) |

Task order: `spec` → `engine` → `verify` → `docs` (no `audit` task for this feature)

## Intent

Let operators opt kjarni embed and local rerank onto GPU via `SEARCHIFY_EMBED_DEVICE=cpu|gpu` (kjarni `WithDevice`), keep CPU as the default, and fail clearly when GPU is requested but unavailable — including process workers that inherit the setting.

## Context (current behavior)

- kjarni-go **v0.8.2** (already required). `kjarni.WithDevice(device string)` accepts `"cpu"` or `"gpu"`. `applyOptions` defaults device to `"cpu"`. `deviceCode` maps only the exact string `"gpu"` to `KJARNI_DEVICE_GPU` (1); any other string, including `"GPU"`, `"cuda"`, and `"metal"`, maps to CPU. Searchify must **not** rely on that silent fallback.
- `kjarni.NewEmbedder` / `kjarni.NewReranker` return `*kjarni.KjarniError` with `Code == kjarni.ErrGpuUnavailable` (6) when GPU is requested and the engine cannot use it.
- Searchify today never passes `WithDevice`. Embed: `internal/local/embedder.go` `newKjarniEmbedder` → `kjarni.NewEmbedder(model, kjarni.WithQuiet(true))`. Local rerank: `internal/rank/local.go` and `cmd/searchify/rerank.go` → `kjarni.NewReranker(kjarni.WithQuiet(true))`.
- Query embed for `mode=vector` / `hybrid` happens **in the long-lived MCP/`serve` process** via `Service.getEmbedder()`, even when index uses `SEARCHIFY_EMBED_BACKEND=process`.
- Process embed worker: parent `spawnEmbedFile` inherits `os.Environ()` and overrides only `SEARCHIFY_EMBED_BACKEND=onnx`, `SEARCHIFY_SKIP_EMBED=0`, and temp dirs. Child `searchify embed` calls `config.Load()`.
- Process rerank worker: parent `rank.RerankProcess` inherits env and overrides only `SEARCHIFY_RERANK_LOCAL_BACKEND=onnx`. Child `searchify rerank` does **not** call `config.Load()` today (so it does not require `SEARCHIFY_ROOTS`).
- `SEARCHIFY_EMBED_ENGINE=ollama|http` does not load kjarni for vectors. Local rerank still loads kjarni regardless of embed engine.
- kjarni-go README platforms: Linux amd64, Windows amd64. The binding documents `WithDevice` and `ErrGpuUnavailable`; it does **not** document CUDA/driver versions. Docs must not invent those.
- Architecture does not mention device selection. This feature adds an optional kjarni load option and does not change search math, storage, or MCP tool I/O except an additive `index_status` field.

## Technical contract

| Area | Requirement |
|------|-------------|
| MCP tools | No new tools. No new `search_local` arguments. Device is **config/env only**. Additive `index_status.embed_device` (`"cpu"` or `"gpu"`, effective configured value after defaulting). Do **not** probe GPU or download models for status. Keep existing embed/rerank status fields. |
| REST | `POST /v1/search` unchanged request/response. `GET /v1/stats` is inventory, not config — do not add device there. GPU-unavailable on vector/hybrid or local rerank is a runtime failure: map like other embed/rerank runtime errors (today **500** unless already classified as a client error). Invalid env never reaches REST: process fails at `config.Load`. |
| CLI | `searchify embed` honors the env (already `config.Load`). `searchify rerank` must honor the same device **without** requiring `SEARCHIFY_ROOTS` (parse the env with the shared validator). CLI help lists `SEARCHIFY_EMBED_DEVICE`. |
| Search mode | keyword / vector / hybrid math unchanged. Device only affects how kjarni loads for embed/rerank. Keyword search must not load kjarni and must succeed even when `device=gpu` and GPU is missing. |
| Vectors | Same model + same dims on CPU or GPU. Switching device does **not** clear `chunk_vectors` and does **not** require `embed --force`. |
| Performance | No hard p95 SLA. GPU is optional throughput/latency; default remains CPU. Do not auto-switch devices. |
| Acceptance | See [Acceptance criteria](#acceptance-criteria). |

### Env: `SEARCHIFY_EMBED_DEVICE`

| Input | Result |
|-------|--------|
| unset, empty, or whitespace | effective **`cpu`** |
| `cpu` / `CPU` / `Cpu` (trim + case-insensitive) | `cpu` |
| `gpu` / `GPU` / `Gpu` | `gpu` |
| anything else (`cuda`, `metal`, `auto`, `1`, `onnx`) | **fail `config.Load`** with allowed values `cpu`, `gpu` |

Rules:

1. One env applies to **kjarni embed and kjarni local rerank**. Do not add `SEARCHIFY_RERANK_DEVICE`.
2. After parse, the value passed to `kjarni.WithDevice` is the lowercase canonical `"cpu"` or `"gpu"` only.
3. Always pass `kjarni.WithDevice(canonical)` together with existing `WithQuiet(true)` on every kjarni `NewEmbedder` / `NewReranker` Searchify constructs. Do not omit the option and hope for kjarni’s default.
4. `config.Load` **must not** initialize kjarni or probe GPU. Invalid enum fails load; missing GPU fails later at model construct.
5. Empty/manual test `Config` (no Load): treat unset device as `cpu` (same idea as other `Effective*` helpers).
6. `SEARCHIFY_EMBED_ENGINE=ollama` or `http`: still parse/validate the env at Load; Ollama/HTTP embed **ignore** device. Local rerank still uses the device.
7. `SEARCHIFY_EMBED_BACKEND=none` / skip-embed: still parse/validate; device is unused until a kjarni embedder or reranker is actually loaded (vector query on an existing index, `searchify embed`, local rerank).

Constant: `EnvEmbedDevice = "SEARCHIFY_EMBED_DEVICE"`.

### Where `WithDevice` must apply

| Load site | When |
|-----------|------|
| `newKjarniEmbedder` | Index `backend=onnx`; CLI `searchify embed` (including process-worker child); MCP/`serve` query embed for vector/hybrid |
| `rank.RerankLocalONNX` | `SEARCHIFY_RERANK_LOCAL_BACKEND=onnx` in the MCP/`serve` process |
| `cmd/searchify/rerank.go` | Process-worker child (`SEARCHIFY_RERANK_LOCAL_BACKEND=process`) |

Ollama/HTTP embedders: no kjarni device option.

### Process-worker inheritance

Default deployments use process isolation. Device **must** reach the child that actually loads kjarni.

**Embed (`SEARCHIFY_EMBED_BACKEND=process`)**

- Parent spawn already inherits parent env except the documented overrides. Keep that. Do **not** strip `SEARCHIFY_EMBED_DEVICE`.
- Prefer also writing the canonical `SEARCHIFY_EMBED_DEVICE` into the child env (same `environWith` pattern) so the worker cannot miss a Load-defaulted value.
- Child `config.Load()` + kjarni embed path must apply `WithDevice`.

**Rerank (`SEARCHIFY_RERANK_LOCAL_BACKEND=process`)**

- Parent spawn inherits env; today it only overrides `SEARCHIFY_RERANK_LOCAL_BACKEND`. Do **not** strip `SEARCHIFY_EMBED_DEVICE`. Prefer writing the canonical value into the child env.
- Child `searchify rerank` today does not load full config. It **must** read and validate `SEARCHIFY_EMBED_DEVICE` with the same parser as `config.Load` (shared helper). Invalid value → non-zero exit, message on stderr, no model load.
- Child must **not** start requiring `SEARCHIFY_ROOTS` solely for this feature.
- Child `NewReranker` must pass `WithDevice(canonical)`.

Injectable spawn tests (embed `spawnEmbedForTest` / rerank `SpawnProcess`) stay; add coverage that spawn env construction preserves or sets the device (unit-level `environWith` / child-parse test is enough; do not require real ONNX).

### Fail clearly when GPU is unavailable

When effective device is `gpu` and kjarni cannot use GPU:

1. **Do not** retry on CPU. **Do not** treat kjarni’s unknown-string→CPU mapping as success.
2. Detect `errors.As` `*kjarni.KjarniError` with `Code == kjarni.ErrGpuUnavailable`. Also treat a construct error whose text clearly reports GPU unavailable if the typed error is wrapped.
3. Return/wrap an actionable error that includes at least: `SEARCHIFY_EMBED_DEVICE=gpu`, that GPU is unavailable, and that the operator should set `SEARCHIFY_EMBED_DEVICE=cpu` (or unset) or fix GPU prerequisites. Keep the kjarni message.
4. Example shape (wording may vary; tokens below must appear):  
   `kjarni GPU unavailable (SEARCHIFY_EMBED_DEVICE=gpu): <kjarni message>; set SEARCHIFY_EMBED_DEVICE=cpu or fix GPU prerequisites`
5. Same wrapping on embed construct **and** local rerank construct (in-process and worker stderr).
6. `SEARCHIFY_RERANK_BACKEND=local`: the search fails with that local error.
7. `SEARCHIFY_RERANK_BACKEND=auto`: GPU failure is a **local** failure. Existing auto behavior stays: if `LANGSEARCH_API_KEY` is set, fall back to LangSearch once; otherwise return the local error. This is cloud fallback, not silent CPU fallback.
8. `device=cpu` (default): behavior matches today; no GPU probe.

`config.Load` invalid enum example: `SEARCHIFY_EMBED_DEVICE must be one of: cpu, gpu (got "cuda")`.

### `index_status`

Additive field:

```json
"embed_device": "cpu"
```

or `"gpu"` after defaulting. Report configured effective value even when the current embed engine is Ollama/HTTP (operators still see what local rerank would use). Do not add a `gpu_available` probe.

### MCP version

Bump `serverVersion` from `0.12.0` to **`0.12.1`** (additive status field; no tool contract change). Update contract tests that assert `0.12.0`.

### Docs (docs task)

Document in README env table, CLI help, `.env.example`, `docs/architecture.md` optional-scale, `docs/troubleshooting.md`, and `docs/how-to-setup.md` if that page lists prerequisites:

- Default CPU; GPU is opt-in.
- Applies to kjarni embed (index worker, `searchify embed`, query embed) **and** local rerank (process child and `onnx`).
- Process workers inherit the env.
- GPU prerequisites Searchify can actually stand behind: kjarni-go v0.8.2 `WithDevice("gpu")`; platforms kjarni documents (Linux amd64, Windows amd64); kjarni returns GPU unavailable when the engine cannot use GPU. If a working GPU stack is missing, Searchify fails the kjarni load — it does not fall back to CPU. **Do not invent CUDA/cuDNN/driver versions** the Go binding does not document.
- Recovery: `SEARCHIFY_EMBED_DEVICE=cpu` or unset.
- Ollama/HTTP embed ignore device; local rerank still honors it.
- No re-embed required when switching cpu/gpu.

### Architecture

Must not contradict hybrid/RRF, path allow-set, embed backend/engine, or local-rerank contracts. Docs task adds a short optional-scale note: kjarni device via `SEARCHIFY_EMBED_DEVICE` (default CPU; GPU opt-in; fail clear). No architecture conflict to resolve before implement.

## Touchpoints

Best guess — implementer confirms:

- `internal/config` — parse/validate `SEARCHIFY_EMBED_DEVICE`; `EffectiveEmbedDevice()`; tests
- `internal/local/embedder.go` — pass `WithDevice`; wrap GPU-unavailable
- `internal/local/embed_files.go` — keep/inherit or set device on embed worker env
- `internal/rank/local.go`, `internal/rank/process.go` — `WithDevice` + wrap; inherit/set device on rerank worker env
- `cmd/searchify/rerank.go`, `cmd/searchify/main.go` help
- `internal/mcp/tools_index_status.go`, `server.go` (`serverVersion` **0.12.1**), contract tests
- Tests: config matrix; default cpu; invalid fails load; worker env; rerank worker parse without `SEARCHIFY_ROOTS`; GPU wrap unit-tested with a fake `KjarniError` (no real GPU required in CI)
- Docs task: README, architecture, troubleshooting, `.env.example`, how-to-setup if needed

## Out of scope

- `opt-kjarni-model-cache` (#116) — `WithCacheDir` / `WithModelPath`
- Separate embed vs rerank devices
- Per-request MCP/REST device override
- Auto device selection (`auto`) or silent GPU→CPU fallback
- Multi-GPU / device index (`cuda:0`)
- Changing default away from CPU
- Changing embed backend/engine, rerank providers, RRF, or vector storage
- Probing GPU in `index_status` / healthz
- Shipping GPU drivers or documenting unpublished kjarni CUDA versions
- Closing parent feature issue #121 (PR `Closes #121` only in Phase 3)

## Risks / notes

- **kjarni silent CPU:** passing raw `"GPU"` without Searchify lowercasing would run on CPU while the operator asked for GPU. Always canonicalize before `WithDevice`.
- **Query path:** process embed backend does not keep ONNX out of the MCP process at search time; GPU query embed still loads kjarni in the parent.
- **WSL2:** a Windows GPU is often invisible inside Linux. `gpu` there should fail clearly, not appear to work on CPU.
- **auto rerank:** GPU miss + LangSearch key can hide the local GPU error behind a successful cloud rerank; local-only setups must see the GPU error.
- **CI:** no GPU assumed. Automated tests cover parse, wiring, env inheritance, and error wrapping. Real GPU load is manual.

## Acceptance criteria

1. Unset / empty `SEARCHIFY_EMBED_DEVICE` → effective `cpu`; kjarni loads with `WithDevice("cpu")`; existing CPU tests stay green.
2. `SEARCHIFY_EMBED_DEVICE=gpu` (any documented casing) → kjarni embed **and** local rerank construct with `WithDevice("gpu")`.
3. Invalid value (`cuda`, `metal`, `auto`, …) fails `config.Load` and fails `searchify rerank` before model load; error lists `cpu`, `gpu`.
4. When device is `gpu` and kjarni returns GPU unavailable, Searchify errors name `SEARCHIFY_EMBED_DEVICE=gpu` and tell the operator to use `cpu` or fix GPU; **no** silent CPU retry.
5. Process embed worker and process rerank worker use the same device as the parent (env inherited and/or explicitly set; child applies `WithDevice`). Rerank worker still does not require `SEARCHIFY_ROOTS`.
6. `SEARCHIFY_EMBED_ENGINE=ollama|http`: remote embed ignores device; local rerank still uses it.
7. Keyword search with `device=gpu` and no GPU still works (no kjarni load).
8. Switching cpu↔gpu does not invalidate existing vectors.
9. `index_status.embed_device` reports the effective value; `serverVersion` is `0.12.1`. MCP `search_local` / REST `POST /v1/search` request shapes unchanged.
10. `SEARCHIFY_RERANK_BACKEND=local` surfaces the GPU error; `auto` may still fall back to LangSearch when the key is set.
11. `go test ./...` green; Windows amd64 build still considered (kjarni purego, no cgo).
12. Docs (docs task) cover env, worker inheritance, GPU fail-clear, and kjarni-backed prerequisites without invented driver versions.

## Implementation result

### Changes

- `SEARCHIFY_EMBED_DEVICE=cpu|gpu` (default `cpu`, trim + case-insensitive). Invalid values fail `config.Load`. `ParseEmbedDevice` / `EffectiveEmbedDevice` live in `internal/config`.
- Every kjarni `NewEmbedder` / `NewReranker` passes canonical `WithDevice` with `WithQuiet(true)`: `internal/local/embedder.go`, `internal/rank/local.go`, `cmd/searchify/rerank.go`.
- Process embed and rerank workers write the canonical device into child env. `searchify rerank` parses the env without `SEARCHIFY_ROOTS` and fails before model load on invalid values.
- GPU unavailable (`*kjarni.KjarniError` `ErrGpuUnavailable`, or wrapped text) returns an actionable error naming `SEARCHIFY_EMBED_DEVICE=gpu` and recovery via `cpu`/unset. No CPU retry. `auto` rerank still falls back to LangSearch when the key is set.
- Additive `index_status.embed_device`. MCP `serverVersion` **0.12.1**. Search request shapes unchanged. Device is not stored in embed identity meta.
- Docs: README env + device section, CLI help, `.env.example`, architecture optional-scale, troubleshooting, how-to-setup. Prerequisites limited to kjarni-go v0.8.2 and documented platforms.

### Verification

- [x] How tested: `go test ./...`; `go build` Linux + Windows amd64; CLI help lists `SEARCHIFY_EMBED_DEVICE`; `searchify rerank` with `cuda` and no `SEARCHIFY_ROOTS` exits 1; `config.Load` / `index` rejects `cuda`. Unit tests cover parse matrix, worker env, GPU wrap with fake `KjarniError`, keyword search with `device=gpu`, device switch keeping vectors, Ollama embed ignoring device, `index_status.embed_device`, contract `0.12.1`.
- [x] What remains manual: real GPU load on Linux/Windows amd64; WSL2 `gpu` should fail clearly if the device is invisible.

### Deviations from spec

- None

### Follow-ups

- Manual GPU smoke test on a host where kjarni can actually use GPU.

---

## Handoff summary (for developer)

- Add `SEARCHIFY_EMBED_DEVICE=cpu|gpu` (default **cpu**, case-insensitive); invalid values fail `config.Load`. Always pass canonical `kjarni.WithDevice` on kjarni embed **and** local rerank.
- Apply the device on in-process loads **and** process workers: embed child already `config.Load`s; `searchify rerank` must parse the same env **without** requiring `SEARCHIFY_ROOTS`; do not strip the env on spawn.
- GPU requested but unavailable → fail with an actionable error; **never** silent CPU fallback. `auto` rerank may still fall back to LangSearch per existing rules.
- Additive `index_status.embed_device`; bump MCP to **0.12.1**; no new MCP/REST search fields; no re-embed on device change. Ollama/HTTP embed ignore device; local rerank still honors it.
- Docs: default CPU, GPU opt-in, worker inheritance, fail-clear, and kjarni-documented prerequisites only (no invented CUDA versions).
