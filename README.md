# Searchify

Searchify is a local-first hybrid search MCP server for Cursor and other agents: SQLite FTS5 plus vectors with RRF fusion, code symbol lookup, and optional web search. Unlike bare `rg` or a hosted vector DB / RAG SaaS, it gives agents a path-allowlisted MCP and REST index that runs on your machine with pluggable local embed backends (kjarni, Ollama, or HTTP).

![Architecture: clients → MCP/REST → searchify → SQLite FTS5 + vectors](docs/assets/architecture.svg)

![Terminal demo: index then hybrid search via MCP](docs/assets/demo.png)

## Quickstart

```bash
git clone https://github.com/SpektrNO/searchify.git
cd searchify
go mod tidy
go build -o bin/searchify ./cmd/searchify

export SEARCHIFY_ROOTS="/path/to/code,/path/to/docs"
./bin/searchify index --skip-embed "$SEARCHIFY_ROOTS"   # fast FTS-only first pass
./bin/searchify mcp stdio                               # Cursor MCP transport
# later, for hybrid/vector: ./bin/searchify embed --force
```

Cursor MCP snippet (edit the absolute path and roots):

```json
{
  "mcpServers": {
    "searchify": {
      "command": "/ABS/PATH/TO/bin/searchify",
      "args": ["mcp", "stdio"],
      "env": {
        "SEARCHIFY_ROOTS": "/path/to/code,/path/to/docs"
      }
    }
  }
}
```

Full setup (HTTP server, Poppler, Windows): [docs/how-to-setup.md](docs/how-to-setup.md).

## What you get

- **Hybrid local search** — keyword (BM25/FTS5), vector cosine, or RRF hybrid; optional rerank (local kjarni cross-encoder and/or LangSearch)
- **Agent surfaces** — MCP stdio (recommended for Cursor) or Streamable HTTP MCP + REST `POST /v1/search`, `POST /v1/index`, `POST /v1/remove`, `GET /v1/files`, `GET /v1/folder_tree`, `GET /v1/stats`
- **Code symbols** — `lookup_symbol` / `find_references` for Python, Go, TypeScript/JS, C#
- **Ops** — path allowlists, prune orphans, optional fsnotify watch, PDF/Office extract, local embed workers
- **Benchmarks** — `make bench` (keyword + hybrid, report-only)

## Docs

- [**Contributing**](CONTRIBUTING.md) — build, test, branches, feature/PR workflow
- [**Code of conduct**](CODE_OF_CONDUCT.md) — community standards (Contributor Covenant)
- [**Security policy**](SECURITY.md) — reporting vulnerabilities, threat model, safe config
- [**Setup & run**](docs/how-to-setup.md) — install, index, MCP stdio, HTTP server
- [Architecture](docs/architecture.md)
- [Launch playbook](docs/launch-playbook.md) — visibility / launch checklist
- [Blog outline: hybrid local search](docs/blog-outline-hybrid-local-search.md)
- [v0.9.0 release notes](docs/release-notes-v0.9.0.md)
- [ADRs](docs/adr/README.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Feature backlog](docs/feature-backlog.md)
- [Feature completed](docs/feature-completed.md)
- [GitHub workflow](docs/github-workflow.md)

## Requirements

