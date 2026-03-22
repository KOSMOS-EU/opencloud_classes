#!/bin/bash
#
# OpenCloud Classes - Deploy Script
#
# Two deployment modes via CLI:
#   - devel (default): rsync + remote build
#   - prod:            local push + remote pull
#
# Usage:
#   ./deploy.sh              # Devel mode (sync + build + restart)
#   ./deploy.sh prod         # Production mode (push + pull + restart)
#   ./deploy.sh sync         # Only sync code
#   ./deploy.sh build        # Only build on remote
#   ./deploy.sh push         # Build and push images
#   ./deploy.sh pull         # Pull images on remote
#   ./deploy.sh restart      # Restart container
#   ./deploy.sh logs         # Show container logs
#   ./deploy.sh status       # Show container status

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
                HOST) HOST="${value}" ;;
                APP) APP="${value}" ;;
                DOCKER_REGISTRY) DOCKER_REGISTRY="${value}" ;;
                DOCKER_NS) DOCKER_NAMESPACE="${value}" ;;
                IMAGE) IMAGE_NAME="${value}" ;;
                SERVICES) IFS=',' read -ra SERVICES <<< "${value}" ;;
                DATAPATH) DATAPATH="${value}" ;;
                BINARY_TARGET) BINARY_TARGET="${value}" ;;
                APPS_VOLUME) APPS_VOLUME="${value}" ;;
                CONTAINER_NAME) CONTAINER_NAME="${value}" ;;
            esac
        done < "${DIST_FILE}"
    else
        log_error "DIST file not found: ${DIST_FILE}"
        exit 1
    fi

    # Validate required config
    local missing=()
    [[ -z "${HOST:-}" ]] && missing+=("HOST")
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

    # Derived values
    REMOTE_HOST="root@${HOST}"
    SERVICE_URL="https://${HOST}"

    # Remote paths (from DIST)
    REMOTE_BINARY="${DATAPATH}/${BINARY_TARGET}"

    # Local build outputs
    LOCAL_BINARY="${SCRIPT_DIR}/services/classes/classes"

    # Web apps (deployed to OpenCloud apps volume)
    WEBAPPS_DIR="${SCRIPT_DIR}/services"

    # Version info
    BUILD_TIME=$(date -u +"%Y-%m-%dT%H:%M:%SZ")
    VERSION=$(git rev-parse --short HEAD 2>/dev/null || echo "dev")
}

get_image_name() {
    local service="$1"
    if [[ "${service}" == "." ]]; then
        echo "${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}"
    else
        echo "${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}-${service}"
    fi
}

show_config() {
    log_info "Host: ${HOST}"
    log_info "Registry: ${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}"
}

#=============================================================================
# Devel Mode Functions (rsync + remote build)
#=============================================================================

sync_code() {
    log_step "Syncing Built Artifacts"

    # Copy backend binary
    log_info "Copying binary to ${REMOTE_HOST}:${REMOTE_BINARY}..."
    scp "${LOCAL_BINARY}" "${REMOTE_HOST}:${REMOTE_BINARY}"

    # Copy portal to data volume (mounted into container)
    log_info "Deploying portal to ${DATAPATH}/portal/..."
    ssh "${REMOTE_HOST}" "rm -rf ${DATAPATH}/portal && mkdir -p ${DATAPATH}/portal"
    scp -r "${SCRIPT_DIR}/services/classes/portal/dist" "${REMOTE_HOST}:${DATAPATH}/portal/"

    # Copy static files (quiz.js, quiz.css, *.quizx templates)
    log_info "Deploying static files to ${DATAPATH}/static/portal/..."
    ssh "${REMOTE_HOST}" "mkdir -p ${DATAPATH}/static/portal"
    scp -r "${SCRIPT_DIR}/services/classes/static/portal/"* "${REMOTE_HOST}:${DATAPATH}/static/portal/"

    # Copy web apps to OpenCloud apps volume (from DIST: APPS_VOLUME)
    # web-class-deployer -> classes (app name in OpenCloud)
    log_info "Deploying web-class-deployer to ${APPS_VOLUME}/classes/..."
    ssh "${REMOTE_HOST}" "rm -rf ${APPS_VOLUME}/classes/* && mkdir -p ${APPS_VOLUME}/classes"
    scp -r "${WEBAPPS_DIR}/web-class-deployer/dist/"* "${REMOTE_HOST}:${APPS_VOLUME}/classes/"

    # web-quiz-opener -> quiz-opener
    log_info "Deploying web-quiz-opener to ${APPS_VOLUME}/quiz-opener/..."
    ssh "${REMOTE_HOST}" "rm -rf ${APPS_VOLUME}/quiz-opener/* && mkdir -p ${APPS_VOLUME}/quiz-opener"
    scp -r "${WEBAPPS_DIR}/web-quiz-opener/dist/"* "${REMOTE_HOST}:${APPS_VOLUME}/quiz-opener/"

    log_info "Artifacts synced"
}

