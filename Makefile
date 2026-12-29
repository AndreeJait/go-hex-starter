# Tool versions. Tools run with `go run`, so nothing needs installing but Go.
SQLC_VERSION          := v1.31.1
BUF_VERSION           := v1.76.0
PROTOC_GEN_GO_VERSION := v1.36.12
CONNECT_VERSION       := v1.21.1
GOLANGCI_VERSION      := v2.16
DLV_VERSION           := v1.28.0

# The module path comes from go.mod, so the generators keep working after
# gonew renames the module. GOWORK=off: in a workspace, go list -m names
# every module.
MODULE := $(shell GOWORK=off go list -m)

# buf.gen.yaml cannot read the module path, so the template is passed here.
BUF_TEMPLATE := {"version":"v2","clean":true,"managed":{"enabled":true,"override":[{"file_option":"go_package_prefix","value":"$(MODULE)/api/gen"}]},"plugins":[{"local":["go","run","google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)"],"out":"api/gen","opt":"paths=source_relative"},{"local":["go","run","connectrpc.com/connect/cmd/protoc-gen-connect-go@$(CONNECT_VERSION)"],"out":"api/gen","opt":["paths=source_relative","simple"]}]}

# Local settings: .env if present, else .env.example. Exported to commands.
ENV_FILE := $(if $(wildcard .env),.env,.env.example)
include $(ENV_FILE)
export

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@awk 'BEGIN {FS = ":.*## "} /^[a-z-]+:.*## / {printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

.PHONY: generate
generate: ## Generate sqlc and protobuf code
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION) generate
	go run github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION) generate --template '$(BUF_TEMPLATE)'

.PHONY: lint
lint: ## Lint Go and protobuf
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION) run ./...
	go run github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION) lint

.PHONY: test
test: ## Unit and integration tests (integration tests need Docker)
	go test -race -count=1 ./...

.PHONY: test-short
test-short: ## Unit tests only, no Docker
	go test -race -count=1 -short ./...

.PHONY: up
up: ## Start Postgres, Redis, Kafka, Collector, Jaeger and Prometheus, then apply migrations
	docker compose up -d --wait
	go run ./cmd/migrate up

.PHONY: down
down: ## Stop the local dependencies and delete their data
	docker compose down -v

.PHONY: migrate
migrate: ## Apply migrations (migrate ARGS="status" for other commands)
	go run ./cmd/migrate $(or $(ARGS),up)

.PHONY: run-api
run-api: ## Run the API on HTTP_ADDR (default :8080)
	go run ./cmd/api

.PHONY: run-worker
run-worker: ## Run the event consumer and outbox relay
	go run ./cmd/worker

.PHONY: run-scheduler
run-scheduler: ## Run the scheduled jobs
	go run ./cmd/scheduler

# Delve, headless: attach with `dlv connect $(DLV_ADDR)` or the editor
# configs in .vscode and .run (docs/guides/debugging.md).
DLV_ADDR ?= 127.0.0.1:2345
DLV := go run github.com/go-delve/delve/cmd/dlv@$(DLV_VERSION)
DLV_FLAGS := --headless --listen=$(DLV_ADDR) --api-version=2 --accept-multiclient --continue

.PHONY: debug-api
debug-api: ## Run the API under Delve on DLV_ADDR (default 127.0.0.1:2345)
	$(DLV) debug ./cmd/api $(DLV_FLAGS)

.PHONY: debug-worker
debug-worker: ## Run the worker under Delve on DLV_ADDR
	$(DLV) debug ./cmd/worker $(DLV_FLAGS)

.PHONY: debug-scheduler
debug-scheduler: ## Run the scheduler under Delve on DLV_ADDR
	$(DLV) debug ./cmd/scheduler $(DLV_FLAGS)

.PHONY: debug-docker
debug-docker: ## Run CMD (api, worker or scheduler) under Delve in Docker, on 127.0.0.1:2345
	PWD=$(CURDIR) CMD=$(or $(CMD),api) DLV_VERSION=$(DLV_VERSION) docker compose --profile debug up debug

.PHONY: new
new: ## Generate code, e.g. make new ARGS="usecase payments.Refund" (docs/guides/generate-code.md)
	go run ./tools/hexgen $(or $(ARGS),-h)

.PHONY: e2e
e2e: ## End-to-end test of the built binaries (needs Docker)
	go test -race -count=1 -tags e2e ./test/e2e/...

print-%: ## (CI) print a Makefile variable, e.g. make -s print-BUF_VERSION
	@echo $($*)