- Go 1.26+ (required by `go.mod` / excelize)
- `SEARCHIFY_ROOTS` environment variable
- **Poppler** (`pdftotext` on `PATH`) — strongly recommended for PDF indexing (avoids pure-Go PDF hangs/OOM). Optional but needed for reliable PDF text extract; PDF OCR also needs `pdftoppm` (+ Tesseract when `SEARCHIFY_OCR=1`).
- **Optional for code symbols:** `python3` (Python AST), `node` (TypeScript/JS; uses project `typescript` when present), `dotnet` (optional C# Roslyn path; heuristic works without it)

### Install Poppler

**Ubuntu / Debian**

```bash
sudo apt install poppler-utils
pdftotext -v
```

**Windows**

Scoop:

```bat
scoop install poppler
pdftotext -v
```

Chocolatey (admin CMD/PowerShell):

```bat
choco install poppler
pdftotext -v
```

Manual:

1. Download a Windows build from [oschwartz10612/poppler-windows releases](https://github.com/oschwartz10612/poppler-windows/releases) (`Release-*.zip`).
2. Unzip somewhere stable (e.g. `C:\Apps\poppler`).
3. Add the folder that contains `pdftotext.exe` (usually `Library\bin`) to your user **PATH**.
4. Open a **new** CMD/PowerShell window and run `pdftotext -v`.

Searchify must see `pdftotext` in the same environment as `searchify.exe` (restart the terminal after changing PATH).

### Windows env batch file

To avoid retyping variables each session, copy the example and edit paths:

```bat
copy scripts\searchify-env.example.bat C:\Apps\searchify-env.bat
notepad C:\Apps\searchify-env.bat
```

Then in CMD:

```bat
cd /d C:\Apps
call searchify-env.bat
searchify.exe index --skip-embed "%SEARCHIFY_ROOTS%"
REM later, vectors (and after CHUNK_* / EMBED_MODEL changes):
REM set "SEARCHIFY_SKIP_EMBED=0"
REM searchify.exe embed --force
```

Optional one-shot indexer (also copy next to `searchify.exe`):

```bat
copy scripts\searchify-index.example.bat C:\Apps\searchify-index.bat
C:\Apps\searchify-index.bat
```

`call` is required so variables stay in your current CMD window. Use `set "NAME=value"` in the bat (quotes around the whole assignment); do not put quotes inside the value.

## Build

```bash
go mod tidy
go build -o bin/searchify ./cmd/searchify
# or: make build

# Windows amd64 cross-compile (from Linux/WSL):
make build-win
# → bin/searchify.exe
```

## Benchmarks

Report-only latency for local keyword/hybrid (stub embeddings, ~1.2k docs):

```bash
make bench
# or: go test -bench=BenchmarkSearch -benchmem ./internal/local/
```

## Run (stdio MCP)

```bash
export SEARCHIFY_ROOTS="/home/you/dev"
./bin/searchify mcp stdio
```

## Run (HTTP MCP)

Requires a non-empty `SEARCHIFY_HTTP_TOKEN`. Prefer binding to localhost; put TLS termination on a reverse proxy if exposing beyond the machine.

```bash
export SEARCHIFY_ROOTS="/home/you/dev"
export SEARCHIFY_HTTP_TOKEN="dev-secret"
./bin/searchify serve http --addr 127.0.0.1:8080 --path /mcp
# or, from a checkout with .env: make run-http
# GET http://127.0.0.1:8080/healthz → ok
```

`serve http` (and `mcp stdio`) **only serve the API**. They do **not** crawl roots or refresh the index unless you set `SEARCHIFY_WATCH_PATHS` (see [Indexing lifecycle](#indexing-lifecycle)).

Remote MCP config (illustrative; Cursor versions differ — prefer stdio for local):

```json
{
  "mcpServers": {
    "searchify-http": {
      "url": "http://127.0.0.1:8080/mcp",
      "headers": {
        "Authorization": "Bearer dev-secret"
      }
    }
  }
}
```

HTTP mode uses go-sdk **stateless** Streamable HTTP for simpler proxying.

### REST API (same server)

Same Bearer token. Prefer localhost / reverse proxy.

```bash
# Index
curl -sS -X POST http://127.0.0.1:8080/v1/index \
  -H "Authorization: Bearer dev-secret" \
  -H "Content-Type: application/json" \
  -d '{"paths":["/abs/path/to/docs"],"force":false}'

# Remove from index (twin of remove_paths; paths need not exist on disk)
curl -sS -X POST http://127.0.0.1:8080/v1/remove \
  -H "Authorization: Bearer dev-secret" \
  -H "Content-Type: application/json" \
  -d '{"paths":["/abs/path/to/docs/gone.md"]}'

# Search (twin of search_local)
curl -sS -X POST http://127.0.0.1:8080/v1/search \
  -H "Authorization: Bearer dev-secret" \
  -H "Content-Type: application/json" \
  -d '{"query":"path allowlist","mode":"hybrid","limit":10,"snippet_max":1200}'

# Constrained retrieve (rank inside path allow-set before top-k / RRF)
curl -sS -X POST http://127.0.0.1:8080/v1/search \
  -H "Authorization: Bearer dev-secret" \
  -H "Content-Type: application/json" \
  -d '{"query":"path allowlist","mode":"hybrid","limit":10,"path_prefixes":["/abs/path/to/docs/team-a"]}'

# List indexed file paths (optional ?prefix=)
curl -sS "http://127.0.0.1:8080/v1/files" \
  -H "Authorization: Bearer dev-secret"

# On-disk folder tree (optional ?path=&depth=&include_files=)
curl -sS "http://127.0.0.1:8080/v1/folder_tree?depth=2" \
  -H "Authorization: Bearer dev-secret"

# Index stats
curl -sS "http://127.0.0.1:8080/v1/stats" \
  -H "Authorization: Bearer dev-secret"
```

| Method | Path | Body / query |
|--------|------|------|
| `POST` | `/v1/search` | `query`, optional `limit`, `mode`, `term_op` (`and` default, or `or`), `rerank`, `snippet_max`, `path_prefixes`, `paths` |
| `POST` | `/v1/index` | `paths`, optional `force` |
| `POST` | `/v1/remove` | `paths` (exact file or directory prefix; need not exist on disk) |
| `GET` | `/v1/files` | optional `prefix` query (exact path or directory prefix) |
| `GET` | `/v1/folder_tree` | optional `path`, `depth` (default 3; `0` = unlimited up to a hard ceiling), `include_files` |
| `GET` | `/v1/stats` | — (`file_count`, `folder_count`, `vector_chunk_count`, `total_bytes`, `last_index_change`) |

## Indexing lifecycle

Typical flow:

1. **Index once (or on demand)** — CLI `searchify index <paths…>` or REST `POST /v1/index` / MCP `index_paths`.
2. **Serve** — `searchify serve http` or `mcp stdio` answers search/status from the existing SQLite index.
3. **Optional live updates** — set `SEARCHIFY_WATCH_PATHS` so the running server watches those paths (must stay under `SEARCHIFY_ROOTS`).

### What happens on re-index

- Unchanged files (same size + mtime as last index) are **skipped** (`skipped=` in the CLI summary).
- New or modified files are extracted and indexed/updated.
- `--force` (CLI), `make index-force` (loads `.env`, indexes every `SEARCHIFY_ROOTS` entry; safe beside `make run-http`), or `"force": true` (REST/MCP) re-processes every matching file even when metadata is unchanged. HTTP `POST /v1/index` is limited to 60s, so a full tree belongs on the CLI.
- Deletes are **not** inferred by a normal index pass. Use `searchify remove` / `remove_paths` / REST `POST /v1/remove`, or `searchify prune` / `index_prune`, for orphans.

CLI `index` prints progress on **stderr** (`[i/N] indexing …`) so long catalogues are distinguishable from a hang; the final `indexed=` line is on stdout.

Individual file failures do not stop `index` or make it exit with a nonzero status: indexing continues with the next file. Each failure is printed immediately on stderr with its path and reason, even when the final warning list reaches its limit. The summary's `errors=` count records failed files separately from `skipped=` (unchanged files). Configuration, startup, and operation-level failures still exit nonzero. `embed` also continues past individual file errors but retains its nonzero exit status so embedding-worker failures propagate to the parent indexer.

**Large corpora / Windows OOM:** two separate risks:

1. **ONNX embeds** — use `--skip-embed` for FTS first; vectors later via `searchify embed` / `SEARCHIFY_EMBED_BACKEND=process`.
2. **PDF/Office parsers** — by default index runs them in a **short-lived `searchify extract` worker** so parent RAM does not ratchet. PDF text prefers **`pdftotext`** ([Install Poppler](#install-poppler)). Pathological PDFs time out and are **skipped** so indexing continues. (Set `SEARCHIFY_EXTRACT_INPROCESS=1` only for debugging.)

With `SEARCHIFY_EMBED_BACKEND=process` (the default), each per-file embedding worker gets a private temporary directory. Searchify removes it, including Kjarni's extracted native library, after the worker exits, even on failure. The directory is created under the system temp location (`TMPDIR` on Unix; `TMP`/`TEMP` on Windows). This does not clean up old `kjarni-*` directories, cover in-process embedding (`backend=onnx` or standalone `searchify embed`), or guarantee cleanup if the parent process is forcibly terminated.

```bash
# Full vault, keyword-only, PDF/Office via extract workers (recommended first pass)
set SEARCHIFY_INDEX_DIR=C:\temp\searchify-fts
set SEARCHIFY_EXTRACT_TIMEOUT=20s
searchify index --skip-embed "C:\path\to\vault"

# Confirm stderr includes:
#   keyword-only — ONNX/embedder will NOT load
#   PDF/Office/HTML extract in short-lived worker
# A stuck PDF shows skip after the timeout, then the next file continues.
```

`--text-only` is optional (text/code extensions only) for diagnosis — not required for normal vault indexing.

### Watch vs serve

| Mode | Behavior |
|------|----------|
| `serve http` / `mcp stdio` alone | Serves only; index stays as-of the last `index` / `/v1/index` |
| + `SEARCHIFY_WATCH_PATHS` | fsnotify: create/write → reindex (debounced); remove/rename → drop from index. A git work tree is indexed only while it is on the remote default branch |
| + `SEARCHIFY_WATCH_RESCAN` (e.g. `5m`) | Periodic full re-index of watch paths — useful when fsnotify is flaky (OneDrive, some network mounts) |

Without `SEARCHIFY_WATCH_PATHS`, nothing is scanned routinely after serve starts.

### Windows / WSL note

- Native Windows: set env vars in the same CMD/PowerShell session as `searchify.exe` (CMD `set` must not put quotes into the value).
- From WSL2, `localhost` usually is **not** the Windows host. Prefer the default gateway (`ip route show default` → gateway IP) or the Windows LAN IP, e.g. `curl http://172.x.x.x:8080/healthz`. Do not use the `nameserver` from `/etc/resolv.conf` when it is `10.255.255.254`.

## Index and search (CLI)

```bash
export SEARCHIFY_ROOTS="/home/you/dev/spektr/searchify"
export SEARCHIFY_INDEX_DIR="/tmp/searchify-index"   # optional

./bin/searchify index docs/
# stderr progress: index: N indexable file(s) / [i/N] indexing path …
# indexed=N updated=N skipped=N errors=N

# Optional: backfill / repair vectors without re-extracting
./bin/searchify embed docs/
# files=N embedded=N skipped=N errors=N
# or, from a checkout with .env: make embed   (every SEARCHIFY_ROOTS entry)

# Higher-quality embeddings (kjarni): set model then force re-embed
# export SEARCHIFY_EMBED_MODEL=mpnet-base-v2   # or distilbert-base; default minilm-l6-v2
# ./bin/searchify embed --force
# or: make embed-force
```

Then use MCP tools `search_local` and `index_status` from Cursor.

### Embedding models

`SEARCHIFY_EMBED_ENGINE` selects **which stack** produces vectors (`kjarni` default, `ollama`, or `http`). `SEARCHIFY_EMBED_BACKEND` still selects **where** that runs (`process` / `onnx` / `none`). Query and index must use the same engine+model.

**kjarni** (`SEARCHIFY_EMBED_ENGINE=kjarni` or unset):

| `SEARCHIFY_EMBED_MODEL` | Dims | Notes |
|-------------------------|------|--------|
| `minilm-l6-v2` (default) | 384 | Fast, lower quality |
| `mpnet-base-v2` | 768 | Better semantic retrieval; larger download/RSS |
| `distilbert-base` | 768 | Alternate 768-d model |

**Ollama** (local server must be running; use an embedding-capable model):

```bash
export SEARCHIFY_EMBED_ENGINE=ollama
export SEARCHIFY_EMBED_MODEL=nomic-embed-text   # or e.g. qwen3-embedding
# export SEARCHIFY_EMBED_URL=http://127.0.0.1:11434   # default
./bin/searchify embed --force
```

**HTTP** — `POST` JSON `{"model","input"}` to `SEARCHIFY_EMBED_URL`; response `{"embedding":[...]}` or `{"embeddings":[[...]]}`.

Changing engine or model clears existing `chunk_vectors` on the next embed/index write. Prefer `searchify embed --force` after switching. Vector/hybrid search errors if index meta disagrees with env. Keyword search is unaffected.

### Kjarni device (CPU / GPU)

Default is CPU. Set `SEARCHIFY_EMBED_DEVICE=gpu` to load kjarni embed and local rerank with `WithDevice("gpu")`. The same env applies to the process embed worker, `searchify embed`, MCP/`serve` query embed, `SEARCHIFY_RERANK_LOCAL_BACKEND=onnx`, and the `searchify rerank` child. `index_status.embed_device` reports the effective value (`cpu` or `gpu`) and does not probe the GPU.

GPU prerequisites Searchify relies on: kjarni-go v0.8.2 `WithDevice("gpu")` on the platforms kjarni documents (Linux amd64, Windows amd64). If the engine cannot use GPU, kjarni returns GPU unavailable and Searchify fails that load with an error that names `SEARCHIFY_EMBED_DEVICE=gpu` and tells you to set `cpu` (or unset) or fix GPU prerequisites. There is no silent CPU fallback. Keyword search does not load kjarni and still works when `gpu` is set and no GPU is present. Recover with `SEARCHIFY_EMBED_DEVICE=cpu` or unset.

## Cursor configuration

Copy [`.cursor/mcp.json.example`](.cursor/mcp.json.example) into your Cursor MCP settings and adjust paths.

## Environment variables

| Variable | Required | Description |
|----------|----------|-------------|
| `SEARCHIFY_ROOTS` | yes | Comma-separated allowed directory roots (nested entries collapse to the outermost root) |
| `SEARCHIFY_INDEX_DIR` | no | Index path (default: `~/.searchify/index`) |
| `SEARCHIFY_PATH_BASE` | no | Preferred base for relative tool/CLI paths (must be under a root) |
| `SEARCHIFY_WATCH_PATHS` | no | Comma-separated paths to auto-index (under roots); empty disables watch |
| `SEARCHIFY_EXCLUDE_DIRS` | no | Extra directory patterns. Separators: **comma and/or newline**; `#` starts a line comment. Quote the value in `.env` when using newlines so the shell keeps the whole list. A plain name (`bin`) skips every directory with that name. `*` and `?` glob one segment (`*cache*`). A slash pattern matches a directory suffix (`python*/site-packages`, `**/third_party`; `**` spans segments). Built-ins already include `node_modules`, `bin`, `venv`, `.venv`, `site-packages`, `dist-packages`, `__pypackages__`, `.yarn`, `.pnpm-store`, `bower_components`, and `*.egg-info` |
| `SEARCHIFY_EXCLUDE_FILES` | no | Extra file name patterns (comma and/or newline; `#` comments; quote multiline `.env` values). Matched on the base name only, case-insensitively. A plain name (`package-lock.json`, `go.sum`) skips that file anywhere. `*` and `?` glob the name (`*.min.js`, `*_gen.go`). A slash is rejected. Files already indexed stay until `searchify prune` |
| `SEARCHIFY_WATCH_DEBOUNCE` | no | Coalesce fs events (Go duration, default `1s`) |
| `SEARCHIFY_WATCH_RESCAN` | no | Periodic re-index of watch paths (e.g. `5m`); `0`/empty disables |
| `SEARCHIFY_OCR` | no | `1`/`true`/`on` enables OCR for images and scanned-PDF fallback (needs `tesseract` on `PATH`; PDF OCR also needs `pdftoppm`) |
| `SEARCHIFY_OCR_LANG` | no | Tesseract language (default `eng`) |
| `SEARCHIFY_MAX_FILE_BYTES` | no | Skip source files larger than this during index (default `2097152` / 2 MiB) |
| `SEARCHIFY_MAX_EXTRACT_BYTES` | no | Truncate extracted text before chunking (default `524288` / 512 KiB) |
| `SEARCHIFY_MAX_CHUNKS_PER_FILE` | no | Max chunks embedded per file (default `64`) |
| `SEARCHIFY_CHUNK_BYTES` | no | Soft target chunk size in bytes (default `3072`) |
| `SEARCHIFY_CHUNK_OVERLAP` | no | Overlap between consecutive chunks in bytes (default `256`; must be `< CHUNK_BYTES`) |
| `SEARCHIFY_SNIPPET_CHARS` | no | Default search snippet max characters (default `300`, max `8000`; overridable per query via `snippet_max`) |
| `SEARCHIFY_EMBED_BATCH` | no | ONNX batch size (default `1`) |
| `SEARCHIFY_EMBED_BACKEND` | no | `process` (default: spawn `searchify embed` per file), `onnx` (in-process), `none` (FTS only) |
| `SEARCHIFY_EMBED_DEVICE` | no | `cpu` (default) or `gpu`: kjarni embed (index worker, `searchify embed`, query embed) **and** local rerank. Case-insensitive. Invalid values fail startup. GPU is opt-in; if kjarni cannot use GPU, Searchify fails the load and does not fall back to CPU. Ollama/HTTP embed ignore this; local rerank still honors it. Switching cpu↔gpu does not require re-embed. Process workers inherit the env. |
| `SEARCHIFY_EMBED_ENGINE` | no | Vector factory: `kjarni` (default), `ollama`, `http` |
| `SEARCHIFY_EMBED_URL` | ollama/http | Ollama base URL (default `http://127.0.0.1:11434`) or full HTTP embeddings URL |
| `SEARCHIFY_SKIP_EMBED` | no | `1`/`true` — FTS/keyword index only; **do not load ONNX** (same idea as `EMBED_BACKEND=none`) |
| `SEARCHIFY_TEXT_ONLY` | no | `1`/`true` — index passthrough text/code only (disables PDF/Office/HTML extractors; diagnosis aid) |
| `SEARCHIFY_EXTRACT_INPROCESS` | no | `1`/`true` — extract PDF/Office in the index process (default **off**: short-lived `searchify extract` worker) |
| `SEARCHIFY_EMBED_RELOAD` | no | Close/reopen embedder after each file when `backend=onnx` (default **on**; set `0` to disable) |
| `SEARCHIFY_EXTRACT_TIMEOUT` | no | Per-file extract deadline (Go duration, default `30s`) |
| `SEARCHIFY_RERANK_BACKEND` | no | `local` \| `langsearch` \| `auto` (default **auto**): provider for `rerank: true` |
| `SEARCHIFY_RERANK_LOCAL_BACKEND` | no | `process` (default: spawn `searchify rerank`) \| `onnx` (in-process kjarni) |
| `LANGSEARCH_API_KEY` | for web / cloud rerank | Required for `search_web` and for `langsearch` / `auto`-fallback rerank |
| `SEARCHIFY_HTTP_TOKEN` | for HTTP | Bearer token (required to start `serve http`) |
| `SEARCHIFY_HTTP_ADDR` | no | Default listen address (`:8080`) |
| `SEARCHIFY_EMBED_MODEL` | kjarni / ollama / http | Kjarni: `minilm-l6-v2` (default), `mpnet-base-v2`, `distilbert-base`. Ollama/HTTP: required free-form model name. After engine/model change: `searchify embed --force` |

## MCP tools

### `index_paths`

Index or refresh files under one or more paths (must be under `SEARCHIFY_ROOTS`).

```json
{
  "paths": ["docs"],
  "force": false
}
```

Re-indexing does **not** remove deleted files from the index. Use `remove_paths` / REST `POST /v1/remove` for known deletes, or `index_prune` to reconcile orphans vs disk.

### Indexable file types

Passthrough text/code: `.md` `.txt` `.go` `.ts` `.tsx` `.js` `.jsx` `.cs` `.json` `.yaml` `.yml` `.sql` `.sh` `.py` `.rs` plus `.xml` `.toml` `.ini` `.log` `.rst` `.adoc` `.markdown`. `.py` uses AST-aware chunking when `python3` is on `PATH` (else text chunks). `.go` uses in-process `go/parser` analysis (fail-soft to text on parse error). `.ts` / `.tsx` / `.js` / `.jsx` use a Node worker when `node` is on `PATH` (prefers project `typescript`, else heuristic; fail-soft if Node missing). `.cs` uses Roslyn via `dotnet` when available, else an in-process heuristic. Index walks skip dependency and noise directories by name, anywhere in the tree: `node_modules`, `venv`, `.venv`, `site-packages`, `dist-packages`, `__pypackages__`, `__pycache__`, `.tox`, `.mypy_cache`, `.yarn`, `.pnpm-store`, `bower_components`, `jspm_packages`, `vendor`, `bin`, `.git`, and `*.egg-info`. `SEARCHIFY_EXCLUDE_DIRS` adds patterns (comma and/or newline; `#` comments; quote multiline `.env` values): `bin` skips every `bin` directory, `*cache*` globs one segment, and `python*/site-packages` matches a directory suffix (`**` spans segments). `SEARCHIFY_EXCLUDE_FILES` skips base names (`go.sum`, `*.min.js`). Files already indexed under a skipped folder or name stay until `searchify prune`.

Extracted formats: `.pdf` `.docx` `.xlsx` `.csv` `.html`/`.htm`, plus stretch `.pptx` `.odt`/`.ods`/`.odp` `.rtf` `.eml`. Images (`.png` `.jpg` `.jpeg` `.webp` `.tif` `.tiff` `.gif`) index only when `SEARCHIFY_OCR=1`. Other extensions are ignored. `index_status` reports `ocr_enabled` and `index_extensions`.

Indexing caps memory via `SEARCHIFY_MAX_FILE_BYTES` (default 2 MiB), `SEARCHIFY_MAX_EXTRACT_BYTES` (512 KiB), `SEARCHIFY_MAX_CHUNKS_PER_FILE` (64), chunk packing via `SEARCHIFY_CHUNK_BYTES` / `SEARCHIFY_CHUNK_OVERLAP` (Markdown headings + `\f` page breaks as hard boundaries), batched embeds (`SEARCHIFY_EMBED_BATCH`, default 1), default `SEARCHIFY_EMBED_BACKEND=process` (short-lived embed worker), optional `SEARCHIFY_SKIP_EMBED` / `index --skip-embed` / `backend=none` (FTS only), and embedder reload when `backend=onnx` (`SEARCHIFY_EMBED_RELOAD`, default on).

After changing chunk size/overlap (or to rebuild structure-aware splits), re-index with `searchify index --force` (then `searchify embed --force` if vectors were skipped or need refresh).

### `remove_paths`

Remove files or directories from the local index (FTS chunks, vectors, and `files` rows). Paths must stay under `SEARCHIFY_ROOTS` but **need not exist on disk**. A directory path drops that path and all indexed children. REST twin: `POST /v1/remove` with the same `paths` body.

```json
{
  "paths": ["/abs/path/to/deleted.md", "docs/old"]
}
```

### `index_prune`

Reconcile the index with disk: drop rows for files that no longer exist, for indexed paths outside current `SEARCHIFY_ROOTS`, for paths under a skipped directory (`site-packages`, `node_modules`, `SEARCHIFY_EXCLUDE_DIRS`, …), and for files whose name matches `SEARCHIFY_EXCLUDE_FILES`. Optional `paths` limits the scan; `dry_run` reports without deleting. Prefer `dry_run` first if mounts may be flaky.

```json
{
  "paths": [],
  "dry_run": true
}
```

CLI: `searchify prune [--dry-run] [paths...]`

### Auto-index watch

**Off by default.** Set `SEARCHIFY_WATCH_PATHS` (comma-separated, under roots) to enable fsnotify-based indexing while `mcp stdio` or `serve http` runs. `index_status` reports `watch_enabled` / `watch_paths`. See [Indexing lifecycle](#indexing-lifecycle).

Large clones and bulk imports continue automatically, with bounded background work:

- Events are triaged for watch scope, excluded directories/files, supported extensions, and file size before extraction. Writes debounce per path (`SEARCHIFY_WATCH_DEBOUNCE`, default `1s`).
- One worker consumes at most **1,024 pending paths**, deduplicating repeated events. There is no timer or indexing goroutine per file. Indexing and embedding requests on the same service also run one at a time.
- Queue overflow and fsnotify event overflow schedule a coalesced recovery scan instead of silently dropping changes. New or moved-in populated directories are recursively watched and indexed by the worker.
- A git work tree is indexed and recovery-scanned only while its checked-out branch is the remote default branch (`refs/remotes/<remote>/HEAD`, resolved once per process). The remote is the branch upstream, else the sole remote, else `origin`. No remote, or an unreachable remote, leaves that repo ungated. Off the default branch or detached, that repo's events are dropped and a checkout does not recovery-scan other watch roots; switching back rescans that repo only. `searchify index`, `index_paths`, and `POST /v1/index` are not gated.
- Startup performs a recovery scan. Recovery scans reconcile missing indexed files as well as additions/updates. Optional `SEARCHIFY_WATCH_RESCAN` (e.g. `5m`) repeats this periodically; recommended for OneDrive / cloud-synced folders where events can be missing without an overflow notification.
- Directory discovery reads batches of 128 entries and streams file paths rather than retaining the entire tree. An initial counting pass preserves CLI progress totals; totals can change if files arrive during indexing. Diagnostic messages are capped at 20.
- Shutdown cancels queued work and waits for the worker before closing the database; it does not flush a large backlog. The in-memory queue is not durable; the next startup recovery scan discovers unfinished work.

These bounds limit concurrent ingestion, not the memory of a single parser/model or other Searchify processes. Keep the existing extraction/chunk limits; use `SEARCHIFY_SKIP_EMBED=1` or `SEARCHIFY_EMBED_BACKEND=none` for keyword-only indexing on low-memory machines.

### `search_local`

Search the persisted index. Default mode is `hybrid` when vectors exist, otherwise `keyword`.

```json
{
  "query": "how does path allowlisting work",
  "mode": "hybrid",
  "limit": 10,
  "rerank": false,
  "snippet_max": 1200,
  "path_prefixes": ["/abs/path/to/docs/team-a"]
}
```

Modes: `keyword` (FTS5 BM25), `vector` (cosine similarity), `hybrid` (RRF fusion). Set `rerank: true` to reorder hits with the configured backend (`SEARCHIFY_RERANK_BACKEND`: local kjarni cross-encoder, LangSearch, or auto). Default local isolation is `SEARCHIFY_RERANK_LOCAL_BACKEND=process` (short-lived `searchify rerank` worker; use `onnx` for in-process latency). LangSearch key is only required for `langsearch` or `auto` when local cannot run. Optional `snippet_max` overrides `SEARCHIFY_SNIPPET_CHARS` (default 300, hard max 8000).

**Path allow-set (constrained retrieve):** optional `path_prefixes` / `paths` (same on `POST /v1/search`). Ranking runs **inside** the allow-set before top-`limit` / RRF (no post-filter starvation). Match if the hit path equals or is under any prefix **or** is listed in `paths` (OR; path-segment prefixes). Omit both fields for unscoped search. If either field is present and the allow-set is empty → `results: []` (does not broaden). Paths must stay under `SEARCHIFY_ROOTS` (invalid → error / HTTP 400). Searchify does not implement identity or ACL policy — the caller supplies the allow-set.

**Per-leg scores:** each hit keeps `score` (primary ranking: BM25, cosine, RRF, or rerank). Additive optional fields: `keyword_score` (FTS5 `bm25()`, commonly ≤ 0; more negative ≈ better), `vector_score` (cosine, typically in \([-1,1]\); higher ≈ better), `keyword_rank` / `vector_rank` (1-based within that leg’s candidate list). `mode=keyword` / `vector` only populate their leg; `hybrid` sets a leg only if the chunk appeared on it (missing → omitted, not `0`). Searchify does not apply refuse thresholds — Groundline’s evidence gate consumes these.

**Query semantics:** on the keyword leg, a closed ASCII `"..."` is one FTS5 phrase (adjacent `unicode61` tokens in one chunk). Other text splits on Unicode whitespace; surrounding `"`, `'`, and backticks are trimmed. Units join with `term_op`: `and` (default) or `or`. `AND`, `OR`, `NOT`, and `NEAR` in the query text are literal tokens, not operators. The vector leg embeds the raw query and ignores a valid `term_op`. Prefer **`mode: "hybrid"`** when `index_status` reports `vector_ready: true`; use **`keyword`** while vectors are incomplete. For alternate names that need not co-occur, set `term_op` to `or` or run separate keyword searches. `search_file` quoted phrases stay a one-line substring scan, not this FTS contract.

Call `index_status` to check readiness: `vector_ready` is true when `vector_chunk_count == chunk_count` and chunks exist. Backfill missing vectors with `searchify embed` (or `embed --force` / re-index after a model change).

PDF / PPTX / ODP hits (form-feed page or slide breaks at extract time) include `page` (1-based) and title like `doc.pdf:p.3` or `deck.pptx:p.2`. Python code hits may include `symbol` / `symbol_kind` and title `mod.py:Class.method` when analyzed. Other files keep `line` / `name.md:42`. Re-index after upgrading so `chunk_pages` / symbol tables populate.

Responses include `duration_ms` (wall clock). `search_local` also returns a `timing` breakdown (`keyword_ms` / `vector_ms` / `rrf_ms` / `rerank_ms`) for the legs that ran.

### `lookup_symbol`

Look up indexed code definitions (Python / Go / TypeScript·JS / C#; requires re-index — Python needs `python3`, TS/JS needs `node`; C# prefers `dotnet` but works with the heuristic without it).

```json
{
  "query": "Greeter",
  "kind": "class",
  "limit": 20
}
```

Optional `path_prefix`. Matches `name` / `qual_name` exactly or as prefix.

### `find_references`

Best-effort references (`import` / `call` / `name`) for a symbol.

```json
{
  "symbol": "hello",
  "limit": 20
}
```

### Upgrading from phase 2

Schema v2 adds vector storage. Existing keyword indexes keep working. Run `index_paths` with `"force": true` (or `searchify index --force`) once to embed all chunks. Schema v4 adds code symbol tables — re-index code trees after upgrading (MCP **0.9.3**+ for C# analyzer). Local/offline rerank is MCP **0.9.4**+. From MCP **0.10.0**, a closed `"..."` in `search_file` is one contiguous substring of a single line. Older servers stripped those quotes and matched each word on its own. No re-index. From MCP **0.11.0**, a closed `"..."` on `search_local` / `POST /v1/search` is an FTS5 phrase of adjacent tokens in one chunk. Older servers stripped the quotes and required every word somewhere in the chunk. Unquoted queries with `term_op` omitted stay AND. No re-index. `search_file` line phrases stay the MCP 0.10.0 behavior.

### `search_web`

Internet search via LangSearch. Requires `LANGSEARCH_API_KEY`. Results are cached in-memory for ~15 minutes.

```json
{
  "query": "Go MCP Streamable HTTP transport",
  "limit": 5,
  "freshness": "oneMonth",
  "summary": true
}
```

`freshness`: `oneDay` | `oneWeek` | `oneMonth` | `oneYear` | `noLimit` (default). `summary` defaults to `true` for LLM-friendly snippets.

### `search_file`

Search within one file under allowed roots. This reads the file (or extractor text for HTML, PDF, and Office). It does not query the index. Paths may be absolute (must stay under a root) or relative: Searchify resolves them against `SEARCHIFY_PATH_BASE` (if set) then each root — no process CWD. Relative paths must exist and be unique; ambiguous matches return an error.

A closed double-quoted `"..."` span is one contiguous substring of a single line. Unquoted whitespace-separated tokens are independent substrings: any token can hit, and a line that contains every token ranks higher. `case_sensitive: false` (the default) folds with `strings.ToLower`; `true` matches the line as written. Single quotes and backticks are not phrase marks. There is no escape syntax: the next `"` closes the phrase. FTS phrases are the `search_local` / `POST /v1/search` contract (MCP **0.11.0**). `search_file` itself is unchanged.

```json
{
  "path": "internal/config/config.go",
  "query": "AllowedPath",
  "limit": 10
}
```

Set `SEARCHIFY_PATH_BASE` to your project root in MCP env when using repo-relative paths (Cursor often passes those).

### `index_status`

Returns configured roots, index directory, vector readiness, `embed_device` (`cpu` or `gpu`), and `langsearch_configured`.

### `list_indexed_files`

Returns paths currently stored in the local index. Optional `prefix` limits to that path and its indexed descendants.

```json
{
  "prefix": ""
}
```

### `folder_tree`

On-disk nested directory tree under `SEARCHIFY_ROOTS` (not index inventory). Directories only by default; set `include_files` for regular files. Respects the same walk excludes as indexing (`node_modules`, `SEARCHIFY_EXCLUDE_*`). Optional `path` scopes the start; omit to list all roots. `depth` defaults to 3; `0` means unlimited up to a hard ceiling. Responses include `truncated` when node/depth caps apply.

```json
{
  "path": "",
  "depth": 3,
  "include_files": false
}
```

### `index_stats`

Aggregate inventory: `file_count`, `folder_count` (unique parent dirs of indexed files), `vector_chunk_count`, `total_bytes`, `last_index_change` (when index content last changed). Does not track no-op scans.

## Project layout

```
cmd/searchify/          CLI entrypoint
internal/config/        Environment and path allowlist
internal/mcp/           MCP server and tool handlers
internal/file/          Single-file line scan
internal/search/        Shared types
internal/local/         Local index (phase 2+)
internal/web/           LangSearch client (phase 4+)
internal/rank/          RRF + pluggable rerank (local kjarni / LangSearch)
```

## Contributing

Track features in [`docs/feature-backlog.md`](docs/feature-backlog.md). Handoffs live in `docs/handoffs/current.md`. GitHub issue lifecycle: [docs/github-workflow.md](docs/github-workflow.md).

```bash
# Create epic/feature/task issues from open backlog rows
./scripts/create-feature-issues.sh --dry-run
./scripts/create-feature-issues.sh --only <feature-id>

# Resolve parent + ordered tasks
./scripts/load-feature-issue.sh <feature-id>

./scripts/github-issue-status.sh in-progress <task#>
./scripts/record-feature-complete.sh <feature-id> --issue <n> --note "PR #…"
```

Cursor shortcuts: `/spec-only`, `/implement-handoff`, `/spec-and-implement`, `/lean-implement` (see `.cursor/skills/spec-and-implement/SKILL.md`).

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE).
