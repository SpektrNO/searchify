# Launch playbook

Operational checklist for increasing Searchify discovery on GitHub and developer channels. Pair with the [blog outline](./blog-outline-hybrid-local-search.md).

## Preconditions

- [ ] Repo is **public** (`SpektrNO/searchify`)
- [ ] `gh` authenticated as Spektr (`gh auth login -h github.com`)
- [ ] [README](../README.md) converts: pitch, proof assets, quickstart above the fold
- [ ] Apache-2.0 [LICENSE](../LICENSE) present
- [x] GitHub description, homepage, and topics set (applied 2026-11-28; see commands below if you need to re-run)
- [ ] Social preview uploaded: **Settings → General → Social preview** → `docs/assets/social-preview.png` (1280×640)
- [ ] Tagged release `v0.9.0` (or next) with user-facing notes — **after** landing-page changes are committed and pushed to `main`

### GitHub metadata (copy-paste)

```bash
gh repo edit SpektrNO/searchify \
  --description "Local-first hybrid search MCP server (SQLite FTS5 + vectors) for Cursor and agents" \
  --homepage "https://github.com/SpektrNO/searchify#readme" \
  --add-topic mcp --add-topic golang --add-topic sqlite --add-topic fts5 \
  --add-topic vector-search --add-topic hybrid-search --add-topic local-first \
  --add-topic cursor --add-topic rag --add-topic code-search
```

### Create release (after landing-page commit is on `main`)

Notes body: [`docs/release-notes-v0.9.0.md`](./release-notes-v0.9.0.md)

```bash
git pull origin main
gh release create v0.9.0 --title "v0.9.0" --notes-file docs/release-notes-v0.9.0.md -R SpektrNO/searchify
```

---

## Problem-first angles (not “Announcing v1”)

Use these titles / hooks when writing or pitching:

1. **How we built hybrid local search for MCP agents without a hosted vector DB**
2. **Why incomplete embeddings break hybrid search — and how `vector_ready` gates it**
3. **Keeping ONNX RSS out of the indexer: process-isolated embed workers**
4. **Constrained retrieve with path allow-sets before RRF (no post-filter starvation)**

Always answer the engineering question first; link the repo at the end as the working implementation.

---

## High-intent channels

Skip broad `r/programming`-style announcement dumps.

| Channel | Fit | Notes |
|---------|-----|--------|
| r/golang | Strong | Show / Ask with concrete stack (SQLite FTS5, Go MCP SDK) |
| r/LocalLLaMA | Strong | Local embeds / Ollama path; privacy vs SaaS RAG |
| r/MCP or MCP Discord | Strong if active | Agent tooling, stdio vs HTTP |
| Cursor Discord (showcase) | Strong | Stdio MCP quickstart |
| Golang Weekly / Console / Pointer | Launch week | 2-sentence pitch + repo URL |
| LinkedIn / X / Bluesky | Same morning as HN | Link technical write-up, not “we launched” |

### Show HN

**Title (factual):** `Show HN: Searchify – local hybrid FTS+vector search as an MCP server`

**First comment (draft):**

- What it is: local MCP/REST search over your trees (SQLite FTS5 + vectors, RRF).
- Who it is for: Cursor/agent workflows that need better than `rg` without shipping docs to a hosted vector DB.
- How to try: README quickstart (`index --skip-embed` then `mcp stdio`).
- Honest limits: keyword is AND-in-chunk; hybrid needs `vector_ready`; PDFs want Poppler.

Stay in the thread all day. Reply to technical critiques candidly. **Do not** ask friends for upvotes.

### Subreddit / Discord openers

Keep the first paragraph answer-shaped: the limitation you solve, then one sentence that you built Searchify, then the link.

---

## Answer-first discovery

Set alerts (e.g. F5Bot) or periodically search Reddit, Stack Overflow, and GitHub Issues for:

- `MCP search` / `MCP RAG` / `MCP local files`
- `cursor codebase search` / `cursor local RAG`
- `sqlite vector` / `FTS5 hybrid` / `local vector search without pinecone`
- `ollama embeddings search codebase`

Pattern: answer their question with a concrete approach first → disclose authorship → offer Searchify as an option.

---

## Launch window (star velocity)

1. Pick **one** Tue–Thu morning (early US East Coast).
2. Same morning stack: publish blog → Show HN → LinkedIn/X/Bluesky → 1–2 niche subreddits / Discord.
3. Stay responsive on HN/Reddit for the full day.
4. During launch week: newsletter pitches + awesome-list PRs.

Dripping links over weeks rarely triggers Trending; a coordinated 24h push does.

---

## Long-tail

### awesome-* PRs

- [ ] awesome-mcp / MCP server lists — match their formatting exactly
- [ ] awesome-go — under “Software Packages” / search / MCP-adjacent section if present
- [ ] Local-first / RAG awesome lists if they accept MCP tools

### Registries

- [ ] MCP server registry entries with keywords: `search`, `fts`, `vector`, `local`, `cursor`, `sqlite`
- [ ] Attach release binaries later if demand warrants (`go install` path is enough for v0.9)

### Newsletters (2-sentence template)

> Searchify is a Go MCP server for local hybrid search (SQLite FTS5 + vectors) aimed at Cursor/agent workflows that need better than ripgrep without a hosted vector DB. Repo: https://github.com/SpektrNO/searchify

Send during launch week to Golang Weekly, Console, Pointer, TLDR (pick niches that fit).

### Traffic

GitHub **Insights → Traffic** is a rolling ~14-day window. Check after each push to see which referrers are real users vs scrapers.

---

## Day-of checklist

- [ ] Blog live with canonical URL
- [ ] Show HN submitted
- [ ] 1–2 niche community posts
- [ ] Social posts linking the write-up
- [ ] Author online for replies
- [ ] Newsletter emails queued
- [ ] awesome-* PRs opened
- [ ] Traffic insights bookmarked for T+1 / T+7
