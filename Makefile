# OpenCloud Classes - Development & Deployment
#
# Usage:
#   make build      - Build locally
#   make deploy     - Sync and deploy to production
#   make logs       - Show service logs
#   make test-api   - Quick API health check

REMOTE_HOST = root@cloud.brandis.eu
REMOTE_PATH = /data/opencloud_classes
COMPOSE_DIR = /data/opencloud_full

.PHONY: build build-backend build-extension deploy sync restart logs test-api

# Local builds
build: build-backend build-extension

build-backend:
	cd services/classes && go build ./...

build-extension:
	cd services/web-extension && npm run build

# Deploy to production
deploy: build sync restart
	@echo "Deployed successfully. Check logs with: make logs"

sync:
	rsync -avz --delete services/classes/ $(REMOTE_HOST):$(REMOTE_PATH)/services/classes/
	rsync -avz --delete services/web-extension/ $(REMOTE_HOST):$(REMOTE_PATH)/services/web-extension/

BUILD_TIME := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
VERSION := $(shell git rev-parse --short HEAD 2>/dev/null || echo "dev")

restart:
	ssh $(REMOTE_HOST) "cd $(COMPOSE_DIR) && \
		docker compose build --no-cache \
			--build-arg BUILD_TIME=$(BUILD_TIME) \
			--build-arg VERSION=$(VERSION) \
			classes classes-extension-init && \
		docker compose up -d classes && \
		docker compose restart opencloud"

# Monitoring
logs:
	ssh $(REMOTE_HOST) "docker logs -f opencloud-classes"

logs-tail:
	ssh $(REMOTE_HOST) "docker logs --tail 50 opencloud-classes"

# Testing
test-api:
	@echo "Health check:"
	@curl -s https://classes.brandis.eu/healthz || echo "Service not responding"
	@echo "\nAPI check (expects 400 without body):"
	@curl -s -o /dev/null -w "%{http_code}" -X POST https://classes.brandis.eu/api/v1/classes/preview

# Development helpers
dev-backend:
	cd services/classes && go run ./cmd/classes server

clean:
	cd services/classes && go clean
	cd services/web-extension && rm -rf dist node_modules/.cache
