#!/usr/bin/env bash
set -euo pipefail

APP_NAME="${APP_NAME:-km-wechat-api}"
OUT_DIR="${OUT_DIR:-dist}"
GOOS="${GOOS:-linux}"
GOARCH="${GOARCH:-amd64}"
CGO_ENABLED="${CGO_ENABLED:-0}"

mkdir -p "${OUT_DIR}"

echo "Building ${APP_NAME} for ${GOOS}/${GOARCH}..."
GOOS="${GOOS}" GOARCH="${GOARCH}" CGO_ENABLED="${CGO_ENABLED}" \
  go build -ldflags="-s -w" -o "${OUT_DIR}/${APP_NAME}" .

echo "Done: ${OUT_DIR}/${APP_NAME}"
