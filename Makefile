.PHONY: build build-linux build-linux-arm build-darwin build-windows clean run mock demo test lint help

# Release-style flags: reproducible paths, no debug info
RELEASE_FLAGS := -trimpath -ldflags="-s -w"

# Default target
help:
	@echo "WaTUI - WhatsApp Terminal UI (Bridge Mode Only)"
	@echo ""
	@echo "Available targets:"
	@echo "  make build           Build for current platform"
	@echo "  make build-all       Build for Linux, macOS, and Windows"
	@echo "  make build-linux     Build for Linux (AMD64 and ARM64)"
	@echo "  make build-linux-arm Build TUI, bridge + mock bridge for Linux arm64/armv7, with SHA256SUMS"
	@echo "  make build-darwin    Build for macOS"
	@echo "  make build-windows   Build for Windows"
	@echo "  make run             Run the application (bridge mode)"
	@echo "  make mock            Start a mock bridge with demo chats on :8080 (no WhatsApp needed)"
	@echo "  make demo            Run WaTUI against a mock bridge on :8089 (stops it on exit)"
	@echo "  make test            Run tests"
	@echo "  make clean           Remove built binaries"
	@echo "  make lint            Run linter"
	@echo ""
	@echo "Setup:"
	@echo "  1. Start the bridge: cd ../whatsapp-mcp/whatsapp-bridge && go run main.go"
	@echo "  2. Run watui: make run"
	@echo ""
	@echo "Configuration:"
	@echo "  WATUI_BRIDGE_URL     Bridge URL (default: http://localhost:8080)"
	@echo ""

build:
	@echo "Building WaTUI for current platform (Bridge mode only)..."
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

# TUI and bridge for Linux ARM: arm64 (64-bit) and armv7 (32-bit, e.g. older Raspberry Pi)
build-linux-arm:
	@echo "Building TUI, bridge and mock bridge for Linux ARM..."
	@mkdir -p bin
	@for target in arm64 armv7; do \
		case $$target in arm64) goarch=arm64; goarm=;; armv7) goarch=arm; goarm=7;; esac; \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$goarch GOARM=$$goarm go build $(RELEASE_FLAGS) -o bin/watui-linux-$$target ./cmd/watui || exit 1; \
		(cd whatsapp-bridge && CGO_ENABLED=0 GOOS=linux GOARCH=$$goarch GOARM=$$goarm go build $(RELEASE_FLAGS) -o ../bin/watbridge-linux-$$target .) || exit 1; \
		CGO_ENABLED=0 GOOS=linux GOARCH=$$goarch GOARM=$$goarm go build $(RELEASE_FLAGS) -o bin/mock-bridge-linux-$$target ./cmd/mock-bridge || exit 1; \
		echo "  ✓ linux/$$target"; \
	done
	@cd bin && shasum -a 256 watui-linux-arm64 watui-linux-armv7 watbridge-linux-arm64 watbridge-linux-armv7 mock-bridge-linux-arm64 mock-bridge-linux-armv7 > SHA256SUMS-linux-arm.txt
	@echo "✓ Linux ARM builds in bin/ (checksums: bin/SHA256SUMS-linux-arm.txt)"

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
	@WATUI_BRIDGE_URL=http://localhost:8080 ./watui

mock:
	@go run ./cmd/mock-bridge

demo: build
	@CGO_ENABLED=0 go build -o bin/mock-bridge ./cmd/mock-bridge
	@./bin/mock-bridge -addr 127.0.0.1:8089 > /dev/null & pid=$$!; \
		sleep 0.5; WATUI_BRIDGE_URL=http://127.0.0.1:8089 ./watui; kill $$pid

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
