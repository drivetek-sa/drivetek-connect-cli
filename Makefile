.PHONY: all build clean install docs docker-build test

BINARY_NAME=drivetek-connect
OUTPUT_DIR=bin

# The Drivetek version (X.Y), set from the dtc-cli-X.Y tag by the release workflow.
VERSION ?= dev
# The fosrl/cli release this branch is rebased on; set it when taking an upstream release.
UPSTREAM_VERSION := $(shell cat UPSTREAM_VERSION)
NEWT_VERSION := $(shell go list -m -f '{{.Version}}' github.com/fosrl/newt | sed 's/^v//')
OLM_VERSION := $(shell go list -m -f '{{.Version}}' github.com/fosrl/olm | sed 's/^v//')
VERSION_PKG = github.com/t1nk333r/drivetek-connect-cli/internal/version
LDFLAGS = -s -w -X $(VERSION_PKG).Number=$(VERSION) -X $(VERSION_PKG).Upstream=$(UPSTREAM_VERSION) -X $(VERSION_PKG).NewtVersionOverride=$(NEWT_VERSION) -X $(VERSION_PKG).OlmVersionOverride=$(OLM_VERSION)

all: clean build

build:
	@echo "Building $(BINARY_NAME)..."
	@mkdir -p $(OUTPUT_DIR)
	@go build -ldflags "$(LDFLAGS)" -o $(OUTPUT_DIR)/$(BINARY_NAME) .
	@echo "Build complete: $(OUTPUT_DIR)/$(BINARY_NAME)"

clean:
	@echo "Cleaning..."
	@rm -rf $(OUTPUT_DIR)
	@echo "Clean complete"

test:
	go test ./...

install: build
	@echo "Installing $(BINARY_NAME)..."
	@go install -ldflags "$(LDFLAGS)" .

docs:
	@echo "Generating markdown documentation (linux)..."
ifeq ($(shell go env GOOS),linux)
	@go run tools/gendocs/main.go -dir docs
else
	@docker run --rm -v "$(CURDIR):/src" -w /src golang:1.26-bookworm \
		go run tools/gendocs/main.go -dir docs
endif
	@echo "Documentation generated in docs/"

# Builds the image locally; nothing publishes it.
docker-build:
	docker build --build-arg VERSION=$(VERSION) -t ghcr.io/drivetek-sa/drivetek-connect-cli:latest .

.PHONY: go-build-release \
        go-build-release-linux-arm64 go-build-release-linux-arm32-v7 \
        go-build-release-linux-arm32-v6 go-build-release-linux-amd64 \
        go-build-release-linux-riscv64 go-build-release-darwin-arm64 \
        go-build-release-darwin-amd64 go-build-release-windows-amd64

# Release binaries, named as the release assets: bin/drivetek-connect_<os>_<arch>[.exe].
go-build-release: \
    go-build-release-linux-arm64 \
    go-build-release-linux-arm32-v7 \
    go-build-release-linux-arm32-v6 \
    go-build-release-linux-amd64 \
    go-build-release-linux-riscv64 \
    go-build-release-darwin-arm64 \
    go-build-release-darwin-amd64 \
    go-build-release-windows-amd64

go-build-release-linux-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o bin/drivetek-connect_linux_arm64

go-build-release-linux-arm32-v7:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -ldflags "$(LDFLAGS)" -o bin/drivetek-connect_linux_arm32

go-build-release-linux-arm32-v6:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=6 go build -ldflags "$(LDFLAGS)" -o bin/drivetek-connect_linux_arm32v6

go-build-release-linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/drivetek-connect_linux_amd64

go-build-release-linux-riscv64:
	CGO_ENABLED=0 GOOS=linux GOARCH=riscv64 go build -ldflags "$(LDFLAGS)" -o bin/drivetek-connect_linux_riscv64

go-build-release-darwin-arm64:
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o bin/drivetek-connect_darwin_arm64

go-build-release-darwin-amd64:
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/drivetek-connect_darwin_amd64

go-build-release-windows-amd64:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/drivetek-connect_windows_amd64.exe
