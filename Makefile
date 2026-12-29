SHELL := /bin/bash
API_DIR := apps/api
WEB_DIR := apps/web

-include .env
export

.PHONY: up down logs psql migrate-up migrate-down migrate-create api web dev seed tidy

up:
	docker compose up -d

down:
	docker compose down

logs:
	docker compose logs -f

psql:
	docker compose exec postgres psql -U myquiz -d myquiz

migrate-up:
	cd $(API_DIR) && goose -dir migrations postgres "$$DATABASE_URL" up

migrate-down:
	cd $(API_DIR) && goose -dir migrations postgres "$$DATABASE_URL" down

migrate-create:
	@read -p "Migration name: " name; \
	cd $(API_DIR) && goose -dir migrations create $$name sql

api:
	cd $(API_DIR) && air

web:
	cd $(WEB_DIR) && npm run dev

dev: up
	@echo "waiting for postgres..."
	@until docker compose exec -T postgres pg_isready -U myquiz -d myquiz >/dev/null 2>&1; do sleep 1; done
	@$(MAKE) migrate-up
	@$(MAKE) -j2 api web

seed:
	cd $(API_DIR) && go run ./cmd/seed

tidy:
	cd $(API_DIR) && go mod tidy
