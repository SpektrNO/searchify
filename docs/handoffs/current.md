# Handoff: opt-folder-tree

**Status:** implementing  
**Created:** 2026-12-14  
**Specifier:** lean (in-supervisor)  
**Developer:** in progress

## GitHub tracking

| Field | Value |
|-------|-------|
| Feature id | `opt-folder-tree` |
| Parent issue | #149 — https://github.com/SpektrNO/searchify/issues/149 |
| Open tasks | `verify`, `docs` (engine closing) |

Task order: `spec` → `engine` → `verify` → `docs`

## Intent

Give agents an on-disk nested folder tree under `SEARCHIFY_ROOTS` for navigation — distinct from flat `list_indexed_files` (SQLite inventory only).

## Technical contract

| Area | Requirement |
|------|-------------|
| MCP tool | `folder_tree` — inputs: optional `path` (default: all roots or single root when one), optional `depth` (default sensible, e.g. 3; 0 = unlimited with hard entry cap), optional `include_files` (default false = dirs only). Output: nested JSON tree + `duration_ms`. |
| REST twin | `GET /v1/folder_tree?path=&depth=&include_files=` — same shape; Bearer auth. |
| Path / security | Resolve via `cfg.AllowedPath`; refuse outside roots. Reuse `SkipPath` / `SkipFile` (built-ins + `SEARCHIFY_EXCLUDE_*`). Do **not** use extension allowlist (`indexablePaths`). |
| Caps | Hard max nodes (e.g. 5000) and max depth ceiling (e.g. 20) so broad roots cannot explode responses. Truncation flagged in output. |
| Acceptance | Tree omits `node_modules` / exclude dirs; depth truncates; path outside roots errors; MCP + REST return nested structure; `go test ./...` green. |

## Touchpoints

- `internal/local/folder_tree.go` (+ tests) — disk walk via `walkDirectories` + Skip*
- `internal/mcp/tools_folder_tree.go`, `server.go` (register + bump `serverVersion`)
- `internal/mcp/http.go`, `rest_v1.go` (+ HTTP test)
- `README.md`, `docs/architecture.md` (inventory vs on-disk tree), backlog/completed

Must not contradict [architecture.md](../architecture.md).

## Out of scope

- Index inventory changes to `list_indexed_files` / `GET /v1/files`
- Watching / auto-refresh of trees
- Symlink following beyond existing walk behavior
- Filtering by extension / indexability

---

## Implementation result

*(Developer fills this section.)*

### Changes

- 

### Verification

- [ ] How tested
- [ ] What remains manual

### Deviations from spec

- None / list with rationale

### Follow-ups

- 
