.PHONY: all build run clean portal test

# Default target
all: portal build

# Build the Go service
build:
	go build -o bin/classes ./cmd/classes

# Run the service
run: build
	./bin/classes server

# Build the Vue.js portal
portal:
	cd portal && npm install && npm run build

# Clean build artifacts
clean:
	rm -rf bin/
	rm -rf portal/dist/
	rm -rf portal/node_modules/

# Run tests
test:
	go test -v ./...

# Development: run with hot reload (requires air)
dev:
	air

# Development: run portal dev server
portal-dev:
	cd portal && npm run dev

# Format Go code
fmt:
	go fmt ./...

# Lint Go code
lint:
	golangci-lint run

# Initialize database
init-db:
	./bin/classes server &
	sleep 2
	kill %1

# Help
help:
	@echo "Available targets:"
	@echo "  all        - Build portal and service (default)"
	@echo "  build      - Build the Go service"
	@echo "  run        - Build and run the service"
	@echo "  portal     - Build the Vue.js portal"
	@echo "  clean      - Clean build artifacts"
	@echo "  test       - Run tests"
	@echo "  dev        - Run with hot reload"
	@echo "  portal-dev - Run portal dev server"
	@echo "  fmt        - Format Go code"
	@echo "  lint       - Lint Go code"
