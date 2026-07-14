#!/usr/bin/env bash
set -euo pipefail

APP_NAME="${APP_NAME:-km-wechat-api}"
LOG_DIR="${LOG_DIR:-logs}"
PID_FILE="${PID_FILE:-${LOG_DIR}/${APP_NAME}.pid}"

if [[ ! -f "${PID_FILE}" ]]; then
  echo "PID file not found: ${PID_FILE}"
  exit 0
fi

PID="$(cat "${PID_FILE}")"
if [[ -z "${PID}" ]]; then
  echo "PID file is empty: ${PID_FILE}"
  exit 1
fi

if kill -0 "${PID}" 2>/dev/null; then
  echo "Stopping ${APP_NAME} (PID ${PID})..."
  kill "${PID}"
else
  echo "Process not running: ${PID}"
fi

rm -f "${PID_FILE}"
echo "Stopped."
