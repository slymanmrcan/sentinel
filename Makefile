.PHONY: all build run clean test telegram-test docker-build docker-up docker-down docker-logs fmt fmt-check vet lint vulncheck check

BINARY_NAME=bin/sentinel
GOLANGCI_LINT_VERSION=v2.16.0

all: check build

build:
	@echo "Building local Go binary..."
	@mkdir -p bin
	go build -o $(BINARY_NAME) ./cmd/api

run: build
	@echo "Running sentinel locally on port 8000..."
	./$(BINARY_NAME)

telegram-test:
	go run ./cmd/api telegram-test

clean:
	@echo "Cleaning up build artifacts..."
	rm -f $(BINARY_NAME)

test:
	@echo "Running Go tests..."
	go test ./...
	node --test tests/dashboard.test.cjs tests/deployment.test.cjs

fmt:
	@echo "Formatting Go code..."
	go fmt ./...

fmt-check:
	@files=$$(gofmt -l .) || exit 1; \
	if [ -n "$$files" ]; then echo "$$files"; echo "Run make fmt"; exit 1; fi

vet:
	@echo "Vetting Go code..."
	go vet ./...

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run --max-same-issues=0 --max-issues-per-linter=0 ./...

vulncheck:
	@echo "Running vulnerability check (govulncheck)..."
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

check: fmt-check test vet lint vulncheck
	@echo "All quality checks completed successfully!"

docker-build:
	@echo "Building Docker image..."
	docker compose build

docker-up:
	@echo "Starting sentinel in Docker..."
	docker compose up -d

docker-down:
	@echo "Stopping sentinel in Docker..."
	docker compose down

docker-logs:
	@echo "Showing docker logs..."
	docker compose logs -f
