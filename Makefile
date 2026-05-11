SHELL := /bin/sh

GO ?= go
APP_DIR := ./cmd
BIN_DIR := ./bin

.PHONY: all fmt test build run-api run-worker compose-up compose-down clean smoke-phase2 demo-data

all: test build

fmt:
	$(GO) fmt ./...

test:
	$(GO) test ./...

build:
	mkdir -p $(BIN_DIR)
	$(GO) build -o $(BIN_DIR)/api $(APP_DIR)/api
	$(GO) build -o $(BIN_DIR)/worker $(APP_DIR)/worker

run-api:
	$(GO) run ./cmd/api

run-worker:
	$(GO) run ./cmd/worker

compose-up:
	docker compose up --build

compose-down:
	docker compose down

smoke-phase2:
	sh scripts/smoke-phase2.sh

demo-data:
	sh scripts/demo-data.sh

clean:
	rm -rf $(BIN_DIR)
