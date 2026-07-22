#!/bin/bash
set -euo pipefail

# ============================================================
# publish_app.sh - Web-Extension deployen
#
# Publiziert die gebaute Web-Extension auf den Server:
#   1. rsync nach web-extensions/{app}/
#   2. Volume-Mount in extensions.yml nachtragen
#   3. podman compose up -d opencloud (recreate)
#
# Usage:
#   ./publish_app.sh              # Build + remote deploy
#   ./publish_app.sh --no-build   # Nur deploy (bereits gebaut)
#   ./publish_app.sh --local      # Nur ins lokale kosmos-deploy kopieren
# ============================================================

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
. "$SCRIPT_DIR/DIST"

# Defaults (überschreibbar in DIST)
APP="${APP:?APP not set in DIST}"
HOST="${HOST:?HOST not set in DIST}"
DEPLOY_DIR="${DEPLOY_DIR:-deploy/$APP}"
BUILD_CMD="${BUILD_CMD:-pnpm build}"

REMOTE_BASE="/data/opencloud_podman"
APPS_PATH="/var/lib/opencloud/web/assets/apps"

DO_BUILD=1
LOCAL_ONLY=0
NUHOST_TARGET=""

while [ $# -gt 0 ]; do
    case "$1" in
        --no-build)   DO_BUILD=0; shift ;;
        --local|-l)   LOCAL_ONLY=1; shift ;;
        --nuhost)     NUHOST_TARGET="$2"; shift 2 ;;
        --help|-h)    echo "Usage: $0 [--no-build] [--local]"; exit 0 ;;
        *)            echo "Unknown: $1"; exit 1 ;;
    esac
done

echo "=== Publish: $APP ==="

# Build
if [ "$DO_BUILD" -eq 1 ]; then
    echo "[build] $BUILD_CMD"
    (cd "$SCRIPT_DIR" && eval "$BUILD_CMD")
fi

# Verify
if [ ! -f "$SCRIPT_DIR/$DEPLOY_DIR/manifest.json" ]; then
    echo "ERROR: $DEPLOY_DIR/manifest.json not found"
    exit 1
fi

# Local: kopiere ins kosmos-deploy Repo
if [ "$LOCAL_ONLY" -eq 1 ]; then
    KOSMOS=""
    for candidate in "$SCRIPT_DIR/../kosmos-cloud-deploy" "/data/source/gitapps/kosmos-cloud-deploy"; do
        [ -d "$candidate/compose/web-extensions" ] && KOSMOS="$candidate" && break
    done
    if [ -n "$KOSMOS" ]; then
        rm -rf "$KOSMOS/compose/web-extensions/$APP"
        cp -r "$SCRIPT_DIR/$DEPLOY_DIR" "$KOSMOS/compose/web-extensions/$APP"
        echo "[local] -> $KOSMOS/compose/web-extensions/$APP/"
    else
        echo "ERROR: kosmos-cloud-deploy not found"
        exit 1
    fi
    exit 0
fi

# nuhost6 deploy
if [ -n "$NUHOST_TARGET" ]; then
    echo "[nuhost] nu packages pull $NUHOST_TARGET $APP"
    ssh "root@$HOST" "nu packages pull $NUHOST_TARGET $APP && nu restart $NUHOST_TARGET"
    echo ""
    echo "=== $APP published (nuhost6) ==="
    exit 0
fi

# Remote deploy
echo "[sync] -> $HOST:$REMOTE_BASE/web-extensions/$APP/"
ssh "root@$HOST" "mkdir -p $REMOTE_BASE/web-extensions/$APP"
rsync -avz --delete "$SCRIPT_DIR/$DEPLOY_DIR/" "root@$HOST:$REMOTE_BASE/web-extensions/$APP/"

# Mount nachtragen (idempotent)
MOUNT="      - ./web-extensions/$APP:$APPS_PATH/$APP:ro"
echo "[config] extensions.yml"
ssh "root@$HOST" "
    if ! grep -q 'web-extensions/$APP:' '$REMOTE_BASE/web_extensions/extensions.yml'; then
        sed -i '/volumes:/a\\$MOUNT' '$REMOTE_BASE/web_extensions/extensions.yml'
        echo '  Mount added'
    else
        echo '  Mount exists'
    fi
"

# Activate
echo "[activate] podman compose up -d opencloud"
ssh "root@$HOST" "cd $REMOTE_BASE && podman compose up -d opencloud 2>&1 | tail -3"

echo ""
echo "=== $APP published ==="
