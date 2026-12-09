# Handoff: Exact phrase support in `search_file`

**Status:** done  
**Created:** 2026-12-09  
**Specifier:** spec complete  
**Developer:** implementer

## GitHub tracking

| Field | Value |
|-------|-------|
| Feature id | `opt-search-file-phrase` |
| Parent issue | #99 — https://github.com/SpektrNO/searchify/issues/99 |
| Open tasks | _(none)_ |
| Closed | `spec` (#100), `engine` (#101), `verify` (#102), `docs` (#103) |

Task order: `spec` → `engine` → `verify` → `docs` (no `audit` task for this feature)

## Intent

Make a closed double-quoted span in `search_file` one contiguous substring of a single line, using the existing `case_sensitive` fold, and document that unquoted tokens stay independent substrings. This stays on the line scanner; `search_local` / `chunks_fts` phrase syntax remains `opt-term-op`.

## Context (current behavior)

`search_file` does not read the index. `internal/file.Search` line-scans passthrough files and, for other indexed extensions, scans extractor text (`internal/extract`). Line numbers are 1-based scanner lines of that text (extracted lines for HTML/PDF/Office, not PDF page coordinates). `page` stays unset.

Parser today (`tokenize`):

- Trim the query, split on Unicode whitespace, `strings.Trim` each field with cutset `` "'` `` (double quote, single quote, backtick), drop empties.
- A quoted multi-word query is therefore several tokens. `"beta alpha"` becomes `beta` and `alpha`.
- There is no escape syntax.

Match today (`scoreLine`):

- Each token is a literal substring (`strings.Count`, not a word boundary, not a regexp).
- A line is a hit when **at least one** token occurs. `TestSearch` (`query: "alpha beta"`) expects both the alpha-only line and the line that contains both words, with the both-words line first.
- Score is the sum of per-token occurrence counts. When every token matches, add `2`.
- Sort: score descending, matched-token count descending, line ascending. `limit <= 0` becomes 10. No separate max cap.
- Snippet is `strings.TrimSpace` of the original line (not the folded copy).
- Case fold when `case_sensitive` is false or omitted: `strings.ToLower` on the line and on the needle, then `strings.Count`. `case_sensitive: true` skips that fold.
- Empty/whitespace query → `query is required`. Tokens that trim to nothing (`""`, `"`) → `query has no searchable terms`.
- MCP maps those failures to a tool error (`IsError: true`, text `search failed: …` or `access denied: …`) and still returns `duration_ms`. The handler’s Go error stays nil.

`search_local` keyword (`buildFTSQuery`) is a different contract: split on whitespace, strip the same quote cutset, join with `AND`. `TestBuildFTSQuery` locks `` shard "realm" `` → `"shard" AND "realm"`. Quoted text is not an FTS5 phrase. `POST /v1/search` uses that path. There is no REST or CLI twin of `search_file`.

## Technical contract

| Area | Requirement |
|------|-------------|
| MCP `search_file` | Same arguments: `path` (required), `query` (required), `limit` (optional, default 10), `case_sensitive` (optional bool, default false). No new field (`term_op`, phrase flag, regex). Update the tool description and `query` / `case_sensitive` jsonschema text to the strings in [MCP wording](#mcp-wording). |
| Match | Closed ASCII `"..."` (U+0022) is **one** literal substring needle, internal characters preserved. Unquoted tokens stay today’s independent substrings. Both go through the existing `scoreLine` rules. See [Parse](#parse) and [Match and rank](#match-and-rank). |
| Where it runs | Same two scanners: raw bytes for passthrough extensions, extractor text otherwise. One parser output feeds both. Do not special-case PDF/OCR. |
| `search_local` / REST | Unchanged. A quoted two-word `search_local` query is still two FTS terms joined by `AND` (acceptance criterion 10). `POST /v1/search` gains no phrase syntax and no `search_file` route. |
| CLI | No new command. |
| Env / storage | No new `SEARCHIFY_*` variable. No schema, FTS, or vector change. `search_file` still must not open `chunks_fts`. |
| Errors | Keep today’s tool-error shape and sentences: `query is required`, `query has no searchable terms`, `access denied: %v`, `search failed: %v`. A phrase that matches nothing is success with `count: 0` and `results: []` (empty slice, not JSON null). |
| Response | Unchanged JSON: `count`, `results[]` (`id`, `title`, `path`, `snippet`, `score`, `source: "file"`, `line`), `duration_ms`. Do not add `keyword_score` / `page` on this tool. `id` remains `path:line`, `title` remains `basename:line`. |
| MCP version | Bump `serverVersion` from `0.9.4` to **`0.10.0`**. Closed quotes change which lines match; response fields do not. |
| Performance | Still one sequential read, or one extract plus a line scan. No index lookup and no latency SLO. |
| Acceptance | See [Acceptance criteria](#acceptance-criteria). |

### Parse

Apply `strings.TrimSpace` to the query first (unchanged). If that is empty, return `query is required` before parsing.

Scan left to right. Skip Unicode whitespace **between** units only.

1. **Phrase.** If the next character is ASCII `"`, and a later `"` exists, the needle is the exact interior (no trim, no unescape, no case fold). Advance to the character after the closing quote. Resume immediately, so `"foo"bar` is the needle `foo` plus an unquoted token `bar`.
2. **Drop empty phrases.** If `strings.TrimSpace(interior)` is empty (`""`, `"`   `"`), drop that unit. `""` inside a larger query is not an escaped quote.
3. **Unclosed quote.** If `"` is the current character and no later `"` exists, do not open a phrase. Read an unquoted token from that `"`. Edge-trim then removes the leading quote, which is today’s behavior. `"beta alpha` (no close) is tokens `beta` and `alpha`.
4. **Unquoted token.** Otherwise read until the next Unicode whitespace. `strings.Trim` with cutset `` "'` ``. Drop the token if it is empty. A `"` that is not at this scan position stays inside the token (`foo"bar` is one token `foo"bar`).
5. **No other delimiters.** Apostrophes, backticks, and curly quotes (`“”`) never start a phrase. `'beta alpha'` stays two tokens, `beta` and `alpha`.
6. **No escapes.** A `"` always closes a phrase when one is open. The backslash in `"foo\"bar"` is just a character in the interior `foo\`; the quote after it closes the phrase.
7. **Case.** Store needles in source case. Fold only at match time.

If no units remain, return `query has no searchable terms`.

Interior whitespace is significant. `"beta  alpha"` (two spaces) is one needle. Unquoted `beta  alpha` is still two tokens, because whitespace between unquoted tokens is only a separator.

A newline inside a quoted span is part of the needle. Scanner lines do not contain the line break, so that needle matches no line. Do not return an error for that.

### Match and rank

Do not add a second matcher. Each unit, phrase or token, is a literal substring:

- `case_sensitive: false` (default): `strings.ToLower` on the line and on the needle, then `strings.Count`. Not `EqualFold`, not a custom case fold.
- `case_sensitive: true`: `strings.Count` on the raw line and needle.
- Metacharacters are literal. `alpha` matches `alphanumeric`. `"beta alpha"` matches `xbeta alpha y` and does not match `alpha beta`, `beta  alpha` (different spacing), or `beta` / `alpha` on separate lines.
- `strings.Count` is non-overlapping, same as today.

Hit and score, unchanged over the unit list:

- Hit when one or more units occur on the line.
- Score = sum of occurrence counts. If every unit occurs at least once, add `2`.
- Sort by score desc, matched-unit count desc, line asc. Then apply `limit` (default 10 when `<= 0`). No new cap.
- Snippet stays the trimmed original line.

So `beta alpha` (unquoted) still hits a line that has only `beta`. `"beta alpha" baz` hits a line that has the contiguous phrase, a line that has only `baz`, and ranks a line that has both above either one. A line whose words are `beta … alpha` with something in between does not satisfy the phrase unit.

### MCP wording

Tool `Description`:

```text
Search for text within a single local file under configured roots. A double-quoted "..." span is one contiguous substring on a single line. Unquoted tokens are independent substrings (any token can hit; lines with every token rank higher).
```

`query` jsonschema:

```text
text to search for. "..." is one contiguous substring of a single line; case folding follows case_sensitive. Unquoted whitespace-separated tokens are independent substrings (not an FTS AND and not a phrase). Single quotes and backticks are not phrase marks.
```

`case_sensitive` jsonschema:

```text
when true, match line text exactly; when false or omitted, fold with strings.ToLower (default false)
```

Leave `path` and `limit` descriptions as they are. Path resolution (`SEARCHIFY_PATH_BASE`, then roots, no process cwd) stays in `config.AllowedPath`.

### Example

File lines:

```text
alpha beta
beta alpha line
alpha x beta
beta
```

| Query | `case_sensitive` | Lines that hit, best first |
|-------|------------------|----------------------------|
| `alpha beta` | false | `alpha beta`, `beta alpha line`, `alpha x beta`, then `beta`. The three lines that contain both tokens tie on score; line number breaks the tie. The one-token line ranks last. |
| `"beta alpha"` | false | `beta alpha line` only |
| `"Beta Alpha"` | false | `beta alpha line` only |
| `"Beta Alpha"` | true | no hits |
| `"beta alpha"` | true | `beta alpha line` only |
| `"alpha beta"` | false | `alpha beta` only |
| `"beta  alpha"` | false | no hits (one space on the line) |
| `'beta alpha'` | false | same lines as unquoted `beta alpha` |
| `"beta alpha` (unclosed) | false | same lines as unquoted `beta alpha` |
| `"beta alpha" beta` | false | `beta alpha line` first (phrase and token). Then `alpha beta`, `alpha x beta`, and `beta`, in that line order: each contains the token `beta` and not the contiguous phrase. |

`search_local` query `"beta alpha"` is still the FTS expression `"beta" AND "alpha"` inside one chunk. Order and adjacency still do not matter there.

## Touchpoints

Best guess — implementer confirms:

- `internal/file/scanner.go` — replace `tokenize` with the unit parser; keep `scoreLine` / both scan loops
- `internal/file/scanner_test.go` — phrase, case, unquoted regression, unclosed quote, single quotes, spacing, cross-line
- `internal/mcp/tools_search_file.go` — description strings only; handler stays a pass-through to `file.Search`
- `internal/mcp/server.go` — tool `Description` and `serverVersion` `0.10.0`
- `internal/local/local_test.go` — extend `TestBuildFTSQuery` so `"beta alpha"` still becomes `"beta" AND "alpha"` (guard against editing `buildFTSQuery`)
- One non-passthrough check: `Search` on a small `.html` file. `<p>beta alpha</p>` hits `"beta alpha"`. `<p>beta</p><p>alpha</p>` does not (the HTML extractor puts a newline before each of those tags). Do not assert a specific HTML line number.
- Docs task (not engine): `README.md` `search_file` section and the upgrading note; `docs/architecture.md` tool-table row and the optional-scale sentence that still calls this feature backlog. Add a short `search_file` subsection that records the phrase vs unquoted vs FTS split. Leave the `feature-backlog.md` status ⬜; `record-feature-complete.sh` runs when the feature is done.

Must not contradict [architecture.md](../architecture.md) search modes, path allow-set, or per-leg scores. `buildFTSQuery` stays quote-stripping AND. See [Questions](#questions).

## Out of scope

- `opt-term-op` — FTS5 phrases and `term_op` on `search_local` / `POST /v1/search`
- Boolean `AND` / `OR` / `NOT` in the `search_file` query string (those words stay literal tokens when unquoted)
- A new REST route, CLI search command, env var, or MCP argument
- Word-boundary, regex, fuzzy, or cross-line matches
- Escape sequences, `""` as an embedded quote, or phrase delimiters other than ASCII `"`
- Changing extractors, chunking, rank weights beyond the existing `+2`, `limit` default, path allowlisting, or `duration_ms`
- Marking the backlog row ✅ or closing parent issue #99
- Editing the user-level Searchify skill (`~/.cursor/skills/searchify/SKILL.md`); it still describes this item as backlog

## Questions

No blocking conflict with `docs/architecture.md`.

- Search modes already say keyword FTS strips quotes and joins with `AND`, and that `search_file` phrases are a separate line scanner. This spec follows that split. Do not implement FTS phrases here.
- The MCP tools table calls `search_file` “Keyword search in one file.” The scanner is a substring scan where any unquoted token can hit. Keep that. The docs task should reword the table so it does not read as FTS `AND`.
- The optional-scale bullet still says this feature is backlog. That sentence is updated in the docs task after the matcher exists. It does not constrain the algorithm above.
- Leave the neighboring bullet that still calls path allow-set backlog alone. That drift is pre-existing and out of scope.

## Risks / notes

- Callers who passed `"several words"` today received per-word substring hits. After `0.10.0` they get a contiguous match. That is the backlog request; the minor version and the README upgrading note are how it is announced.
- Unclosed `"`, single quotes, and backticks keep today’s split so half-typed quotes do not suddenly become a phrase.
- Phrase support is a parser change. A second matching implementation would drift from `scoreLine` (any-unit hit, `+2`, `strings.Count`).

## Acceptance criteria

1. `"beta alpha"` hits a line containing that contiguous text and does not hit `alpha beta`, `alpha x beta`, or `beta` and `alpha` on adjacent lines.
2. `"Beta Alpha"` hits `beta alpha` when `case_sensitive` is false or omitted, and misses it when `case_sensitive` is true. The true case hits the exact-case line.
3. Unquoted `alpha beta` still hits a line that contains only one of the words, and the line that contains both ranks first (`TestSearch` behavior, extended if the fixture needs an only-one line).
4. `"beta alpha" beta` hits phrase-only lines and token-only lines; a line with both ranks above either.
5. `"beta  alpha"` (two spaces) misses `beta alpha` (one space). Unquoted `beta  alpha` still acts as two tokens.
6. `'beta alpha'` and unclosed `"beta alpha` match the same lines as unquoted `beta alpha`. `"beta alpha"` does not.
7. `"foo"bar` is needle `foo` plus token `bar` (either can hit). `foo"bar baz"` does not treat the inner quote as a phrase start: tokens `foo"bar` and `baz`.
8. `""`, `"   "`, and `"` return `query has no searchable terms`. Whitespace-only query returns `query is required`. Zero phrase matches return `count: 0`, `results: []`, and no tool error.
9. The same phrase rule applies to extractor text (HTML fixture above). Passthrough `.txt` covers the other cases.
10. `TestBuildFTSQuery` still passes, and `buildFTSQuery("\"beta alpha\"")` is `"beta" AND "alpha"`.
11. MCP descriptions match [MCP wording](#mcp-wording). `serverVersion` is `0.10.0`. Arguments and response fields are otherwise unchanged.
12. `go test ./...` passes. No new env, migration, or REST route.

---

## Implementation result

### Changes

- `internal/file.parseUnits` replaces `tokenize`. A closed ASCII `"..."` is one literal substring needle (interior kept, no unescape). Unquoted tokens stay independent substrings. Both still go through `scoreLine`, which folds with `strings.ToLower` unless `case_sensitive` is true. Raw files and extractor text share that parser.
- MCP `search_file` description and `query` / `case_sensitive` jsonschema match the handoff wording. `serverVersion` is `0.10.0`. No new argument. `buildFTSQuery`, REST, and CLI are unchanged.
- Tests cover phrase vs unquoted vs case, spacing, unclosed quotes, HTML extractor text, empty queries, and `buildFTSQuery("\"beta alpha\"")` → `"beta" AND "alpha"`.
- README `search_file` section, query-semantics note, and the 0.10.0 upgrading note. Architecture tool table, component row, keyword-mode sentence, `search_file` subsection, and the optional-scale sentence. Backlog status is flipped by `record-feature-complete.sh`.

### Verification

- [x] `go test ./...` (file phrase cases, HTML extract, MCP contract/error shape, `TestBuildFTSQuery`)
- [x] `go build -o bin/searchify ./cmd/searchify`
- [x] Nothing left manual for the match rule; tool strings are asserted in `TestSearchFileMCPContract`

### Deviations from spec

- None

### Follow-ups

- `opt-term-op` is still the FTS5 phrase / `term_op` work for `search_local` and `POST /v1/search`.
- The user-level Searchify skill (`~/.cursor/skills/searchify/SKILL.md`) still describes `search_file` phrases as backlog. Left unchanged, per the handoff.

---

## Handoff summary (for developer)

- Parse `search_file` so a closed `"..."` is one literal line substring; keep unquoted tokens as independent substrings (any token hits, all tokens rank higher by the existing `+2`).
- Reuse `scoreLine` for phrases and tokens, including `strings.ToLower` unless `case_sensitive` is true. Apply that to raw files and extractor text.
- Leave `buildFTSQuery`, `POST /v1/search`, CLI, and env vars unchanged. No new MCP field.
- Bump MCP to `0.10.0` and update the `search_file` description strings. README and architecture wait for the docs task.
- Acceptance is the phrase vs unquoted vs FTS cases in this handoff, plus `go test ./...`.
