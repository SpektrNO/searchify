.PHONY: build build-win test tidy run run-http index index-force embed embed-force bench curl-http

build:
	go build -o bin/searchify ./cmd/searchify

# Cross-compile a Windows amd64 binary (run from Linux/WSL/macOS).
build-win:
	GOOS=windows GOARCH=amd64 go build -o bin/searchify.exe ./cmd/searchify

test:
	go test ./...

tidy:
	go mod tidy

bench:
	go test -bench=BenchmarkSearch -benchmem ./internal/local/

# Loads .env.mcp if present (for SEARCHIFY_*). Cursor MCP uses .cursor/mcp.json instead.
run: build
	@set -a; \
	[ -f .env.mcp ] && . ./.env.mcp; \
	set +a; \
	if [ -z "$${SEARCHIFY_ROOTS}" ]; then \
		echo 'error: SEARCHIFY_ROOTS is required. Set it in .env.mcp or run: make run SEARCHIFY_ROOTS=/path' >&2; \
		exit 1; \
	fi; \
	./bin/searchify mcp stdio

run-http: build
	@set -a; \
	[ -f .env ] && . ./.env; \
	set +a; \
	if [ -z "$${SEARCHIFY_ROOTS}" ]; then \
		echo 'error: SEARCHIFY_ROOTS is required. Set it in .env or the environment.' >&2; \
		exit 1; \
	fi; \
	if [ -z "$${SEARCHIFY_HTTP_TOKEN}" ]; then \
		echo 'error: SEARCHIFY_HTTP_TOKEN is required. Set it in .env or the environment.' >&2; \
		exit 1; \
	fi; \
	addr="$${SEARCHIFY_HTTP_ADDR:-127.0.0.1:8080}"; \
	./bin/searchify serve http --addr "$$addr"

# Index every file under SEARCHIFY_ROOTS. Can run beside `make run-http`.
index: build
	@set -a; \
	[ -f .env ] && . ./.env; \
	set +a; \
	if [ -z "$${SEARCHIFY_ROOTS}" ]; then \
		echo 'error: SEARCHIFY_ROOTS is required. Set it in .env or the environment.' >&2; \
		exit 1; \
	fi; \
	old_ifs=$$IFS; \
	IFS=','; \
	set -f; \
	set -- $$SEARCHIFY_ROOTS; \
	set +f; \
	IFS=$$old_ifs; \
	./bin/searchify index "$$@"

# Re-index every file under SEARCHIFY_ROOTS. Can run beside `make run-http`.
index-force: build
	@set -a; \
	[ -f .env ] && . ./.env; \
	set +a; \
	if [ -z "$${SEARCHIFY_ROOTS}" ]; then \
		echo 'error: SEARCHIFY_ROOTS is required. Set it in .env or the environment.' >&2; \
		exit 1; \
	fi; \
	old_ifs=$$IFS; \
	IFS=','; \
	set -f; \
	set -- $$SEARCHIFY_ROOTS; \
	set +f; \
	IFS=$$old_ifs; \
	./bin/searchify index --force "$$@"

# Backfill missing vectors under SEARCHIFY_ROOTS. Can run beside `make run-http`.
embed: build
	@set -a; \
	[ -f .env ] && . ./.env; \
	set +a; \
	if [ -z "$${SEARCHIFY_ROOTS}" ]; then \
		echo 'error: SEARCHIFY_ROOTS is required. Set it in .env or the environment.' >&2; \
		exit 1; \
	fi; \
	old_ifs=$$IFS; \
	IFS=','; \
	set -f; \
	set -- $$SEARCHIFY_ROOTS; \
	set +f; \
	IFS=$$old_ifs; \
	./bin/searchify embed "$$@"

# Re-embed every chunk under SEARCHIFY_ROOTS (e.g. after SEARCHIFY_EMBED_MODEL change).
embed-force: build
	@set -a; \
	[ -f .env ] && . ./.env; \
	set +a; \
	if [ -z "$${SEARCHIFY_ROOTS}" ]; then \
		echo 'error: SEARCHIFY_ROOTS is required. Set it in .env or the environment.' >&2; \
		exit 1; \
	fi; \
	old_ifs=$$IFS; \
	IFS=','; \
	set -f; \
	set -- $$SEARCHIFY_ROOTS; \
	set +f; \
	IFS=$$old_ifs; \
	./bin/searchify embed --force "$$@"

# Prune chunks that are not in the index under SEARCHIFY_ROOTS. Can run beside `make run-http`.
prune-dry-run: build
	@set -a; \
	[ -f .env ] && . ./.env; \
	set +a; \
	if [ -z "$${SEARCHIFY_ROOTS}" ]; then \
		echo 'error: SEARCHIFY_ROOTS is required. Set it in .env or the environment.' >&2; \
		exit 1; \
	fi; \
	old_ifs=$$IFS; \
	IFS=','; \
	set -f; \
	set -- $$SEARCHIFY_ROOTS; \
	set +f; \
	IFS=$$old_ifs; \
	./bin/searchify prune --dry-run "$$@"

# Prune chunks that are not in the index under SEARCHIFY_ROOTS. Can run beside `make run-http`.
prune: build
	@set -a; \
	[ -f .env ] && . ./.env; \
	set +a; \
	if [ -z "$${SEARCHIFY_ROOTS}" ]; then \
		echo 'error: SEARCHIFY_ROOTS is required. Set it in .env or the environment.' >&2; \
		exit 1; \
	fi; \
	old_ifs=$$IFS; \
	IFS=','; \
	set -f; \
	set -- $$SEARCHIFY_ROOTS; \
	set +f; \
	IFS=$$old_ifs; \
	./bin/searchify prune "$$@"

curl-http:
	curl -X POST http://127.0.0.1:8080/mcp \
		-H "Authorization: Bearer $${SEARCHIFY_HTTP_TOKEN}" \
		-H "Content-Type: application/json" \
		-d '{"jsonrpc": "2.0", "method": "mcp.describe", "params": {}}'
