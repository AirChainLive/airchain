# airchain CLI — Makefile
#
# Build / test / install targets for the airchain CLI. The
# binary is a single static Go program that ships under bin/airchain.

BIN_DIR    := bin
BIN_NAME   := airchain
BIN        := $(BIN_DIR)/$(BIN_NAME)

VERSION    ?= v0.1.1-dev
LDFLAGS    := -X main.version=$(VERSION)

PKG        := github.com/AirChainLive/airchain/cli/cmd/airchain

.PHONY: all build test cover install clean fmt vet help

all: build

## Build the airchain binary into bin/airchain.
build:
	@mkdir -p $(BIN_DIR)
	go build -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/airchain
	@echo "built $(BIN) ($(VERSION))"

## Run the test suite.
test:
	go test ./... -count=1

## Run tests with coverage and report total coverage.
cover:
	go test ./... -count=1 -coverprofile=coverage.out
	go tool cover -func=coverage.out | tail -1

## Install the airchain binary into $(go env GOBIN) (or $GOPATH/bin).
install:
	go install -ldflags "$(LDFLAGS)" $(PKG)

## go fmt + go vet the tree.
fmt:
	gofmt -w .

vet:
	go vet ./...

## Remove build artifacts.
clean:
	rm -rf $(BIN_DIR) coverage.out

## Print this help.
help:
	@grep -E '^##' $(MAKEFILE_LIST) | sed 's/^##//'
