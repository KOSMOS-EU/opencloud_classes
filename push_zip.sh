#!/bin/bash
set -euo pipefail

# Build classes web extension and push as ZIP to Codeberg Generic Packages.
#
# Baut web-class-deployer und packt das Ergebnis als ZIP.
# Das ZIP enthält die fertige Web-Extension (manifest.json + js/).
#
# Usage:
#   ./push_zip.sh                    # auto-tag with timestamp
#   TAG=1.0.0 ./push_zip.sh         # explicit tag
#
# Requires: CODEBERG_TOKEN env var (or in ~/.codeberg-token)

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
WEB_DIR="$SCRIPT_DIR/services/web-class-deployer"

APP="classes"
REGISTRY="codeberg.org"
OWNER="kosmos-eu"
PACKAGE="${APP}-web"
TAG="${TAG:-$(date +%Y%m%d-%H%M)}"

# Token
if [ -z "${CODEBERG_TOKEN:-}" ] && [ -f ~/.codeberg-token ]; then
    CODEBERG_TOKEN="$(cat ~/.codeberg-token)"
fi
: "${CODEBERG_TOKEN:?Set CODEBERG_TOKEN or create ~/.codeberg-token}"

echo "=== Build & Push: ${PACKAGE}:${TAG} ==="

# Build
. "$WEB_DIR/DIST"
echo "[build] $BUILD_CMD"
(cd "$WEB_DIR" && eval "$BUILD_CMD")

# Verify
if [ ! -f "$WEB_DIR/$DEPLOY_DIR/manifest.json" ]; then
    echo "ERROR: $WEB_DIR/$DEPLOY_DIR/manifest.json not found"
    exit 1
fi

# Create ZIP
TMPZIP="$(mktemp -t "${PACKAGE}-XXXXXX.zip")"
trap 'rm -f "$TMPZIP"' EXIT
(cd "$WEB_DIR/$DEPLOY_DIR" && zip -qr "$TMPZIP" .)
ZIP_SIZE="$(du -h "$TMPZIP" | cut -f1)"
echo "[zip] $ZIP_SIZE"

# Push to Codeberg Generic Packages
UPLOAD_URL="https://${REGISTRY}/api/packages/${OWNER}/generic/${PACKAGE}/${TAG}/${PACKAGE}.zip"
echo "[push] $UPLOAD_URL"
curl -sf -X PUT "$UPLOAD_URL" \
    -H "Authorization: token ${CODEBERG_TOKEN}" \
    --upload-file "$TMPZIP"

echo ""
echo "=== Pushed: ${PACKAGE}:${TAG} ==="
echo ""
echo "Deploy with:"
echo "  ./deploy_zip.sh --tag ${TAG}"
