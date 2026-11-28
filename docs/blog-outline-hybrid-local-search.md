# Blog outline: hybrid local search without a hosted vector DB

**Working title:** How we built hybrid local search for MCP agents without a hosted vector DB

**Audience:** Go / MCP / local-LLM developers hitting the gap between `rg` and SaaS RAG.

**Canonical URL:** publish on your site/Substack first; cross-post to Dev.to / Hashnode with `rel=canonical`.

**Repo CTA (end of post):** https://github.com/SpektrNO/searchify

---

## 1. Hook — the agent search gap

- Agents over a large local tree: `rg` finds exact tokens, misses paraphrases and “where is this concept?”
- Hosted vector DBs / RAG SaaS: latency, cost, data residency, and awkward MCP wiring for private monorepos
- Desired shape: **one local process** agents already speak (MCP), keyword + semantic, path-scoped

## 2. Problem statement

- Exact match ≠ retrieval quality for LLM tools
- Pure vector search loses rare identifiers (`SEARCHIFY_HTTP_TOKEN`, symbol names)
- Hybrid ranking needs both legs — and fails loudly when embeddings are half-done

## 3. Architecture (keep short; link diagram)

Embed or link: `docs/assets/architecture.svg`

```text
Cursor / agents / backends
        ↓  MCP stdio | Streamable HTTP | REST /v1/*
   searchify process
        ↓
   SQLite: FTS5 chunks + chunk_vectors (+ symbols)
```

- Index CLI writes; serve path reads (optional watch)
- Embed backends: kjarni (default), Ollama, HTTP — same `Embedder` interface

Deep dive pointer: [architecture.md](./architecture.md)

## 4. Keyword leg — SQLite FTS5

- Chunked documents, BM25 via FTS5
- Query semantics: whitespace tokens are **AND in the same chunk** (call out as a deliberate trade-off)
- Why FTS5: zero ops, portable single-file index, good enough for identifier-heavy code/docs

## 5. Vector leg — chunk embeddings

- Embed at index time; store in SQLite alongside FTS
- Model/engine switch clears vectors; force re-embed
- Process-isolated workers (`SEARCHIFY_EMBED_BACKEND=process`) to keep ONNX RSS out of the long-lived indexer

## 6. Fusion — RRF (and when not to)

- Reciprocal Rank Fusion over keyword + vector candidate lists
- Prefer `mode=hybrid` only when `index_status.vector_ready` (vector_chunk_count == chunk_count)
- Incomplete vectors → hybrid injects sparse semantic hits → **wrong-project noise**; keyword-first until ready

## 7. Agent-facing constraints

- `SEARCHIFY_ROOTS` allowlist
- Path allow-set (`path_prefixes` / `paths`) ranks **inside** the set before top-k / RRF (no post-filter starvation)
- Symbols: `lookup_symbol` / `find_references` for definition/ref questions `rg` mishandles

## 8. Failure modes worth teaching

| Failure | Symptom | Mitigation |
|---------|---------|------------|
| Incomplete embeds | Hybrid noise | Wait for `vector_ready`; or `mode=keyword` |
| PDF hangs / OOM | Index stalls | Poppler `pdftotext`; extract worker + timeout |
| Embed RSS blowups | Host swap | `--skip-embed` then `embed`; process backend |
| Relative paths in MCP | File not found | `SEARCHIFY_PATH_BASE` |

## 9. Benchmarks hook

- Point to `make bench` / `go test -bench=BenchmarkSearch ./internal/local/`
- Frame as **report-only latency** on a known stub corpus — invite readers to reproduce, not hype a single “80%” claim unless you publish measured numbers in the final article

## 10. Close + CTA

- Recap: hybrid local MCP search without shipping the corpus to a vector SaaS
- Link repo + Quickstart
- Optional: “what’s next” (phrase/OR ops, registry packaging) without diluting the thesis

---

## Cross-post checklist

- [ ] Publish on canonical blog / Substack
- [ ] Dev.to — set canonical URL to original
- [ ] Hashnode — same canonical
- [ ] daily.dev squad (MCP / Golang / local LLM) if relevant
- [ ] Link from README docs index and launch-day social posts

## Suggested meta

- **SEO phrases:** local MCP search, SQLite FTS5 hybrid, Cursor RAG without Pinecone, Ollama embeddings codebase
- **OG image:** `docs/assets/social-preview.png`
