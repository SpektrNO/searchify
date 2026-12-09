# Handoff: Keyword phrase and term_op for search_local

**Status:** done  
**Created:** 2026-12-09  
**Specifier:** spec complete  
**Developer:** implementer

## GitHub tracking

| Field | Value |
|-------|-------|
| Feature id | `opt-term-op` |
| Parent issue | #137 — https://github.com/SpektrNO/searchify/issues/137 |
| Open tasks | _(none)_ |
| Closed | `spec` (#138), `engine` (#139), `verify` (#140), `docs` (#141) |

Task order: `spec` → `engine` → `verify` → `docs` (no `audit` issue).

Parent #137 stays open until the feature PR merges with `Closes #137`.

## Intent

Give `search_local` and `POST /v1/search` keyword control that FTS5 can execute: a closed `"..."` is one phrase of adjacent tokens in a single chunk, and `term_op` (`and` or `or`, default `and`) joins those phrase units with unquoted tokens. Callers survey alternate names with `or` or with separate keyword calls. Routine multi-word questions stay on hybrid when `vector_ready` is true.

## Technical contract

| Area | Requirement |
|------|-------------|
| MCP tools | `search_local` gains optional `term_op`. `query` recognizes closed ASCII `"..."` as one phrase unit. `search_file` arguments, descriptions, and match rules stay as shipped in MCP 0.10.0. |
| REST | `POST /v1/search` JSON gains optional `term_op`. Same parser and joiner as MCP, via `executeSearchLocal`. |
| CLI | No search subcommand and no new flag. |
| Search mode | `term_op` and phrases apply to the keyword leg (`mode=keyword`, and the keyword leg of `hybrid`). The vector leg embeds the raw `query` and ignores a valid `term_op`. |
| Storage | No schema change, no tokenizer change, no re-index. `chunks_fts` stays `tokenize='unicode61'`. |
| Env | No new `SEARCHIFY_*` variable. Chunk size and overlap stay `SEARCHIFY_CHUNK_BYTES` (default 3072) and `SEARCHIFY_CHUNK_OVERLAP` (default 256). |
| Performance | One FTS `MATCH` per keyword leg, same as today. Limits stay default 10, max 50. Hybrid keyword candidates stay capped at the existing pool of 50. |
| Acceptance | Criteria 1–16 below. `go test ./...` passes. |

### Query units

Replace the whitespace split in `buildFTSQuery`. Recognize units before any join. Copy the quote scan into `internal/local`. Leave `internal/file.parseUnits` unexported and unmodified; `search_file` tests stay the lock for that scanner.

Scan the query from left to right:

1. Skip Unicode whitespace.
2. A `"` that has a later `"` starts a phrase. The interior is the bytes between the quotes, unchanged (no trim, no unescape). The next `"` closes the phrase. If `strings.TrimSpace(interior)` is empty, drop the unit. Otherwise the interior is one phrase unit.
3. A `"` with no later `"` does not start a phrase. Read an unquoted token starting at that quote.
4. An unquoted token runs to the next Unicode whitespace. Trim only the leading and trailing characters in the cutset `"'\``. Drop the token if it is empty.
5. `'` , `` ` ``, and curly quotes never start a phrase.
6. There is no escape. The backslash in `"foo\"bar"` is a character inside the interior `foo\`; the quote after it closes the phrase, and `bar` is the next token when a closing quote remains after that.

A phrase unit may contain spaces. An unquoted token never does.

### Compile

`buildFTSQuery(raw, termOp string) (string, error)`:

- Normalize `termOp` with trim and lower case. `""` and whitespace mean `and`. `and` and `or` are the only values. Anything else returns `unknown term_op ` plus `strconv.Quote(rawTermOp)` using the original argument, including its surrounding space when the caller passed space. Example: `unknown term_op "not"`.
- When the scan yields no units, return `"", nil`. Callers map that to `query has no searchable terms`. Do this after `term_op` validation, so a bad `term_op` on an empty phrase is still `unknown term_op`.
- Quote every unit as an FTS5 string: wrap in `"`, and double any `"` inside the unit (`"` → `""`).
- Join units with ` AND ` or ` OR ` (spaces on both sides, uppercase operator). One unit has no joiner.
- Pass the finished string as the bound `MATCH` parameter. Do not concatenate it into the SQL text.

`AND`, `OR`, `NOT`, and `NEAR` inside the query are units that get quoted, so SQLite sees them as tokens. The only boolean operator in the `MATCH` string is the joiner chosen by `term_op`.

| `raw` | `term_op` | FTS `MATCH` string |
|-------|-----------|--------------------|
| `shard "realm"` | `and` or empty | `"shard" AND "realm"` |
| `"beta alpha"` | `and` or `or` | `"beta alpha"` |
| `beta alpha` | `and` or empty | `"beta" AND "alpha"` |
| `beta alpha` | `or` | `"beta" OR "alpha"` |
| `"beta alpha" gamma` | `and` | `"beta alpha" AND "gamma"` |
| `"beta alpha" gamma` | `or` | `"beta alpha" OR "gamma"` |
| `"beta alpha" "gamma delta"` | `and` | `"beta alpha" AND "gamma delta"` |
| `beta OR alpha` | `and` | `"beta" AND "OR" AND "alpha"` |
| `beta OR alpha` | `or` | `"beta" OR "OR" OR "alpha"` |
| `"beta  alpha"` (two spaces) | `and` | `"beta  alpha"` |
| `"beta alpha` (unclosed) | `and` | `"beta" AND "alpha"` |
| `'beta alpha'` | `and` | `"beta" AND "alpha"` |
| `"foo"bar` | `and` | `"foo" AND "bar"` |
| `foo"bar baz"` | `and` | `"foo""bar" AND "baz"` |
| `text:beta` | `and` | `"text:beta"` |
| `beta*` | `and` | `"beta*"` |
| `beta-alpha` | `and` | `"beta-alpha"` |
| `""`, `"   "`, `"` | `and` | empty string, nil error |
| `beta alpha` | `not` | error `unknown term_op "not"` |

`TestBuildFTSQuery` today expects `buildFTSQuery("\"beta alpha\"") == "\"beta\" AND \"alpha\""`. That expectation changes to `"beta alpha"`. The `shard "realm"` row stays `"shard" AND "realm"`. Update the helper signature at both call sites: `searchKeyword` and `searchKeywordCandidates`.

### Match semantics

`chunks_fts` uses `unicode61`. A phrase is adjacent tokens in one chunk after that tokenizer runs on the indexed chunk and on the phrase interior:

- Case folds to lower case. `"beta alpha"` matches `BETA ALPHA`.
- Diacritics are stripped. `"cafe"` matches `café`.
- Characters that are not letters or numbers are separators, not tokens. `"beta alpha"` matches `beta alpha`, `beta  alpha`, `beta-alpha`, `beta, alpha`, and `beta\nalpha` when those tokens sit next to each other in the same chunk.
- Order is fixed. `alpha beta` does not match the phrase `"beta alpha"`.
- A token between the words breaks the phrase. `beta xxx alpha` does not match `"beta alpha"`.
- The same gap still matches unquoted `beta alpha` with `term_op=and`, because that compiles to `"beta" AND "alpha"` (both tokens anywhere in the chunk).
- Newlines inside a chunk are separators. An FTS phrase may cross lines inside one chunk. `search_file` phrases stay on one line; this feature does not call that scanner.
- A phrase has to occur inside one `chunks_fts` row. Default overlap is 256 bytes, so a phrase that sits on a soft chunk boundary still matches when one chunk contains the whole token sequence. A phrase split by a hard boundary (heading, form-feed, or a cut longer than the overlap) can miss. Do not change the chunker and do not require a re-index.
- An unquoted hyphenated field stays one unit. `beta-alpha` compiles to `"beta-alpha"`, which is adjacent tokens `beta` then `alpha`, and does not match `beta xxx alpha`. That is the current `buildFTSQuery` behavior.
- A quoted unit that tokenizes to nothing (`"---"`) is still sent. FTS returns no rows for it. The HTTP/MCP result is a successful empty keyword hit list, not `query has no searchable terms`.
- `*` inside a quoted unit is a separator, not a prefix operator. No wildcard syntax is added.

`term_op=or` is the same `MATCH`, with `OR` between units. Ranking stays `ORDER BY bm25(chunks_fts)`. Do not re-rank OR hits in Go. A chunk that contains more of the units tends to rank higher because BM25 does; `keyword_score` remains that raw BM25 value (commonly ≤ 0; more negative ≈ better).

### term_op

| Input | Effect |
|-------|--------|
| Omitted, `""`, or whitespace | `and` |
| `and`, `AND`, `And` | `and` |
| `or`, `OR`, `Or` | `or` |
| Anything else (`not`, `near`, `and/or`, `&&`) | `unknown term_op` quoting the raw value |

Validate in `executeSearchLocal` next to `parseSearchMode`, and again at the start of `local.Search` for direct callers. Order in `executeSearchLocal`: mode, then `term_op`, then rerank preflight, then path allow-set, then `Search`. An invalid mode is reported before an invalid `term_op`.

In `local.Search`, validate `term_op` after mode resolution and before the empty allow-set short-circuit. An invalid `term_op` is an error even when the allow-set is empty. A valid request with a present-empty allow-set still returns no hits and does not run FTS.

A valid `term_op` on `mode=vector` is accepted and ignored. An invalid `term_op` is still an error on vector and hybrid.

### Modes

- **keyword** — the compiled `MATCH` string, BM25, path clause unchanged.
- **vector** — `Encode` the raw `query`, quotes included. `term_op` does not rewrite the embedded text.
- **hybrid** — keyword leg uses the compiled `MATCH` string; vector leg embeds the raw `query`; RRF is unchanged. Prefer hybrid when `index_status.vector_ready` is true. Use `term_op=or`, or several keyword calls, when the names need not co-occur.
- **rerank** — still reranks snippets with the raw `query`. `term_op` does not change the rerank text.
- Default mode selection is unchanged: hybrid when any vectors exist, otherwise keyword.

`SearchParams` gains `TermOp string`. Thread it through `searchKeyword`, `searchHybridTimed`, and `searchKeywordCandidates`. `searchVector` and `searchVectorCandidates` keep the raw query only.

### API

MCP `search_local` and REST `POST /v1/search` both set `searchLocalInput.TermOp` from JSON `term_op`.

```json
{
  "query": "\"beta alpha\" gamma",
  "term_op": "or",
  "mode": "keyword",
  "limit": 10
}
```

Omitted `term_op` is `and`. Existing fields stay: `query`, `limit`, `mode`, `rerank`, `snippet_max`, `path_prefixes`, `paths`.

Response fields stay: `count`, `results`, `duration_ms`, `timing`, and on each hit `score`, `keyword_score`, `vector_score`, `keyword_rank`, `vector_rank`, plus path, snippet, line, page, symbol. No echo of `term_op`. No new hit field.

REST table in the README gains optional `term_op` on `POST /v1/search` (docs task).

### Errors

| Case | MCP tool text (`IsError`) | REST |
|------|---------------------------|------|
| JSON body that is not an object, or a `term_op` type other than string | SDK / decode error | 400 `invalid JSON body` |
| `query` empty or whitespace | `search failed: query has no searchable terms` | 400 `query is required` (existing check, before search) |
| No units (`""`, `"   "`, `"`) | `search failed: query has no searchable terms` | 400 `search failed: query has no searchable terms` |
| Bad `term_op` | `unknown term_op "not"` (no `search failed:` prefix) | 400 `unknown term_op "not"` |
| Bad `mode` | `unknown mode "..."` (unchanged) | 400 (unchanged) |
| Keyword phrase or OR/AND matches nothing | success, `count: 0`, `results: []` | 200, same body |
| Unscoped hybrid, both legs empty | existing `no results` path | unchanged status |

`query has no searchable terms` is already wrapped by `executeSearchLocal` as `search failed: ...`. Keep that wrap. Add it to `isClientSearchError` so REST returns 400. Today that string falls through to 500. The 400 is the contract for this error, including queries that already produced it before phrases existed.

`unknown term_op` must be returned from `executeSearchLocal` before `Search`, so it is not wrapped. `isClientSearchError` matches prefix `unknown term_op`. `local.Search` returns the same sentence for direct callers.

Keyword zero rows already come from `scanSearchResults`, which allocates with `make`, so `results` encodes as `[]`. Keep that. Do not change the hybrid unscoped empty outcome (`no results` when both legs are empty and there is no allow-set).

### Path allow-set and leg scores

Path rules are unchanged. Phrase and `term_op` exist only inside the `MATCH` string. The allow-set SQL still runs in the keyword, vector, and hybrid legs before top-`limit` / RRF. Omitted filters stay unscoped. A present-empty union stays `results: []` and does not broaden. Out-of-root paths stay 400.

Leg-score rules are unchanged. `keyword_score` / `keyword_rank` are set when that chunk was on the keyword leg for this `MATCH` (the phrase or the `term_op` join), and omitted when it was not. A hybrid hit that appears only on the vector leg omits keyword fields. Missing legs stay omitted, not `0`. `score` stays BM25, cosine, RRF, or the reranker score, as today.

### Version and storage

Bump `serverVersion` from `0.10.0` to **`0.11.0`**. Closed quotes on this path change which chunks match. Unquoted queries with `term_op` omitted stay AND. `internal/mcp/search_file_contract_test.go` asserts `0.10.0`; update that assertion to `0.11.0` and leave the `search_file` description and jsonschema strings as they are.

No migration. Existing unicode61 rows answer phrase queries.

### MCP wording

Package-level description const registered for `search_local`. The contract test compares this exact string:

```text
Hybrid local search (keyword, vector, hybrid) over the persisted index. On the keyword leg, a closed "..." is one FTS5 phrase (adjacent tokens in one chunk). Optional term_op joins unquoted tokens and phrase units with and (default) or with or. The query string is not a boolean language.
```

`query` jsonschema, replacing `search query`. Exact tag:

```text
search query. A closed "..." is one FTS5 phrase (unicode61 tokens in order, nothing between them, in one chunk). Unquoted whitespace-separated tokens are separate terms joined by term_op (default and). AND, OR, NOT, and NEAR in the text are literal tokens. Single quotes and backticks are not phrase marks.
```

`term_op` jsonschema. Exact tag:

```text
keyword-leg joiner for unquoted tokens and phrase units. Values: and (default), or. Omitted or blank means and. Case-insensitive. The vector leg ignores it.
```

Other `search_local` jsonschema strings stay as they are today. A contract test in package `mcp` compares the description const, the `term_op` / `query` tags, and `serverVersion == "0.11.0"`, in the same style as `TestSearchFileMCPContract`.

### Acceptance

1. `buildFTSQuery` matches the compile table, including `"beta alpha"` → `"beta alpha"` and `shard "realm"` → `"shard" AND "realm"`.
2. Keyword search over one short indexed file: `"beta alpha"` hits `beta alpha`, `beta-alpha`, `beta, alpha`, `BETA ALPHA`, and `beta\nalpha`. It does not hit `beta xxx alpha` or `alpha beta`. Each miss is success with `count: 0` and `results: []`.
3. Keyword `beta alpha` with `term_op` omitted hits `beta xxx alpha` and `alpha beta`. The same query with `term_op=or` hits a chunk that contains only `beta`. With `term_op=and`, that only-`beta` chunk is absent.
4. Keyword `beta-alpha` (unquoted, one field) hits `beta alpha` and does not hit `beta xxx alpha`.
5. `"beta alpha" gamma` with `term_op=or` hits a chunk that has the adjacent phrase and a chunk that has only `gamma`. With `and`, a chunk that has only `gamma` is absent, and a chunk that has the phrase plus `gamma` is present.
6. Query `beta OR alpha` with default `term_op` does not hit a chunk that contains `beta` and `alpha` and lacks the token `or`.
7. `mode=vector` with `term_op=or` still returns vector hits for a query the stub embedder can match, and does not apply the joiner. `term_op=not` on vector and on keyword returns `unknown term_op "not"`.
8. Hybrid keyword leg honors the phrase: a chunk `beta xxx alpha` gets no `keyword_score` for query `"beta alpha"`. A chunk `beta alpha` gets `keyword_score` and, in keyword mode, no vector fields. Use the existing stub embedder where a hybrid fixture is needed; keyword-mode assertions are enough when the stub vector does not retrieve the gap chunk.
9. A phrase hit under an allowed `path_prefixes` entry is returned. A stronger phrase hit outside the prefixes is not. Omitted allow-set fields stay unscoped.
10. REST `POST /v1/search` with `{"query":"\"beta alpha\"","term_op":"and","mode":"keyword"}` follows criteria 2. `term_op` omitted stays AND for unquoted `beta alpha`. `{"term_op":"not"}` is 400 `unknown term_op "not"`. `{"query":""}` stays 400 `query is required`. `{"query":"\"\"","mode":"keyword"}` is 400 `search failed: query has no searchable terms`.
11. MCP `search_local` tool error text for `term_op=not` is `unknown term_op "not"`. For `query` `""` it is `search failed: query has no searchable terms`.
12. `serverVersion` is `0.11.0`. `search_local` description and the `query` / `term_op` jsonschema strings match [MCP wording](#mcp-wording). `search_file` description and jsonschema strings are unchanged.
13. `git diff` for `internal/file/` is empty. Existing `search_file` phrase tests pass without edits other than the version assertion in `search_file_contract_test.go`.
14. No schema migration, no new env var, no chunker change. A phrase query works on an index built before this change.
15. `go test ./...` passes.
16. Docs task updates README and `docs/architecture.md` to the text in [Docs task](#docs-task). Engine leaves those files unchanged so the docs commit is the prose change.

### Docs task

Docs task (#141) only. Do not flip `docs/feature-backlog.md` (the `record-feature-complete.sh` run does that when Status is `done`).

Replace the keyword bullet under Search modes with:

- **keyword** — FTS5 BM25 over `chunks_fts` (`tokenize=unicode61`). A closed ASCII `"..."` is one FTS5 phrase: those tokens, in order, with no token between them, inside one chunk. Other text splits on Unicode whitespace; surrounding `"`, `'`, and backticks are trimmed. Units join with `term_op`: `and` (default) or `or`. `AND`, `OR`, `NOT`, and `NEAR` in the query text are literal tokens. `unicode61` lowercases, strips diacritics, and treats other characters as separators, so `"beta alpha"` also matches `beta-alpha` and a same-chunk `beta` / `alpha` split by a newline. It does not match a token in between, or the reverse order. Default overlap is 256 bytes (`SEARCHIFY_CHUNK_OVERLAP`); a phrase matches a soft boundary when one chunk still holds the adjacent tokens. No re-index. Shipped as [`opt-term-op`](./feature-backlog.md) (MCP **0.11.0**).

In the `search_file` section, replace the sentence that says `search_local` strips quotes and AND-joins tokens with: `search_local` keyword and `POST /v1/search` use the keyword contract above (FTS5 phrase plus `term_op`). `search_file` still treats a closed `"..."` as one literal substring of a single line, and unquoted tokens there remain independent substrings.

Replace the optional-scale sentence that lists `opt-term-op` as backlog with: Keyword phrase and `term_op` on `search_local` / `POST /v1/search` shipped as `opt-term-op` (MCP 0.11.0). `search_file` (MCP 0.10.0) is a separate line scanner. See [Search modes](#search-modes) and [search_file](#search_file).

Keep the guidance that hybrid is the routine choice when `vector_ready` is true, and that alternate names use `term_op=or` or separate keyword calls. The query string stays free of a boolean language.

README:

- `POST /v1/search` body row includes optional `term_op` (`and` default, or `or`).
- `search_local` query-semantics paragraph describes phrases, `term_op`, literal `OR`/`AND`/`NOT`/`NEAR`, hybrid-when-`vector_ready`, and the `search_file` line-substring difference.
- `search_file` section: FTS phrases are the `search_local` contract (MCP 0.11.0), and `search_file` itself is unchanged.
- Upgrading note: From MCP **0.11.0**, a closed `"..."` on `search_local` / `POST /v1/search` is an FTS5 phrase of adjacent tokens in one chunk. Older servers stripped the quotes and required every word somewhere in the chunk. Unquoted queries with `term_op` omitted stay AND. No re-index. `search_file` line phrases stay the MCP 0.10.0 behavior.

## Touchpoints

- `internal/local/query.go` — quote scan, `buildFTSQuery(raw, termOp)`, `term_op` validation
- `internal/local/searcher.go` — `SearchParams.TermOp`; keyword search and hybrid keyword candidates
- `internal/local/local_test.go` — compile table; indexed phrase, AND, OR, hyphen, newline
- `internal/mcp/tools_search_local.go` — `term_op` field and jsonschema
- `internal/mcp/server.go` — `search_local` description const, `serverVersion` `0.11.0`
- `internal/mcp/rest_v1.go` — `restSearchRequest.TermOp`, pass-through, `isClientSearchError`
- `internal/mcp/search_file_contract_test.go` — version assertion only
- New or extended MCP contract test for the `search_local` strings and the `term_op` / empty-phrase errors
- Path-allow and leg-score tests: one phrase-shaped case each, reusing current helpers
- Docs task: `README.md`, `docs/architecture.md`

Must stay consistent with [architecture.md](../architecture.md) path allow-set, per-leg scores, hybrid-when-`vector_ready`, and the `search_file` line scanner. The keyword-mode sentences that still describe quote-stripping AND are the pre-feature contract; the docs task replaces them. See [Questions](#questions).

## Out of scope

- Any edit under `internal/file/`, including sharing the quote scanner
- `search_file` parse or match changes, and folding this feature into that line scanner
- A boolean language in the query string (`NOT`, `NEAR`, parentheses, mixed AND/OR in one query, column filters)
- Prefix or wildcard syntax
- `case_sensitive` on `search_local`
- Changing the embedded string, the rerank string, chunk size, overlap, tokenizer options, or schema
- A CLI search command, a new env var, or a higher hybrid candidate pool
- Making unscoped hybrid-empty use the keyword empty-success shape
- `scripts/create-feature-issues.sh` (the backlog cell’s escaped pipe)
- The user-level Searchify skill outside this repo
- Closing parent issue #137, or marking the backlog row ✅ in the engine or docs task

---

## Implementation result

### Changes

- `buildFTSQuery` treats a closed ASCII `"..."` as one phrase unit and joins units with `term_op` (`and` by default, or `or`). `AND`, `OR`, `NOT`, and `NEAR` in the query text stay quoted literals. `SearchParams.TermOp` is checked in `local.Search` and again in `executeSearchLocal` before search, so a bad value is `unknown term_op "…"` and is not wrapped as `search failed`.
- The keyword leg uses that `MATCH` string. The vector leg and rerank still use the raw query. A query that scans to no units stays `query has no searchable terms`; REST returns 400 for that string and for `unknown term_op`. MCP `search_local` description, `query` / `term_op` jsonschema, and `serverVersion` are 0.11.0. `search_file` wording is unchanged; only its version assertion moved to 0.11.0.
- Tests cover the compile table, indexed phrase / AND / OR / hyphen / newline / literal `OR`, vector mode ignoring a valid `term_op`, one phrase path-allow case, one phrase leg-score case, and the REST/MCP error text.
- README and `docs/architecture.md` describe the keyword phrase contract, `term_op`, and the separate `search_file` line scanner. `record-feature-complete.sh` flips the backlog checkbox.

### Verification

- [x] `go test ./...` (compile table, indexed phrase/AND/OR, vector `term_op`, path allow, leg scores, MCP contract, REST 400s, existing `search_file` tests)
- [x] `go build -o bin/searchify ./cmd/searchify`
- [x] `git diff` for `internal/file/` is empty
- [x] Nothing left manual for the phrase and `term_op` rules. Tests index a fresh `unicode61` table; there is no schema or tokenizer change, so an index built before this change answers the same phrase queries.

### Deviations from spec

- `record-feature-complete.sh` treated any `` `opt-term-op` `` mention as an existing completion row, so the `opt-search-file-phrase` entry blocked `docs/feature-completed.md`. The check now requires a table cell `| `id` |`. The backlog ✅ from the first run is unchanged.

### Follow-ups

- Parent #137 stays open until the feature PR merges with `Closes #137`.
- The user-level Searchify skill (`~/.cursor/skills/searchify/SKILL.md`) still describes keyword quotes as non-phrases and lists `opt-term-op` as backlog. Left unchanged; that skill is out of scope.

---

## Handoff summary

- `search_local` and `POST /v1/search` compile a closed `"..."` to one FTS5 phrase (`"beta alpha"`), and join units with `term_op` `and` (default) or `or`. Query text `AND`/`OR`/`NOT`/`NEAR` stays quoted literals.
- Phrase match is `unicode61` token adjacency in one chunk (case fold, diacritics stripped, punctuation and newlines are separators). `search_file` stays a one-line literal substring; do not edit `internal/file`.
- Valid `term_op` affects the keyword leg only. The vector leg and rerank still use the raw query. Bad `term_op` is `unknown term_op "…"`. Empty phrases stay `query has no searchable terms`, and REST returns 400 for that string.
- No schema, env, or re-index change. MCP version **0.11.0**. Path allow-set and leg scores keep their current fields; keyword scores follow the new `MATCH`.
- Engine implements the compiler, API, and tests. Docs task (#141) updates README and architecture. Leave the backlog checkbox for `record-feature-complete.sh`.
