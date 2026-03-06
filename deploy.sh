#!/bin/bash
#
# OpenCloud Classes - Deploy Script
# Deploys the classes service to cloud.brandis.eu
#
# Usage:
#   ./deploy.sh           # Full deploy (sync + build + restart)
#   ./deploy.sh sync      # Only sync code
#   ./deploy.sh build     # Only build container
#   ./deploy.sh restart   # Only restart container
#   ./deploy.sh logs      # Show container logs
#   ./deploy.sh status    # Show container status
#   ./deploy.sh test      # Run tests before deploy
#

set -e

# Configuration
REMOTE_HOST="root@cloud.brandis.eu"
LOCAL_DIR="$(cd "$(dirname "$0")" && pwd)"
LOCAL_CLASSES_DIR="${LOCAL_DIR}/services/classes"
REMOTE_CLASSES_DIR="/data/opencloud_classes/services/classes"
REMOTE_COMPOSE_DIR="/data/opencloud_full"
CONTAINER_NAME="opencloud-classes"
SERVICE_URL="https://classes.brandis.eu"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

log_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

log_warn() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

log_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

log_step() {
    echo -e "\n${BLUE}=== $1 ===${NC}"
}

# Run local tests
run_tests() {
    log_step "Running Tests"
    cd "${LOCAL_CLASSES_DIR}"

    log_info "Building Go backend..."
    go build ./...

    log_info "Running Go tests..."
    go test ./...

    log_info "Building Vue.js portal..."
    cd portal && npm run build

    log_info "All tests passed!"
}

# Sync code to remote server
sync_code() {
    log_step "Syncing Code"
    log_info "Syncing code to ${REMOTE_HOST}..."
    rsync -avz --delete \
        "${LOCAL_CLASSES_DIR}/" \
        "${REMOTE_HOST}:${REMOTE_CLASSES_DIR}/" \
        --exclude 'portal/node_modules' \
        --exclude 'portal/dist' \
        --exclude '*.db' \
        --exclude 'bin/'
    log_info "Code synced successfully"
}

# Build container on remote
build_container() {
    log_step "Building Container"
    log_info "Building container on ${REMOTE_HOST}..."
    ssh "${REMOTE_HOST}" "cd ${REMOTE_COMPOSE_DIR} && docker compose build classes"
    log_info "Container built successfully"
}

# Restart container on remote
restart_container() {
    log_step "Restarting Container"
    log_info "Restarting container on ${REMOTE_HOST}..."
    ssh "${REMOTE_HOST}" "cd ${REMOTE_COMPOSE_DIR} && docker compose up -d classes"
    log_info "Container restarted"

    # Wait and show logs
    sleep 3
    log_info "Recent logs:"
    ssh "${REMOTE_HOST}" "docker logs ${CONTAINER_NAME} --tail 10"
}

# Show container logs
show_logs() {
    ssh "${REMOTE_HOST}" "docker logs ${CONTAINER_NAME} --tail 50 -f"
}

# Show container status
show_status() {
    log_step "Container Status"
    ssh "${REMOTE_HOST}" "docker ps --filter name=${CONTAINER_NAME} --format 'table {{.Names}}\t{{.Status}}\t{{.Ports}}'"

    echo ""
    log_info "Health check:"
    curl -s "${SERVICE_URL}/healthz" && echo ""

    echo ""
    log_info "Portal check:"
    curl -s "${SERVICE_URL}/portal/" | head -1

    echo ""
    log_info "API check:"
    curl -s -X POST "${SERVICE_URL}/api/v1/classes/preview" \
        -H "Content-Type: application/json" \
        -d '{}' && echo ""
}

# Full deploy
full_deploy() {
    log_step "Starting Full Deployment"

    sync_code
    build_container
    restart_container

    echo ""
    show_status

    log_step "Deployment Complete!"
    echo ""
    echo "URLs:"
    echo "  Portal:       ${SERVICE_URL}/portal/"
    echo "  Admin:        ${SERVICE_URL}/portal/admin/"
    echo "  Health:       ${SERVICE_URL}/healthz"
    echo ""
    echo "Logs: ./deploy.sh logs"
}

# Show usage
show_usage() {
    echo "Usage: $0 [command]"
    echo ""
    echo "Commands:"
    echo "  deploy    Full deployment (sync + build + restart) [default]"
    echo "  sync      Only sync code to server"
    echo "  build     Only build container"
    echo "  restart   Only restart container"
    echo "  logs      Show container logs (follow)"
    echo "  status    Show container status and health"
    echo "  test      Run tests locally before deploy"
    echo ""
}

# Main
case "${1:-deploy}" in
    sync)
        sync_code
        ;;
    build)
        build_container
        ;;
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
    deploy|"")
        full_deploy
        ;;
    -h|--help|help)
        show_usage
        ;;
    *)
        log_error "Unknown command: $1"
        show_usage
        exit 1
        ;;
esac