build_remote() {
    log_step "Remote Build (skipped - using pre-built artifacts)"
    log_info "Artifacts already built locally via build.sh"
}

deploy_devel() {
    log_step "Devel Deployment (copy artifacts + restart)"
    show_config
    sync_code
    restart_container
    show_result
}

#=============================================================================
# Production Mode Functions (push + pull)
#=============================================================================

push_images() {
    log_step "Pushing Images"
    "${SCRIPT_DIR}/push.sh" --tag "${DEPLOY_TAG:-${VERSION}}"
}

pull_images() {
    log_step "Pulling Images on Remote"
    local TAG="${DEPLOY_TAG:-${VERSION}}"

    for service in "${SERVICES[@]}"; do
        local IMAGE=$(get_image_name "${service}")
        log_info "Pulling ${IMAGE}:${TAG}"
        ssh "${REMOTE_HOST}" "podman pull ${IMAGE}:${TAG}"
    done

    log_info "Images pulled"
}

deploy_prod() {
    log_step "Production Deployment (push + pull)"
    show_config
    push_images
    pull_images
    restart_container
    show_result
}

#=============================================================================
# Common Functions
#=============================================================================

restart_container() {
    log_step "Restarting Container"

    # Pull latest image
    log_info "Pulling latest image..."
    ssh "${REMOTE_HOST}" "podman pull ${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}-classes:latest"

    # Stop and remove existing container
    log_info "Stopping existing container..."
    ssh "${REMOTE_HOST}" "podman stop ${CONTAINER_NAME} 2>/dev/null || true"
    ssh "${REMOTE_HOST}" "podman rm ${CONTAINER_NAME} 2>/dev/null || true"

    # Create env file on remote to avoid shell escaping issues
    log_info "Creating environment configuration..."
    ssh "${REMOTE_HOST}" "cat > /tmp/classes.env << 'ENVEOF'
CLASSES_GATEWAY_ADDR=opencloud:9142
CLASSES_PUBLIC_URL=https://classes.brandis.eu
CLASSES_PORTAL_JWT_SECRET=classes-portal-secret-key-change-me
CLASSES_ADMIN_TOKEN=classes-admin-secret-token
CLASSES_OIDC_ISSUER=https://${HOST}
CLASSES_OIDC_CLIENT_ID=classes
CLASSES_OIDC_REDIRECT_URL=https://classes.brandis.eu/portal/admin/callback
CLASSES_SESSION_SECRET=classes-admin-session-secret-32chars
CLASSES_ADMIN_GROUP=Classes
CLASSES_SCREENCAST_ENABLED=true
CLASSES_SCREENCAST_UDP_PORT_MIN=10000
CLASSES_SCREENCAST_UDP_PORT_MAX=20000
CLASSES_SCREENCAST_PUBLIC_IP=87.121.229.130
CLASSES_SCREENCAST_STUN_SERVERS=stun:stun.l.google.com:19302
CLASSES_SCREENCAST_TURN_SERVER=turn:classes.brandis.eu:3478
CLASSES_SCREENCAST_TURN_USER=classes
CLASSES_SCREENCAST_TURN_SECRET=cc4b06b28a90a1337b58d256f7de218b
ENVEOF"

    # Add secrets from opencloud config (avoids hardcoding)
    ssh "${REMOTE_HOST}" "grep machine_auth_api_key /data/config/opencloud.yaml | sed 's/machine_auth_api_key:/CLASSES_MACHINE_AUTH_KEY=/' | tr -d ' ' >> /tmp/classes.env"

    # Extract OIDC client secret for 'classes' client from opencloud.yaml
    ssh "${REMOTE_HOST}" "awk '/- id: classes/{found=1} found && /secret:/{print \"CLASSES_OIDC_CLIENT_SECRET=\"\$2; exit}' /data/config/opencloud.yaml >> /tmp/classes.env"

    # Start container with env-file
    # Mount local binary and portal for devel mode (overrides image files)
    log_info "Starting container..."
    ssh "${REMOTE_HOST}" "podman run -d \
        --name ${CONTAINER_NAME} \
        --network opencloud_full_opencloud-net \
        -v opencloud_full_classes-data:/app/data \
        -v ${DATAPATH}/${BINARY_TARGET}:/app/classes:ro \
        -v ${DATAPATH}/portal/dist:/app/portal/dist:ro \
        -v ${DATAPATH}/static:/app/static:ro \
        -p 9180:9180 -p 9181:9181 \
        -p 10000-20000:10000-20000/udp \
        --env-file /tmp/classes.env \
        --label traefik.enable=true \
        --label 'traefik.http.routers.classes.rule=Host(\`classes.brandis.eu\`)' \
        --label traefik.http.routers.classes.entrypoints=https \
        --label traefik.http.routers.classes.tls=true \
        --label traefik.http.routers.classes.tls.certresolver=http \
        --label traefik.http.services.classes.loadbalancer.server.port=9181 \
        --restart always \
        ${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}/${IMAGE_NAME}-classes:latest"

    # Clean up env file
    ssh "${REMOTE_HOST}" "rm -f /tmp/classes.env"

    sleep 3
    log_info "Recent logs:"
    ssh "${REMOTE_HOST}" "podman logs --tail 10 ${CONTAINER_NAME}"
}

