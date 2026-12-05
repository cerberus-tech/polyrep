BINARY  := polyrep
PKG     := github.com/cerberus-tech/polyrep
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X $(PKG)/internal/cli.Version=$(VERSION)

.PHONY: all build install test cover lint file-length vuln fmt vet check hooks demo clean

all: lint test build

build:
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/polyrep

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/polyrep

test:
	go test -race -cover ./...

cover:
	go test -race -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | tail -1

lint: vet file-length
	golangci-lint run ./...

file-length:
	./scripts/check-file-length.sh

vuln:
	@command -v govulncheck >/dev/null 2>&1 || go install golang.org/x/vuln/cmd/govulncheck@latest
	govulncheck ./...

vet:
	go vet ./...

fmt:
	gofmt -s -w .

# Full local gate (same spirit as CI + pre-push).
check: fmt lint vuln test

# Point this clone at the versioned hooks in .githooks/.
hooks:
	git config core.hooksPath .githooks
	@chmod +x .githooks/pre-commit .githooks/commit-msg .githooks/pre-push
	@echo "hooksPath=.githooks (pre-commit: staged Go lint, commit-msg: conventional commits, pre-push: lint + vuln + race tests)"

demo: build
	cd examples/workspace && ../../bin/$(BINARY) graph && ../../bin/$(BINARY) run build && ../../bin/$(BINARY) run build

clean:
	rm -rf bin coverage.out examples/workspace/.polyrep
