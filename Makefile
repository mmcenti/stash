.PHONY: setup dev api-dev web-dev db-apply sqlc test bundle image

export DATABASE_URL ?= $(CURDIR)/.data/stash.db

setup:
	npm ci

dev: export APP_ENV ?= development
dev: export PUBLIC_ORIGIN ?= http://localhost:5173
dev: db-apply
	@trap 'kill $$api_pid 2>/dev/null || true' EXIT INT TERM; \
	$(MAKE) api-dev & api_pid=$$!; \
	$(MAKE) web-dev

api-dev:
	cd apps/api && go run ./cmd/api serve

web-dev:
	npm run dev --workspace apps/web

db-apply:
	cd apps/api && go run ./cmd/api migrate

sqlc:
	cd apps/api && sqlc generate

test:
	cd apps/api && go test ./... -v
	npm run check --workspace apps/web

bundle:
	npm run build --workspace apps/web
	node scripts/embed-web.mjs
	cd apps/api && CGO_ENABLED=0 go build -trimpath -o dist/stash ./cmd/api

image:
	docker build -f apps/api/Dockerfile -t stash:local .
