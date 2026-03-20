#!/bin/bash
#
# OpenCloud Classes - Build Script
#
# Usage:
#   ./build.sh              # Lokaler Build (Go + Extension)
#   ./build.sh docker       # Docker Images bauen
#   ./build.sh clean        # Aufräumen
#   ./build.sh test         # Tests ausführen

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DIST_FILE="${SCRIPT_DIR}/DIST"

# Services (loaded from DIST)
SERVICES=()

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m'

log_info()  { echo -e "${GREEN}[INFO]${NC} $1"; }
log_warn()  { echo -e "${YELLOW}[WARN]${NC} $1"; }
log_error() { echo -e "${RED}[ERROR]${NC} $1"; }
log_step()  { echo -e "\n${BLUE}=== $1 ===${NC}"; }

#=============================================================================
# Configuration Loading
#=============================================================================

load_config() {
    # Load DIST
    if [[ -f "${DIST_FILE}" ]]; then
        while IFS='=' read -r key value; do
            [[ "$key" =~ ^#.*$ ]] && continue
            [[ -z "$key" ]] && continue
            value=$(echo "$value" | sed 's/^["'\'']//' | sed 's/["'\'']$//')
            case "$key" in
                DOCKER_REGISTRY) DOCKER_REGISTRY="${value}" ;;
                DOCKER_NS) DOCKER_NAMESPACE="${value}" ;;
                IMAGE) IMAGE_NAME="${value}" ;;
                SERVICES) IFS=',' read -ra SERVICES <<< "${value}" ;;
            esac
        done < "${DIST_FILE}"
    fi

    # Version info
    GIT_HASH=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
    GIT_TAG=$(git describe --tags --exact-match 2>/dev/null || echo "")
    GIT_BRANCH=$(git rev-parse --abbrev-ref HEAD 2>/dev/null || echo "unknown")
    BUILD_TIME=$(date -u +"%Y-%m-%dT%H:%M:%SZ")

    if [[ -n "${GIT_TAG}" ]]; then
        VERSION="${GIT_TAG}"
    else
        VERSION="${GIT_BRANCH}-${GIT_HASH}"
    fi
}

#=============================================================================
# Build Functions
#=============================================================================

build_backend() {
    log_step "Building Go Backend (Alpine/musl)"
    cd "${SCRIPT_DIR}/services/classes"

    # Build binary in Alpine container (CGO enabled for sqlite3, musl-linked)
    podman run --rm -v "$(pwd)":/app:ro -w /app golang:1.23-alpine sh -c \
        "apk add --no-cache gcc musl-dev sqlite-dev >/dev/null 2>&1 && \
         CGO_ENABLED=1 go build -ldflags='-s -w -X main.Version=${VERSION} -X main.BuildTime=${BUILD_TIME}' \
         -o /tmp/classes ./cmd/classes && cat /tmp/classes" > classes
    chmod +x classes

    log_info "Backend build complete"
}

build_webapp() {
    local name="$1"
    log_step "Building Web App: ${name}"
    cd "${SCRIPT_DIR}/services/${name}"
    if [[ ! -d "node_modules" ]]; then
        log_info "Installing dependencies..."
        npm install
    fi
    npm run build
    log_info "${name} build complete"
}

build_webapps() {
    log_step "Building All Web Apps"
    build_webapp "web-class-deployer"
    build_webapp "web-quiz-opener"
    log_info "All web apps built"
}

build_portal() {
    log_step "Building Portal"
    cd "${SCRIPT_DIR}/services/classes/portal"
    if [[ ! -d "node_modules" ]]; then
        log_info "Installing dependencies..."
        npm install
    fi
    npm run build
    log_info "Portal build complete"
}

build_local() {
    log_step "Local Build"
    build_backend
    build_portal
    build_webapps
    log_info "All local builds complete"
}

#=============================================================================
# Docker Build Functions
#=============================================================================

build_docker_service() {
    local service="$1"
    local context_dir
    local IMAGE

    # "." means root directory, single image without suffix
    if [[ "${service}" == "." ]]; then
        context_dir="${SCRIPT_DIR}"
        IMAGE="${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}"
    else
        context_dir="${SCRIPT_DIR}/services/${service}"
        IMAGE="${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}-${service}"
    fi

    if [[ ! -f "${context_dir}/Dockerfile" ]]; then
        log_error "Dockerfile not found: ${context_dir}/Dockerfile"
        return 1
    fi

    log_step "Building Docker Image: ${service}"

    docker build \
        --build-arg BUILD_TIME="${BUILD_TIME}" \
        --build-arg VERSION="${VERSION}" \
        -t "${IMAGE}:${VERSION}" \
        -t "${IMAGE}:${GIT_HASH}" \
        -t "${IMAGE}:latest" \
        "${context_dir}"

    log_info "Image built: ${IMAGE}:${VERSION}"
}

build_docker() {
    log_step "Building Docker Images"
    load_config

    # Validate required config
    local missing=()
    [[ -z "${DOCKER_REGISTRY:-}" ]] && missing+=("DOCKER_REGISTRY")
    [[ -z "${DOCKER_NAMESPACE:-}" ]] && missing+=("DOCKER_NS")
    [[ -z "${IMAGE_NAME:-}" ]] && missing+=("IMAGE")
    [[ ${#SERVICES[@]} -eq 0 ]] && missing+=("SERVICES")

    if [[ ${#missing[@]} -gt 0 ]]; then
        log_error "Missing in DIST:"
        for m in "${missing[@]}"; do
            log_error "  - $m"
        done
        exit 1
    fi

    log_info "Version: ${VERSION}"
    log_info "Registry: ${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}"

    for service in "${SERVICES[@]}"; do
        build_docker_service "${service}"
    done

    log_info "All Docker images built"
}

#=============================================================================
# Test & Clean
#=============================================================================

run_tests() {
    log_step "Running Tests"
    cd "${SCRIPT_DIR}/services/classes"
    go test ./...
    log_info "Tests complete"
}

clean() {
    log_step "Cleaning Build Artifacts"
    cd "${SCRIPT_DIR}"

    rm -rf services/classes/bin/
    rm -rf services/classes/portal/dist/
    rm -rf services/web-class-deployer/dist/
    rm -rf services/web-quiz-opener/dist/

    cd services/classes && go clean 2>/dev/null || true

    log_info "Clean complete"
}

#=============================================================================
# Help
#=============================================================================

show_help() {
    cat << EOF
Usage: $(basename "$0") [command]

Commands:
  (default)     Lokaler Build (Backend + Web Apps)
  docker        Docker Images bauen
  test          Tests ausführen
  clean         Build-Artefakte löschen

  backend       Go Backend (classes service)
  webapps       Alle Web Apps
  deployer      web-class-deployer
  quiz-opener   web-quiz-opener
  portal        Portal UI

EOF
}

#=============================================================================
# Main
#=============================================================================

cd "${SCRIPT_DIR}"
load_config

case "${1:-}" in
    docker)
        build_docker
        ;;
    test)
        run_tests
        ;;
    clean)
        clean
        ;;
    backend)
        build_backend
        ;;
    webapps)
        build_webapps
        ;;
    deployer)
        build_webapp "web-class-deployer"
        ;;
    quiz-opener)
        build_webapp "web-quiz-opener"
        ;;
    portal)
        build_portal
        ;;
    -h|--help|help)
        show_help
        ;;
    "")
        build_local
        ;;
    *)
        log_error "Unknown command: $1"
        show_help
        exit 1
        ;;
esac