show_logs() {
    ssh "${REMOTE_HOST}" "podman logs ${CONTAINER_NAME} --tail 50 -f"
}

show_status() {
    log_step "Container Status"
    ssh "${REMOTE_HOST}" "podman ps --filter name=${CONTAINER_NAME} --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'"

    echo ""
    log_info "Health check:"
    curl -s "${SERVICE_URL}/healthz" && echo ""

    echo ""
    log_info "Portal:"
    curl -s "${SERVICE_URL}/portal/" | head -1
}

show_result() {
    echo ""
    show_status

    log_step "Deployment Complete!"
    echo ""
    echo "URLs:"
    echo "  Portal:  ${SERVICE_URL}/portal/"
    echo "  Admin:   ${SERVICE_URL}/portal/admin/"
    echo "  Health:  ${SERVICE_URL}/healthz"
}

run_tests() {
    log_step "Running Tests"
    cd "${LOCAL_CLASSES_DIR}"
    go build ./...
    go test ./...
    log_info "Tests passed"
}

#=============================================================================
# Help
#=============================================================================

show_help() {
    cat << EOF
Usage: $(basename "$0") [command] [options]

Deployment Modes:
  (default)     Devel mode: sync + remote build + restart
  prod          Production mode: push + pull + restart

Commands:
  Devel Mode:
    sync        Only sync code to server
    build       Only build container on remote

  Production Mode:
    push        Build and push images to registry
    pull        Pull images on remote server

  Common:
    restart     Restart container
    logs        Show container logs
    status      Show container status
    test        Run tests locally

Options:
  --tag TAG     Image tag for push/pull

Configuration (from DIST):
  HOST:     ${HOST:-not set}
  REGISTRY: ${DOCKER_REGISTRY}/${DOCKER_NAMESPACE}

EOF
}

#=============================================================================
# Main
#=============================================================================

cd "${SCRIPT_DIR}"
load_config

# Parse options
while [[ "${1:-}" == --* ]]; do
    case "$1" in
        --tag)
            DEPLOY_TAG="$2"
            shift 2
            ;;
        *)
            break
            ;;
    esac
done

case "${1:-}" in
    # Devel mode commands
    sync)
        sync_code
        ;;
    build)
        build_remote
        ;;
    # Production mode commands
    push)
        push_images
        ;;
    pull)
        pull_images
        ;;
    prod|production)
        deploy_prod
        ;;
    # Common commands
    restart)
        restart_container
        ;;
    logs)
        show_logs
        ;;
    status)
        show_status
        ;;
    test)
        run_tests
        ;;
    -h|--help|help)
        show_help
        ;;
    ""|devel|dev)
        deploy_devel
        ;;
    *)
        log_error "Unknown command: $1"
        show_help
        exit 1
        ;;
esac
