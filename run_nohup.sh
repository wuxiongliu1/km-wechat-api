#!/usr/bin/env bash
set -euo pipefail

APP_NAME="${APP_NAME:-km-wechat-api}"
OUT_DIR="${OUT_DIR:-dist}"
BIN_PATH="${BIN_PATH:-${OUT_DIR}/${APP_NAME}}"
LOG_DIR="${LOG_DIR:-logs}"
LOG_FILE="${LOG_FILE:-${LOG_DIR}/${APP_NAME}.log}"
PID_FILE="${PID_FILE:-${LOG_DIR}/${APP_NAME}.pid}"
CONFIG_FILE="${FAST_NOTE_SYNC_CONFIG_FILE:-fast_note_sync.json}"

mkdir -p "${OUT_DIR}" "${LOG_DIR}"

if [[ ! -x "${BIN_PATH}" ]]; then
  echo "Binary not found at ${BIN_PATH}, building first..."
  GOOS="${GOOS:-linux}" GOARCH="${GOARCH:-amd64}" CGO_ENABLED="${CGO_ENABLED:-0}" \
    go build -ldflags="-s -w" -o "${BIN_PATH}" .
fi

echo "Starting ${APP_NAME} with nohup..."
echo "Log: ${LOG_FILE}"
echo "PID: ${PID_FILE}"
echo "Config: ${CONFIG_FILE}"

nohup env FAST_NOTE_SYNC_CONFIG_FILE="${CONFIG_FILE}" \
  WECHAT_TOKEN="${WECHAT_TOKEN:-}" \
  WECHAT_APP_ID="${WECHAT_APP_ID:-}" \
  WECHAT_AES_KEY="${WECHAT_AES_KEY:-}" \
  "${BIN_PATH}" >>"${LOG_FILE}" 2>&1 &

echo $! > "${PID_FILE}"
echo "Started: $(cat "${PID_FILE}")"
