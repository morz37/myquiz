SHELL := /bin/bash
API_DIR := apps/api
WEB_DIR := apps/web

-include .env
export

.PHONY: api web dev seed tidy build-api web-export desktop-bin desktop

# Runs the Go API. It opens the local SQLite database and serves media from disk;
# no external services are required.
api:
	cd $(API_DIR) && go run ./cmd/api

web:
	cd $(WEB_DIR) && PORT=3000 NEXT_PUBLIC_API_ORIGIN=http://localhost:8080 npm run dev

# Builds the static frontend export and copies it into the Go module so it is
# embedded into the API binary.
web-export:
	cd $(WEB_DIR) && npm run build
	rm -rf $(API_DIR)/internal/web/dist
	mkdir -p $(API_DIR)/internal/web/dist
	cp -R $(WEB_DIR)/out/. $(API_DIR)/internal/web/dist/
	touch $(API_DIR)/internal/web/dist/.gitkeep

dev:
	@$(MAKE) -j2 api web

seed:
	cd $(API_DIR) && go run ./cmd/seed

build-api:
	cd $(API_DIR) && go build -o ../../dist/myquiz-api ./cmd/api

tidy:
	cd $(API_DIR) && go mod tidy

# Builds the Go API binary that the desktop app ships as a sidecar. A universal
# (arm64 + x86_64) binary matches whichever Electron architecture is packaged;
# the SQLite driver is pure Go, so no cgo is involved.
desktop-bin:
	mkdir -p apps/desktop/resources
	cd $(API_DIR) && GOARCH=arm64 go build -o ../desktop/resources/myquiz-api-arm64 ./cmd/api
	cd $(API_DIR) && GOARCH=amd64 go build -o ../desktop/resources/myquiz-api-amd64 ./cmd/api
	lipo -create -output apps/desktop/resources/myquiz-api \
		apps/desktop/resources/myquiz-api-arm64 apps/desktop/resources/myquiz-api-amd64
	rm -f apps/desktop/resources/myquiz-api-arm64 apps/desktop/resources/myquiz-api-amd64

# Full local macOS build: embedded frontend + Go sidecar + .dmg (unsigned).
desktop: web-export desktop-bin
	cd apps/desktop && npm install && npm run dmg
