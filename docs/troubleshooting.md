# Troubleshooting

## Local vs LangSearch rerank

`rerank: true` (MCP `search_local` / REST `POST /v1/search`) uses `SEARCHIFY_RERANK_BACKEND`:

| Value | Behavior |
|-------|----------|
| `local` | kjarni cross-encoder only (`SEARCHIFY_RERANK_LOCAL_BACKEND=process`\|`onnx`). No LangSearch key required. |
| `langsearch` | Cloud `POST /v1/rerank` only — requires `LANGSEARCH_API_KEY`. |
| `auto` (default) | Prefer local when available; fall back to LangSearch if local fails and the key is set. |

Default `process` spawns `searchify rerank` per request (cold-start model load → multi-second `rerank_ms` possible). Use `SEARCHIFY_RERANK_LOCAL_BACKEND=onnx` on long-lived `serve http` if you need lower latency and accept RSS growth. Check `index_status` fields `rerank_backend`, `rerank_local_backend`, `local_rerank_available`.

## Kjarni GPU unavailable (`SEARCHIFY_EMBED_DEVICE=gpu`)

`SEARCHIFY_EMBED_DEVICE` defaults to `cpu`. `gpu` applies to kjarni embed (process worker, `searchify embed`, query embed) and local rerank (process child and `onnx`). Process workers inherit the env.

kjarni-go v0.8.2 documents `WithDevice("gpu")` on Linux amd64 and Windows amd64. Searchify does not list CUDA/driver versions the Go binding does not document. If the engine cannot use GPU, the load fails with a message that includes `SEARCHIFY_EMBED_DEVICE=gpu` and tells you to set `cpu` or fix GPU prerequisites. Searchify does not retry on CPU.

On WSL2 a Windows GPU is often invisible inside Linux; `gpu` there should fail clearly rather than appear to work on CPU.

Recovery: `SEARCHIFY_EMBED_DEVICE=cpu` or unset the variable. Keyword search does not load kjarni. Ollama/HTTP embed ignore the device; local rerank still honors it. Switching cpu↔gpu does not require `embed --force`.

`SEARCHIFY_RERANK_BACKEND=local` surfaces the GPU error. `auto` may still fall back to LangSearch when `LANGSEARCH_API_KEY` is set; that is cloud fallback, not a CPU retry.

## LangSearch rerank returns 500 / `rerank failed`

When the provider is `langsearch` (or `auto` after local failed), Searchify calls LangSearch `POST /v1/rerank`. If that upstream call fails, Searchify surfaces `rerank failed: …` and the whole search errors (hybrid without rerank still works). For offline-only setups set `SEARCHIFY_RERANK_BACKEND=local` instead of debugging cloud 500s.

**Isolate the API first** (same key Searchify uses; do not paste the key into tickets):

```bash
# Load key from env or: set -a && source .env && set +a
curl -sS https://api.langsearch.com/v1/rerank \
  -H "Authorization: Bearer ${LANGSEARCH_API_KEY}" \
  -H "Content-Type: application/json" \
  -d '{
    "model": "langsearch-reranker-v1",
    "query": "Tell me the key points of Alibaba 2024 ESG report",
    "top_n": 2,
    "return_documents": true,
    "documents": [
      "Alibaba Group released the 2024 ESG report with carbon reduction progress.",
      "Chocolate cake recipe with frosting and sprinkles."
    ]
  }'
```

| Response | Meaning |
|----------|---------|
| `code` 200 + `results` | Key and rerank engine OK — debug Searchify env / process next |
| `401` / `Invalid API KEY` | Key missing, wrong, or not exported in this shell |
| `404` / `Invalid rerank model` | Typo in `model` (expect `langsearch-reranker-v1`) |
| `429` | Rate limit (free tier ~1 QPS / 60/min / 1000/day) — wait and retry |
| `500` / `rerank engine error` | LangSearch-side failure; note `log_id` and check [dashboard](https://langsearch.com/dashboard) / support. Confirm web search still works with the same key via `POST /v1/web-search`. |

Docs: [Semantic Rerank API](https://docs.langsearch.com/api/semantic-rerank-api), [API limits](https://docs.langsearch.com/limits/api-limits).

## Vector search: embed_model mismatch

Error like `index embed_engine="kjarni" embed_model="minilm-l6-v2" but config engine="ollama" model="nomic-embed-text"` (or a model-only mismatch) means the SQLite index was built with a different embedding stack than the running process. Dimensions / geometry must not be mixed.

```bash
# Match the engine+model you want going forward, then rebuild vectors:
export SEARCHIFY_EMBED_ENGINE=ollama
export SEARCHIFY_EMBED_MODEL=nomic-embed-text
./bin/searchify embed --force
```

Keyword `mode=keyword` still works without re-embed. After a successful force embed, `index_status.embed_engine` / `embed_model` should match the env.

Ollama must be running for both `embed` and vector/hybrid search (`curl -sS http://127.0.0.1:11434/api/tags`). Use an **embedding** model, not a chat-only tag.

## Chunk settings changed / odd retrieval boundaries

Chunk packing uses `SEARCHIFY_CHUNK_BYTES` / `SEARCHIFY_CHUNK_OVERLAP` plus structure splits (Markdown headings, `\f` page breaks). PDF search hits get optional `page` from those form-feeds (stored in `chunk_pages` after index). The index does **not** auto-detect stale chunking — after changing those env vars (or upgrading chunk/page logic), rebuild:

```bash
./bin/searchify index --force <paths…>
# if vectors needed:
./bin/searchify embed --force
```
