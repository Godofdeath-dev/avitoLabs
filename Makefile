SHELL := bash

.PHONY: generate run migrate test test-integration lint

generate:
	protoc --plugin=protoc-gen-go="$(shell go tool -n protoc-gen-go)" --plugin=protoc-gen-go-grpc="$(shell go tool -n protoc-gen-go-grpc)" --go_out=internal/generated --go_opt=paths=source_relative --go-grpc_out=internal/generated --go-grpc_opt=paths=source_relative -I contracts/proto contracts/proto/trip/v1/trip_service.proto contracts/proto/push/v1/push.proto
	go tool oapi-codegen -generate types,chi-server,spec -package api -o internal/generated/api.gen.go contracts/openapi/trip-service.openapi.yaml
	go generate ./...

run:
	set -a; if [ -f .env ]; then . ./.env; fi; set +a; go run ./cmd/trip-service

migrate:
	set -a; if [ -f .env ]; then . ./.env; fi; set +a; go tool goose -dir migrations postgres "$$DATABASE_URL" up

test:
	set -a; if [ -f .env ]; then . ./.env; fi; set +a; : "$${DATABASE_URL:?DATABASE_URL is required for integration tests}"; go test -race -count=2 -tags=integration -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out

test-integration:
	set -a; if [ -f .env ]; then . ./.env; fi; set +a; : "$${DATABASE_URL:?DATABASE_URL is required for integration tests}"; go test -race -count=2 -tags=integration ./...

lint:
	golangci-lint run
