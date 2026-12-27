#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
[ -f "$SCRIPT_DIR/DIST" ] && . "$SCRIPT_DIR/DIST"

OWNER="${PUSH_ORG:-KOSMOS-EU}"
PACKAGE="${PACKAGE_NAME:-classes-web}"
REPO="${REPO:-opencloud_classes}"
TAG="${TAG:-$(date +%Y%m%d-%H%M)}"
GIT_BASE="${GIT_BASE:-https://github.com/KOSMOS-EU}"
# PACKAGES_TOKEN for push (GitHub Releases needs contents:write), fallback to PUSH_TOKEN
TOKEN="${PACKAGES_TOKEN:-${PUSH_TOKEN:-${CODEBERG_TOKEN:-}}}"

# Token fallback
if [ -z "$TOKEN" ] && [ -f ~/.codeberg-token ]; then
    TOKEN="$(cat ~/.codeberg-token)"
fi
: "${TOKEN:?Set PUSH_TOKEN in DIST}"

# Build (skip if already built by worker)
if [ -z "${SKIP_BUILD:-}" ]; then
    bash "$SCRIPT_DIR/build_web.sh"
fi

# ZIP (build_web.sh erzeugt dist/ mit allen Apps)
TMPZIP="/tmp/${PACKAGE}-${TAG}.zip"
rm -f "$TMPZIP"
(cd "$SCRIPT_DIR/${DIST_DIR:-dist}" && zip -r "$TMPZIP" .)
echo "[zip] $(du -h "$TMPZIP" | cut -f1)"

# Push — Ziel aus GIT_BASE (github.com → GitHub Releases, sonst Generic Packages)
case "$GIT_BASE" in
    *github.com*)
        # Create release (pkg- Prefix erwartet deploy_zip.sh / nu.packages)
        RELEASE=$(curl -sf -X POST "https://api.github.com/repos/${OWNER}/${REPO}/releases" \
            -H "Authorization: token ${TOKEN}" \
            -H "Content-Type: application/json" \
            -d "{\"tag_name\":\"pkg-${TAG}\",\"name\":\"${PACKAGE} ${TAG}\",\"draft\":false}" 2>/dev/null)
        RELEASE_ID=$(echo "$RELEASE" | python3 -c "import sys,json; print(json.load(sys.stdin)['id'])")
        curl -sf -X POST "https://uploads.github.com/repos/${OWNER}/${REPO}/releases/${RELEASE_ID}/assets?name=${PACKAGE}.zip" \
            -H "Authorization: token ${TOKEN}" \
            -H "Content-Type: application/zip" \
            --data-binary "@${TMPZIP}"
        echo "=== Pushed: ${PACKAGE}:${TAG} (GitHub Release pkg-${TAG}) ==="
        ;;
    *)
        REGISTRY_HOST="${GIT_BASE#https://}"
        REGISTRY_HOST="${REGISTRY_HOST%%/*}"
        UPLOAD_URL="https://${REGISTRY_HOST}/api/packages/${OWNER}/generic/${PACKAGE}/${TAG}/${PACKAGE}.zip"
        echo "[push] $UPLOAD_URL"
        curl -sf -X PUT "$UPLOAD_URL" \
            -H "Authorization: token ${TOKEN}" \
            --upload-file "$TMPZIP"
        # Also push as latest
        LATEST_URL="https://${REGISTRY_HOST}/api/packages/${OWNER}/generic/${PACKAGE}/latest/${PACKAGE}.zip"
        curl -sf -X DELETE "$LATEST_URL" -H "Authorization: token ${TOKEN}" -o /dev/null 2>/dev/null || true
        curl -sf -X PUT "$LATEST_URL" -H "Authorization: token ${TOKEN}" --upload-file "$TMPZIP"
        echo "=== Pushed: ${PACKAGE}:${TAG} ==="
        ;;
esac
