# Builds one static binary per system. The ones for other systems are uploaded to remote machines when needed, so all of
# them belong into the same directory.
SHELL := /bin/bash
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
PREFIX ?= $(HOME)/.local
FLAGS := -trimpath -ldflags "-s -w -X main.version=$(VERSION)"
SYSTEMS := linux-amd64 linux-arm64 darwin-arm64 darwin-amd64

.PHONY: go build all check test install release $(SYSTEMS)

build: go
	. ./env.sh && CGO_ENABLED=0 go build $(FLAGS) -o dist/caio ./cmd/caio

all: build $(SYSTEMS)

go:
	@. ./env.sh; command -v go >/dev/null || (echo "Go 1.21 or newer is needed to build caio: https://go.dev/dl"; exit 1)

$(SYSTEMS): go
	. ./env.sh && CGO_ENABLED=0 GOOS=$(word 1,$(subst -, ,$@)) GOARCH=$(word 2,$(subst -, ,$@)) go build $(FLAGS) -o dist/caio-$@ ./cmd/caio

check:
	@test -z "$$(. ./env.sh && gofmt -l cmd internal)" || (echo "run gofmt"; exit 1)
	. ./env.sh && go vet ./...

test: build
	scripts/test.sh

install: all
	rm -rf dist/install && mkdir -p dist/install && cp dist/caio-*-* scripts/install.sh dist/install/
	dist/install/install.sh $(PREFIX)

release: all
	scripts/release.sh $(VERSION)
