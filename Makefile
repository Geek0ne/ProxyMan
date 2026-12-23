.PHONY: all build clean test install uninstall fmt lint version build-linux build-linux-arm64 release help

APP_NAME := ProxyMan
VERSION := 1.2.0
BUILD_TIME := $(shell date -u '+%Y-%m-%d_%H:%M:%S')
GO_VERSION := $(shell go version | cut -d " " -f 3)

LDFLAGS := -ldflags "-s -w -X github.com/Geek0ne/ProxyMan/internal/cmd.version=$(VERSION) -X github.com/Geek0ne/ProxyMan/internal/cmd.buildTime=$(BUILD_TIME)"

all: build

build:
	@echo "Building $(APP_NAME)..."
	go build $(LDFLAGS) -o $(APP_NAME) .
	@echo "Build complete: $(APP_NAME)"

clean:
	@echo "Cleaning..."
	rm -f $(APP_NAME) $(APP_NAME)-linux-amd64 $(APP_NAME)-linux-arm64
	rm -rf dist/
	@echo "Clean complete"

test:
	@echo "Running tests..."
	go test -race -v ./...
	@echo "Tests complete"

install: build
	@echo "Installing $(APP_NAME) to /usr/local/bin..."
	sudo cp $(APP_NAME) /usr/local/bin/
	@echo "Install complete"

uninstall:
	@echo "Uninstalling $(APP_NAME)..."
	sudo rm -f /usr/local/bin/$(APP_NAME)
	@echo "Uninstall complete"

fmt:
	@echo "Formatting code..."
	gofmt -w .
	@echo "Format complete"

lint:
	@echo "Running go vet..."
	go vet ./...
	@echo "Lint complete"

version:
	@echo "$(APP_NAME) $(VERSION)"
	@echo "Build time: $(BUILD_TIME)"
	@echo "Go version: $(GO_VERSION)"

build-linux:
	@echo "Building for Linux amd64..."
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(LDFLAGS) -o $(APP_NAME)-linux-amd64 .
	@echo "Build complete: $(APP_NAME)-linux-amd64"

build-linux-arm64:
	@echo "Building for Linux arm64..."
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build $(LDFLAGS) -o $(APP_NAME)-linux-arm64 .
	@echo "Build complete: $(APP_NAME)-linux-arm64"

release: clean build-linux build-linux-arm64
	@echo "Creating release archives..."
	mkdir -p dist
	tar -czf dist/$(APP_NAME)-$(VERSION)-linux-amd64.tar.gz $(APP_NAME)-linux-amd64 README.md LICENSE
	tar -czf dist/$(APP_NAME)-$(VERSION)-linux-arm64.tar.gz $(APP_NAME)-linux-arm64 README.md LICENSE
	(cd dist && sha256sum *.tar.gz > checksums.txt)
	@echo "Release archives created in dist/"

help:
	@echo "Available commands:"
	@echo "  make build             - Build the application"
	@echo "  make clean             - Clean build artifacts"
	@echo "  make test              - Run tests"
	@echo "  make install           - Install to /usr/local/bin"
	@echo "  make uninstall         - Uninstall from /usr/local/bin"
	@echo "  make fmt               - Format code"
	@echo "  make lint              - Run go vet"
	@echo "  make version           - Show version info"
	@echo "  make build-linux       - Cross-compile for Linux amd64"
	@echo "  make build-linux-arm64 - Cross-compile for Linux arm64"
	@echo "  make release           - Create release archives and checksums"
	@echo "  make help              - Show this help"
