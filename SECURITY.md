# Security Policy

Searchify is a **local-first** search server. It indexes and serves content under operator-configured roots, with optional HTTP access protected by a shared Bearer token. It does **not** implement end-user identity or ACL policy — callers that need authorization (for example Groundline) must apply it before or around Searchify.

## Supported versions

| Version | Supported |
|---------|-----------|
| Latest `main` / newest release | Yes |
| Older tagged releases | Best-effort; please upgrade when possible |

Security fixes are applied to `main` and included in the next release. Backports to older tags are case-by-case.

## Reporting a vulnerability

Please **do not** open a public GitHub issue for security-sensitive reports.

Prefer one of:

1. **[GitHub Private Vulnerability Reporting](https://github.com/SpektrNO/searchify/security/advisories/new)** for this repository (preferred when enabled).
2. Contact the maintainers privately via the SpektrNO org / repository maintainers listed on GitHub.

Include:

- Affected version or commit
- Description and impact (read arbitrary paths? token bypass? SSRF? index/data exposure?)
- Reproduction steps or a minimal PoC
- Your preferred credit name (optional)

We will acknowledge receipt when we can, assess impact, and coordinate a fix and disclosure timeline. Please give us a reasonable window before public discussion.

## Threat model (summary)

**In scope for Searchify hardening**

- Staying inside `SEARCHIFY_ROOTS` for index, search, and file tools (path allowlisting)
- HTTP MCP / REST requiring a non-empty `SEARCHIFY_HTTP_TOKEN` (Bearer)
- Avoiding accidental secret leakage in logs, error messages, or committed examples
- Safe handling of untrusted file content during extract/index (DoS / resource exhaustion within reason)

**Operator responsibilities**

- Treat `SEARCHIFY_HTTP_TOKEN`, `LANGSEARCH_API_KEY`, embed/HTTP credentials, and `.env` as secrets
- Prefer binding `serve http` to localhost; terminate TLS on a reverse proxy if exposing beyond the machine ([`opt-tls-reverse-proxy`](docs/feature-backlog.md) is documentation/deploy guidance, not in-process TLS)
- Set `SEARCHIFY_ROOTS` narrowly — anything under a root can be indexed and returned to whoever can call the API or MCP session
- `path_prefixes` / `paths` on search are a **caller-supplied** retrieve constraint, not authentication
- Stdio MCP trusts the local agent host; do not expose stdio to untrusted clients
- Cloud features (`search_web`, LangSearch rerank) send query/snippets to third parties when enabled — review keys and data sensitivity before use

**Out of scope / non-goals**

- Multi-tenant ACL, SSO, or per-user authorization inside Searchify
- Guaranteeing safety of every third-party PDF/Office parser against adversarial documents (prefer process isolation defaults; keep extract timeouts and size caps)
- Supply-chain guarantees for optional local model downloads (kjarni / Ollama / HTTP embed backends)

## Safe configuration checklist

- [ ] `SEARCHIFY_ROOTS` limited to intended trees
- [ ] Strong unique `SEARCHIFY_HTTP_TOKEN` when using `serve http`
- [ ] HTTP listen address not publicly reachable without a hardened proxy
- [ ] Secrets only in environment / local `.env` (never committed)
- [ ] Understand that indexed content is available to any client that can authenticate to Searchify

## Preferred disclosure

After a fix is available, we prefer coordinated disclosure: private report → fix on `main` / release → public advisory or release note as appropriate.
