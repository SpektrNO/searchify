## Searchify v0.9.0

Local-first hybrid search MCP server for Cursor and agents.

### Highlights
- Hybrid local search: SQLite FTS5 (BM25) + chunk vectors with RRF fusion
- MCP stdio (recommended) and Streamable HTTP MCP with Bearer auth
- REST API: `POST /v1/search`, `POST /v1/index`, `GET /v1/files`, `GET /v1/stats`
- Code symbols: `lookup_symbol` / `find_references` (Python, Go, TypeScript/JS, C#)
- Pluggable embeddings: kjarni, Ollama, or HTTP; process-isolated embed workers
- Path allowlists, index prune, optional fsnotify watch

### License
Apache-2.0

### Get started
See the [README Quickstart](https://github.com/SpektrNO/searchify#quickstart).
