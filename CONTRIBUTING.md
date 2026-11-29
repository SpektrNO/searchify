# Contributing to Searchify

Thanks for helping improve Searchify. This guide covers local setup, how we ship features, and what a good PR looks like. By participating, you agree to follow our [Code of Conduct](CODE_OF_CONDUCT.md).

Product architecture lives in [docs/architecture.md](docs/architecture.md); issue lifecycle in [docs/github-workflow.md](docs/github-workflow.md).

## Prerequisites

- Go version matching [go.mod](go.mod) (currently 1.26+)
- `gh` authenticated if you will touch GitHub issues (`gh auth login` or `GH_TOKEN` / `.env` — see [`.env.example`](.env.example))
- Optional: Poppler (`pdftotext`) for reliable PDF extract; `python3` / `node` / `dotnet` for code-symbol analyzers

Do **not** commit `.env`, tokens, or API keys.

## Build and test

```bash
go mod tidy
make build          # → bin/searchify
make test           # go test ./...
make bench          # report-only keyword/hybrid benches
```

Smoke locally:

```bash
cp .env.example .env   # edit SEARCHIFY_ROOTS (and other vars)
make index             # or: ./bin/searchify index --skip-embed …
make run               # mcp stdio (loads .env)
# or: make run-http
```

`SEARCHIFY_EXCLUDE_DIRS` / `SEARCHIFY_EXCLUDE_FILES` accept comma and/or newline lists (`#` comments). Quote multiline values in `.env` so the shell keeps the whole list.

## Branching and pull requests

1. Prefer one branch per feature: `feature/<feature-id>` (from [docs/feature-backlog.md](docs/feature-backlog.md)). Small fixes may use `fix/…` or `chore/…`.
2. Keep commits focused; message should explain **why**.
3. Open a PR against `main`. For backlog features, the PR body must include `Closes #<parent-feature-issue>` so merge closes the parent. Close **task** sub-issues as you finish them — do not close the parent by hand before merge.
4. Definition of done for features:
   - Behavior covered by tests or clear manual checks (`go test ./...` green)
   - Non-obvious decisions recorded under `docs/` when needed
   - [README.md](README.md) updated for new commands, Make targets, env vars, or workflows
   - Backlog/completed bookkeeping via `./scripts/record-feature-complete.sh` when Status is done

## Feature workflow (agents and humans)

Backlog-driven work uses GitHub feature issues + task sub-issues (`spec` → `engine` → `verify` → `docs`).

```bash
./scripts/load-feature-issue.sh <feature-id|issue#>
./scripts/github-issue-status.sh in-progress <task#> <parent#>
```

Cursor agent shortcuts (see `.cursor/skills/spec-and-implement/SKILL.md`):

| Command | Behavior |
|---------|----------|
| `/spec-only <feature>` | Spec → `docs/handoffs/current.md` |
| `/implement-handoff` | Implement from current handoff |
| `/spec-and-implement <feature>` | Full pipeline |
| `/lean-implement <feature>` | Thin handoff + implement in-chat |

Handoffs: start from [docs/handoffs/_template.md](docs/handoffs/_template.md); archive finished work under `docs/handoffs/archive/`.

Bootstrap missing GitHub issues from the backlog with `./scripts/create-feature-issues.sh` (prefer `--dry-run` first). Details: [docs/github-workflow.md](docs/github-workflow.md).

## Code and docs expectations

- **Surgical changes** — touch only what the task needs; avoid drive-by refactors.
- **Contracts** — MCP tool I/O, REST `/v1/*`, and env vars are part of the product surface; update README (and architecture when behavior is non-obvious).
- **Fail-soft** — index/search paths should degrade clearly (skip file, keyword-only, actionable errors), not silently corrupt the index.
- **Tests** — prefer table-driven unit tests next to the package you change; keep benches report-only unless you intend to gate CI on them.

## Security

See [SECURITY.md](SECURITY.md) for vulnerability reporting and the threat model. Do **not** file public issues for security-sensitive findings.

## Reporting bugs

Open a GitHub issue with:

- Searchify version / commit
- Relevant env (roots, embed engine/model, rerank backend) — redact secrets
- Repro steps and expected vs actual
- Whether `index_status` showed `vector_ready` / exclude-related surprises

## License

By contributing, you agree that your contributions are licensed under the same terms as the repository ([LICENSE](LICENSE)).
