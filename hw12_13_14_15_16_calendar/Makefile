.DEFAULT_GOAL := build

BIN := "./bin/calendar"
BIN_SCHEDULER := "./bin/calendar_scheduler"
BIN_SENDER := "./bin/calendar_sender"
DOCKER_IMG := calendar:develop

GIT_HASH := $(shell git log --format="%h" -n 1)
LDFLAGS := -X main.release="develop" -X main.buildDate=$(shell date -u +%Y-%m-%dT%H:%M:%S) -X main.gitHash=$(GIT_HASH)

GOLANGCI_LINT_VERSION ?= v2.16.0

#Postrges
POSTGRES_USER ?= postgres
POSTGRES_PASSWORD ?= password
POSTGRES_DB ?= backend
POSTGRES_PORT ?= 5435
POSTGRES_CONTAINER := calendar-postgres

#GOOSE
GOOSE_DRIVER ?= postgres
GOOSE_DBSTRING ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(POSTGRES_PORT)/$(POSTGRES_DB)
GOOSE_MIGRATION_DIR ?= ./migrations

#TEST
TEST_DB ?= backend_test
TEST_DBSTRING ?= postgres://$(POSTGRES_USER):$(POSTGRES_PASSWORD)@localhost:$(POSTGRES_PORT)/$(TEST_DB)

#Rabbit
RABBIT_USER ?= guest
RABBIT_PASSWORD ?= guest
RABBIT_PORT ?= 5672
RABBIT_PORT_UI ?= 15672
RABBIT_CONTAINER := rabbitmq-calendar

#TEST RABBIT
TEST_RABBITMQ_DSN ?= amqp://$(RABBIT_USER):$(RABBIT_PASSWORD)@localhost:5673/

#COMPOSE
COMPOSE_FILE ?= ./docker-compose.yml
COMPOSE_TEST_FILE ?= ./docker-compose.test.yml

COMPOSER ?= docker compose -f $(COMPOSE_FILE)
COMPOSER_TEST ?= docker compose -f $(COMPOSE_FILE) -f $(COMPOSE_TEST_FILE) --profile integration-tests

COMPOSE_TEST_SERVICES ?= calendar-postgres calendar-rabbitmq \
	calendar-api calendar-scheduler calendar-sender

run-postgres:
	docker run -d --name $(POSTGRES_CONTAINER) \
	-e POSTGRES_USER=$(POSTGRES_USER) \
	-e POSTGRES_PASSWORD=$(POSTGRES_PASSWORD) \
	-e POSTGRES_DB=$(POSTGRES_DB) \
	-p $(POSTGRES_PORT):5432 \
	-v postgres-data:/var/lib/postgresql \
	postgres:latest

run-rabbit:
	docker run -d --name $(RABBIT_CONTAINER) \
	-p $(RABBIT_PORT):5672 \
	-p $(RABBIT_PORT_UI):15672 \
	-e RABBITMQ_DEFAULT_USER=$(RABBIT_USER) \
	-e RABBITMQ_DEFAULT_PASS=$(RABBIT_PASSWORD) \
	rabbitmq:management

build:
	go build -v -o $(BIN) -ldflags "$(LDFLAGS)" ./cmd/calendar
	go build -v -o $(BIN_SCHEDULER) -ldflags "$(LDFLAGS)" ./cmd/scheduler
	go build -v -o $(BIN_SENDER) -ldflags "$(LDFLAGS)" ./cmd/sender

run: build
	$(BIN) -config ./configs/config.toml

build-img:
	docker build \
		--build-arg=LDFLAGS="$(LDFLAGS)" \
		-t $(DOCKER_IMG) \
		-f build/Dockerfile .

run-img: build-img
	docker run $(DOCKER_IMG)

version: build
	$(BIN) version

test:
	go test -race ./internal/...

install-lint-deps:
# установка бинарника как в оф доках, для работы с go 1.27
	@curl -sSfL https://golangci-lint.run/install.sh | sh -s -- -b "$$(go env GOPATH)/bin" $(GOLANGCI_LINT_VERSION)
# 	go install github.com/golangci/golangci-lint/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

lint: 
	@command -v golangci-lint >/dev/null 2>&1 || $(MAKE) install-lint-deps
	golangci-lint run ./...

migrate-up:
	GOOSE_DRIVER=$(GOOSE_DRIVER) \
	GOOSE_DBSTRING=$(GOOSE_DBSTRING) \
	GOOSE_MIGRATION_DIR=$(GOOSE_MIGRATION_DIR) \
		goose up

	GOOSE_DRIVER=$(GOOSE_DRIVER) \
	GOOSE_DBSTRING=$(GOOSE_DBSTRING) \
		goose -dir ./seeds -no-versioning up

migrate-down:
	GOOSE_DRIVER=$(GOOSE_DRIVER) GOOSE_DBSTRING=$(GOOSE_DBSTRING) GOOSE_MIGRATION_DIR=$(GOOSE_MIGRATION_DIR) goose down

test-rabbit-postgres:
	$(COMPOSER) down --remove-orphans calendar-postgres calendar-rabbitmq
	$(COMPOSER) up -d --wait calendar-postgres calendar-rabbitmq

	# проверка наличия бд
	@if docker exec $(POSTGRES_CONTAINER) psql -U $(POSTGRES_USER) -d postgres -tc "SELECT 1 FROM pg_database WHERE datname='$(TEST_DB)'" | grep -q 1; then \
		echo "test db exists"; \
		GOOSE_DRIVER=$(GOOSE_DRIVER) GOOSE_DBSTRING=$(TEST_DBSTRING) GOOSE_MIGRATION_DIR=$(GOOSE_MIGRATION_DIR) goose reset; \
	else \
   		docker exec $(POSTGRES_CONTAINER) psql -U $(POSTGRES_USER) -d postgres -c 'create database $(TEST_DB)'; \
	fi

	GOOSE_DRIVER=$(GOOSE_DRIVER) GOOSE_DBSTRING=$(TEST_DBSTRING) GOOSE_MIGRATION_DIR=$(GOOSE_MIGRATION_DIR) goose up

	GOOSE_DRIVER=$(GOOSE_DRIVER) GOOSE_DBSTRING=$(TEST_DBSTRING) goose -dir ./seeds -no-versioning up

	TEST_CALENDAR_DSN=$(TEST_DBSTRING) TEST_RABBITMQ_DSN=$(TEST_RABBITMQ_DSN) go test -race -count=1 ./internal/...

	$(COMPOSER) down --remove-orphans calendar-postgres calendar-rabbitmq
	
generate:
	go generate ./...

up:
	$(COMPOSER) up -d --build --wait

down:
	$(COMPOSER) down --remove-orphans

integration-tests:
	$(COMPOSER_TEST) up -d --build --wait $(COMPOSE_TEST_SERVICES) || { \
		$(COMPOSER_TEST) down --remove-orphans $(COMPOSE_TEST_SERVICES); exit 1; \
	}
	$(COMPOSER_TEST) run --rm --build calendar-integration-tests; status=$$?; \
	$(COMPOSER_TEST) down --remove-orphans $(COMPOSE_TEST_SERVICES); \
	exit $$status

.PHONY: run-postgres run-rabbit build run build-img run-img version test \
	install-lint-deps lint migrate-up migrate-down test-rabbit-postgres \
	generate up down integration-tests
