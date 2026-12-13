BINARY  := psatui
BINDIR  ?= $(HOME)/.local/bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build install uninstall check test vuln snapshot clean

## build: build ./psatui for this machine
build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/psatui

## install: build and install to $(BINDIR) (default ~/.local/bin)
install:
	mkdir -p "$(BINDIR)"
	go build -trimpath -ldflags "$(LDFLAGS)" -o "$(BINDIR)/$(BINARY)" ./cmd/psatui
	@echo "Installed $(BINDIR)/$(BINARY) ($(VERSION))"

## uninstall: remove $(BINDIR)/psatui
uninstall:
	rm -f "$(BINDIR)/$(BINARY)"

## check: gofmt, vet, and tests (run before reporting done)
check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "gofmt needed"; exit 1; }
	go vet ./...
	go test ./...

## test: run tests
test:
	go test ./...

## vuln: govulncheck (run before push)
vuln:
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

## snapshot: local GoReleaser build into dist/
snapshot:
	go run github.com/goreleaser/goreleaser/v2@latest release --snapshot --clean

## clean: remove build output
clean:
	rm -rf $(BINARY) dist
