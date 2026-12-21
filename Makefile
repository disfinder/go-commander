# Makefile for go-commander.
# SPDX-License-Identifier: GPL-3.0-or-later
#
#   make               build gocmd for this machine
#   make linux-arm64   build gocmd for aarch64 GNU/Linux, into dist/
#   make help          list the other targets
#
# gocmd is pure Go. Every build here runs with cgo switched off, so it needs
# no C compiler and no cross toolchain, and the binary it gives does not
# depend on a C library. The one for Linux therefore runs on any aarch64
# Linux, whatever its distribution.
#
# This is a file for GNU make (on the BSDs: gmake).

GO     ?= go
BINARY := gocmd
PKG    := ./cmd/gocmd
DIST   := dist

# For the binaries in dist/: no paths of this machine in them, and no debug
# tables, which makes them smaller. A crash still says where it happened.
RELEASE_FLAGS ?= -trimpath -ldflags "-s -w"

# Windows wants its programs to end in .exe.
EXE := $(if $(filter windows,$(GOOS)),.exe)

export CGO_ENABLED := 0

.PHONY: build linux-arm64 linux-aarch64 cross test check smoke every-target clean help

build: ## build gocmd for this machine
	$(GO) build -o $(BINARY) $(PKG)

linux-arm64: ## build for aarch64 GNU/Linux: dist/gocmd-linux-arm64
	$(MAKE) cross GOOS=linux GOARCH=arm64

linux-aarch64: linux-arm64 ## the same: "arm64" is what Go calls aarch64

cross: ## build for any system: make cross GOOS=freebsd GOARCH=amd64
	@[ -n "$(GOOS)" ] && [ -n "$(GOARCH)" ] || { echo "usage: make cross GOOS=<system> GOARCH=<architecture>   (go tool dist list shows what there is)" >&2; exit 2; }
	mkdir -p $(DIST)
	GOOS=$(GOOS) GOARCH=$(GOARCH) $(GO) build $(RELEASE_FLAGS) -o $(DIST)/$(BINARY)-$(GOOS)-$(GOARCH)$(EXE) $(PKG)

test: ## run the tests
	$(GO) test ./...

check: ## formatting, go vet and the tests
	@unformatted=$$(gofmt -l .); [ -z "$$unformatted" ] || { echo "not formatted the way gofmt does it:"; echo "$$unformatted"; exit 1; }
	$(GO) vet ./...
	$(GO) test ./...
	FSOPS_FORGETFUL=1 $(GO) test ./internal/fsops

smoke: ## drive the real program in tmux and check screen and files
	sh scripts/smoke.sh

every-target: ## build for every system and architecture that Go has
	sh scripts/crossbuild.sh

clean: ## remove what the builds made
	rm -rf $(DIST) $(BINARY) $(BINARY).exe

help: ## list the targets
	@awk -F ':.*## ' '/^[a-z0-9-]+:.*## / { printf "  %-15s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)
