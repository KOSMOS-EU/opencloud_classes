#!/bin/bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

cd "$SCRIPT_DIR/services/web-class-deployer"
npm install
npm run build

if [ -n "${DIST_DIR:-}" ]; then
    cp -r dist/* "$DIST_DIR/"
fi
