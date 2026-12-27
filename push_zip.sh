#!/bin/bash
set -euo pipefail

# Packt je Web-App ein ZIP und legt es als GitHub Release (pkg-<TAG>-<app>) oder Generic Package ab.
# Ein Paket je App: nu.packages entpackt jedes Paket in sein eigenes Verzeichnis unter web-extensions/.
#   services/web-class-deployer -> classes-web      (Verzeichnis web-extensions/classes)
#   services/web-quiz-opener    -> quiz-opener-web  (Verzeichnis web-extensions/quiz-opener)

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
[ -f "$SCRIPT_DIR/DIST" ] && . "$SCRIPT_DIR/DIST"

OWNER="${PUSH_ORG:-KOSMOS-EU}"
REPO="${REPO:-opencloud_classes}"
TAG="${TAG:-$(date +%Y%m%d-%H%M)}"
GIT_BASE="${GIT_BASE:-https://github.com/KOSMOS-EU}"
BUILD_DIR="${DIST_DIR:-$SCRIPT_DIR/dist}"

# PACKAGES_TOKEN (GitHub Releases braucht contents:write), sonst PUSH_TOKEN
TOKEN="${PACKAGES_TOKEN:-${PUSH_TOKEN:-${CODEBERG_TOKEN:-}}}"
if [ -z "$TOKEN" ] && [ -f ~/.codeberg-token ]; then
    TOKEN="$(cat ~/.codeberg-token)"
fi
: "${TOKEN:?Set PACKAGES_TOKEN or PUSH_TOKEN in DIST}"

# Build (entfällt, wenn der Worker build_web.sh schon ausgeführt hat)
if [ -z "${SKIP_BUILD:-}" ]; then
    bash "$SCRIPT_DIR/build_web.sh"
fi

# Quellverzeichnis unter dist/ : Name der App (= Verzeichnis der Extension)
APPS="web-class-deployer:classes web-quiz-opener:quiz-opener"

FAILED=0
for app_entry in $APPS; do
    SOURCE_NAME="${app_entry%%:*}"
    APP_NAME="${app_entry##*:}"
    APP_DIR="$BUILD_DIR/$SOURCE_NAME"
    if [ ! -d "$APP_DIR" ]; then
        echo "ERROR: $APP_DIR not found"
        FAILED=1
        continue
    fi

    PACKAGE="${APP_NAME}-web"
    TMPZIP="/tmp/${PACKAGE}-${TAG}.zip"
    rm -f "$TMPZIP"
    (cd "$APP_DIR" && zip -qr "$TMPZIP" .)
    echo "[zip] ${PACKAGE} $(du -h "$TMPZIP" | cut -f1)"

    case "$GIT_BASE" in
        *github.com*)
            RELEASE_TAG="pkg-${TAG}-${APP_NAME}"
            echo "[push] ${PACKAGE}:${TAG} -> GitHub Release ${OWNER}/${REPO} (tag: ${RELEASE_TAG})"
            RELEASE=$(curl -s -X POST "https://api.github.com/repos/${OWNER}/${REPO}/releases" \
                -H "Authorization: token ${TOKEN}" \
                -H "Content-Type: application/json" \
                -d "{\"tag_name\":\"${RELEASE_TAG}\",\"name\":\"${PACKAGE} ${TAG}\",\"draft\":false}")
            RELEASE_ID=$(echo "$RELEASE" | python3 -c "import sys,json; print(json.load(sys.stdin).get('id',''))" 2>/dev/null || true)
            if [ -z "$RELEASE_ID" ]; then
                echo "  ERROR creating release: $RELEASE"
                FAILED=1
                continue
            fi
            UPLOAD=$(curl -s -X POST "https://uploads.github.com/repos/${OWNER}/${REPO}/releases/${RELEASE_ID}/assets?name=${PACKAGE}.zip" \
                -H "Authorization: token ${TOKEN}" \
                -H "Content-Type: application/zip" \
                --data-binary "@${TMPZIP}")
            ASSET_STATE=$(echo "$UPLOAD" | python3 -c "import sys,json; print(json.load(sys.stdin).get('state',''))" 2>/dev/null || true)
            if [ "$ASSET_STATE" = "uploaded" ]; then
                echo "  OK"
            else
                echo "  ERROR uploading asset: $UPLOAD"
                FAILED=1
            fi
            ;;
        *)
            REGISTRY_HOST="${GIT_BASE#https://}"
            REGISTRY_HOST="${REGISTRY_HOST%%/*}"
            UPLOAD_URL="https://${REGISTRY_HOST}/api/packages/${OWNER}/generic/${PACKAGE}/${TAG}/${PACKAGE}.zip"
            echo "[push] $UPLOAD_URL"
            if curl -sf -X PUT "$UPLOAD_URL" -H "Authorization: token ${TOKEN}" --upload-file "$TMPZIP"; then
                echo "  OK"
            else
                echo "  FAILED"
                FAILED=1
            fi
            ;;
    esac

    rm -f "$TMPZIP"
done

[ "$FAILED" -eq 0 ] || { echo "=== Push fehlgeschlagen ==="; exit 1; }
echo "=== Pushed: tag ${TAG} ==="
