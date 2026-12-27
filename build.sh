#!/bin/bash
set -euo pipefail

# Baut nur das Image des Classes-Dienstes (services/classes). Push läuft in push.sh (Build und Push getrennt).
# Konfiguration über ENV (DIST → job.py → Worker): PUSH_REGISTRY, PUSH_NS, APP, TAG.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

IMAGE="${PUSH_REGISTRY:-ghcr.io}/${PUSH_NS:-kosmos-eu}/${APP:-opencloud_classes}"
TAG="${TAG:-$(date +%Y%m%d-%H%M)}"
BUILD_TIME="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

echo "=== Build: ${IMAGE}:${TAG} ==="

cd "$SCRIPT_DIR/services/classes"

BUILDER="podman build"
command -v buildah &>/dev/null && BUILDER="buildah bud"

$BUILDER --no-cache --network=host --security-opt label=disable \
    --build-arg "VERSION=${TAG}" --build-arg "BUILD_TIME=${BUILD_TIME}" \
    -t "${IMAGE}:${TAG}" .

echo "=== Built: ${IMAGE}:${TAG} ==="
