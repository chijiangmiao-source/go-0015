#!/usr/bin/env bash
set -euo pipefail

tmpdir="$(mktemp -d)"
server_pid=""

cleanup() {
  if [[ -n "${server_pid}" ]] && kill -0 "$server_pid" 2>/dev/null; then
    kill "$server_pid"
    wait "$server_pid" 2>/dev/null || true
  fi
  find "$tmpdir" -mindepth 1 -maxdepth 1 -delete
  rmdir "$tmpdir"
}
trap cleanup EXIT

go build -o "$tmpdir/server" ./cmd/server

ADDR=127.0.0.1:18080 DB_PATH="$tmpdir/smoke.db" "$tmpdir/server" >"$tmpdir/server.log" 2>&1 &
server_pid="$!"

health=""
for _ in {1..40}; do
  if health="$(curl -fsS "http://127.0.0.1:18080/api/health" 2>/dev/null)"; then
    break
  fi
  sleep 0.25
done

if [[ "$health" != *'"status":"ok"'* ]]; then
  echo "health probe failed" >&2
  cat "$tmpdir/server.log" >&2
  exit 1
fi

echo "$health"
