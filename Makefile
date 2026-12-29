# SpeedVPN Tunnel Panel — build & release helpers
# Requires GNU make + Go 1.22+ (only the Go standard library is used).

BINARY      := speedvpntunell
PKG         := speedvpntunell
VERSION     ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//' || echo 0.1.1)
COMMIT      ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo unknown)
BUILD_TIME  ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
DIST_DIR    := dist
LDFLAGS     := -s -w \
	-X $(PKG)/internal/version.Version=$(VERSION) \
	-X $(PKG)/internal/version.Commit=$(COMMIT) \
	-X $(PKG)/internal/version.BuildTime=$(BUILD_TIME)

.PHONY: all build test vet fmt fmt-check clean run linux-amd64 linux-arm64 release checksums tidy

all: build

## build: compile for the current OS/arch
build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/$(BINARY)

## run: run the panel locally with an isolated data dir (dry-run, for UI testing)
run: build
	./$(BINARY) serve --data-dir ./data --dry-run

## test: run all unit tests
test:
	go test ./...

## vet: run go vet
vet:
	go vet ./...

## fmt: format Go sources
fmt:
	gofmt -w .

## fmt-check: fail if sources are not gofmt-clean
fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

## tidy: keep go.mod/go.sum tidy (no third-party modules expected)
tidy:
	go mod tidy

## linux-amd64: static Linux x86_64 binary
linux-amd64:
	@mkdir -p $(DIST_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY)-linux-amd64 ./cmd/$(BINARY)

## linux-arm64: static Linux ARM64 binary
linux-arm64:
	@mkdir -p $(DIST_DIR)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST_DIR)/$(BINARY)-linux-arm64 ./cmd/$(BINARY)

## checksums: write SHA256SUMS for release assets
checksums: linux-amd64 linux-arm64
	@cd $(DIST_DIR) && sha256sum $(BINARY)-linux-amd64 $(BINARY)-linux-arm64 > SHA256SUMS && cat SHA256SUMS

## release: build both Linux binaries and their checksums
release: checksums

## clean: remove build outputs
clean:
	rm -rf $(DIST_DIR) $(BINARY) $(BINARY).exe data
