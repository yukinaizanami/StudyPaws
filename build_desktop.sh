#!/usr/bin/env bash
set -euo pipefail

PROJECT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
DESKTOP_DIR="$PROJECT_DIR/desktop"

echo "1) Syncing web assets into desktop/www..."
rm -rf "$DESKTOP_DIR/www"
cp -r "$PROJECT_DIR/assets/www" "$DESKTOP_DIR/www"

echo "2) Cross-compiling Windows GUI executable (StudyPaws.exe)..."
(cd "$DESKTOP_DIR" && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o "$PROJECT_DIR/StudyPaws.exe" .)

echo "3) Compiling portable Arch Linux binary (StudyPaws-linux)..."
(cd "$DESKTOP_DIR" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$PROJECT_DIR/StudyPaws-linux" .)

echo "4) Cleaning temporary embedded copy..."
rm -rf "$DESKTOP_DIR/www"

ls -lh "$PROJECT_DIR/StudyPaws.exe" "$PROJECT_DIR/StudyPaws-linux"
file "$PROJECT_DIR/StudyPaws.exe" "$PROJECT_DIR/StudyPaws-linux"
echo "SUCCESS: Desktop builds complete!"
