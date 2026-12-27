#!/bin/bash
set -euo pipefail

# Schiebt das von build.sh gebaute Image in die Registry.
# Konfiguration über ENV (DIST → job.py → Worker): PUSH_REGISTRY, PUSH_NS, APP, PUSH_USER, PUSH_TOKEN, TAG.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
[ -f "$SCRIPT_DIR/DIST" ] && . "$SCRIPT_DIR/DIST"

TAG="${TAG:?TAG required}"
REGISTRY="${PUSH_REGISTRY:-${push_registry:?PUSH_REGISTRY required}}"
REGISTRY_NS="${PUSH_NS:-${push_ns:?PUSH_NS required}}"
APP="${APP:-${app:-opencloud_classes}}"
PUSH_TOKEN="${PUSH_TOKEN:-${push_token:?PUSH_TOKEN required}}"
PUSH_USER="${PUSH_USER:-${push_user:-flash7777}}"

IMAGE="${REGISTRY}/${REGISTRY_NS}/${APP}"

PUSH_CMD="podman push"
LOGIN_CMD="podman login"
if ! command -v podman &>/dev/null; then
    PUSH_CMD="buildah push"
    LOGIN_CMD="buildah login"
fi

echo "[push] registry=${REGISTRY} user=${PUSH_USER} token_len=${#PUSH_TOKEN}"
printf '%s' "${PUSH_TOKEN}" | $LOGIN_CMD -u "${PUSH_USER}" --password-stdin "${REGISTRY}"

# Nur der Zeitstempel-Tag: Instanzen pinnen die Version, kein latest.
echo "=== Push ${IMAGE}:${TAG} ==="
$PUSH_CMD "${IMAGE}:${TAG}"
echo "=== Pushed ${IMAGE}:${TAG} ==="
