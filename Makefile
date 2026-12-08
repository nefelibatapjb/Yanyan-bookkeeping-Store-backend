.PHONY: format lint build docker-up docker-down generate-sqlc generate-swag run migrate-up migrate-down migrate-create

format:
	@goimports -w .
	@gofmt -s -w .

lint: format
	golangci-lint run ./...

build:
	go build -o bin/ ./cmd/...

docker-up:
	docker compose -f docker/docker-compose.yaml up -d --build

docker-down:
	docker compose -f docker/docker-compose.yaml down

generate-sqlc:
	sqlc generate

generate-swag:
	swag init -g cmd/server/main.go -o docs

run:
	go run cmd/server/main.go

MIGRATE_URL ?= postgres://bookkeeping:devpass@localhost:5432/bookkeeping?sslmode=disable

migrate-up:
	migrate -path migrations -database "$(MIGRATE_URL)" up

migrate-down:
	migrate -path migrations -database "$(MIGRATE_URL)" down 1

migrate-create:
	migrate create -ext sql -dir migrations -seq $(name)