.PHONY: build build-linux build-darwin build-windows clean run test lint help

# Default target
help:
	@echo "WaTUI - WhatsApp Terminal UI"
	@echo ""
	@echo "Available targets:"
	@echo "  make build           Build for current platform"
	@echo "  make build-all       Build for Linux, macOS, and Windows"
	@echo "  make build-linux     Build for Linux (AMD64 and ARM64)"
	@echo "  make build-darwin    Build for macOS"
	@echo "  make build-windows   Build for Windows"
	@echo "  make run             Run the application"
	@echo "  make test            Run tests"
	@echo "  make clean           Remove built binaries"
	@echo "  make lint            Run linter"
	@echo ""

build:
	@echo "Building WaTUI for current platform..."
	@CGO_ENABLED=0 go build -o watui ./cmd/watui
	@echo "✓ Built: ./watui"

build-all: build-linux build-darwin build-windows
	@echo "✓ Built all platforms"

build-linux:
	@echo "Building for Linux..."
	@mkdir -p bin
	@GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o bin/watui-linux-amd64 ./cmd/watui
	@GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o bin/watui-linux-arm64 ./cmd/watui
	@echo "✓ Linux builds complete"

build-darwin:
	@echo "Building for macOS..."
	@mkdir -p bin
	@GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -o bin/watui-darwin-amd64 ./cmd/watui
	@GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -o bin/watui-darwin-arm64 ./cmd/watui
	@echo "✓ macOS builds complete"

build-windows:
	@echo "Building for Windows..."
	@mkdir -p bin
	@GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o bin/watui-windows-amd64.exe ./cmd/watui
	@echo "✓ Windows build complete"

run: build
	@./watui

test:
	@echo "Running tests..."
	@CGO_ENABLED=0 go test -v ./...

lint:
	@echo "Running linter..."
	@which golangci-lint > /dev/null || go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@golangci-lint run ./...

clean:
	@echo "Cleaning..."
	@rm -f watui
	@rm -rf bin/
	@go clean
	@echo "✓ Clean complete"

deps:
	@echo "Downloading dependencies..."
	@go mod download
	@go mod verify

fmt:
	@echo "Formatting code..."
	@go fmt ./...
	@echo "✓ Format complete"
