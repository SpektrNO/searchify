# Handoff: opt-rest-v1-remove

**Status:** implementing  
**Created:** 2026-12-12  
**Specifier:** lean (in-supervisor)  
**Developer:** in progress

## GitHub tracking

| Field | Value |
|-------|-------|
| Feature id | `opt-rest-v1-remove` |
| Parent issue | #143 — https://github.com/SpektrNO/searchify/issues/143 |
| Open tasks | `engine` #145, `verify` #146, `docs` #147 |

Task order: `spec` → `engine` → `verify` → `docs`

## Intent

Expose `POST /v1/remove` as a Bearer-auth REST twin of MCP `remove_paths` / CLI `remove`, so app backends can drop indexed paths without MCP JSON-RPC.

## Technical contract

| Area | Requirement |
|------|-------------|
| MCP tools | Unchanged (`remove_paths` stays) |
| REST | `POST /v1/remove` — JSON body `{ "paths": ["…"] }`; non-empty `paths` required |
| Auth / errors | Same Bearer token as other `/v1/*`; `{ "error": "…" }` for 400/401/405/500 |
| Response | Same shape as MCP output: `removed`, `skipped`, `errors`, optional `messages`, `duration_ms` |
| Behavior | Delegate to `local.RemovePaths` (exact path or children under `P/`; need not exist on disk; outside roots → skipped/errors per existing report) |
| Acceptance | HTTP tests: 401, 400 empty paths, happy-path remove after index; `go test ./...` |

## Touchpoints

- `internal/mcp/http.go` — register route + listen log
- `internal/mcp/rest_v1.go` — `handleV1Remove`
- `internal/mcp/http_test.go` — REST coverage
- `README.md`, `docs/architecture.md`, backlog / completed

## Out of scope

- New MCP tools, prune/watch changes, `GET /v1/status`
- Changing `RemovePaths` semantics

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
