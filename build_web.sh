#!/bin/bash
set -euo pipefail
export CI=true

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

BUILD_DIR="${DIST_DIR:-$SCRIPT_DIR/dist}"
mkdir -p "$BUILD_DIR"

APPS="web-class-deployer web-quiz-opener"

for app in $APPS; do
    APP_DIR="$SCRIPT_DIR/services/$app"
    if [ ! -d "$APP_DIR" ]; then
        echo "SKIP: $APP_DIR not found"
        continue
    fi

    echo "=== Build: $app ==="
    # Immer --mode production: nur dann hängt das extension-sdk den Hash an (js/remoteEntry-<hash>.mjs)
    (cd "$APP_DIR" && npm install && npx vite build --mode production)

    OUT_DIR="$APP_DIR/dist"
    if [ ! -d "$OUT_DIR" ]; then
        echo "ERROR: $OUT_DIR not found after build"
        continue
    fi

    rm -rf "$BUILD_DIR/$app"
    cp -r "$OUT_DIR" "$BUILD_DIR/$app"
    echo "  -> $BUILD_DIR/$app/"
done

echo "=== Build complete ==="
