#!/usr/bin/env bash
# Start the storage platform demo: mock API + static frontend.
# NOT production. Uses in-memory data, no PostgreSQL required.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")" && pwd)"
API_PORT="${DEMO_LISTEN_ADDR:-127.0.0.1:18081}"
WEB_PORT="${DEMO_WEB_PORT:-18080}"

echo "[demo] building API..."
cd "$ROOT/backend"
go build -o "$ROOT/backend/winter-demo-api" .

echo "[demo] starting API on http://$API_PORT"
DEMO_LISTEN_ADDR="$API_PORT" "$ROOT/backend/winter-demo-api" &
API_PID=$!
trap 'kill $API_PID 2>/dev/null || true' EXIT

echo "[demo] starting frontend on http://$WEB_PORT"
cd "$ROOT/frontend"
python3 -m http.server "$WEB_PORT" --bind 127.0.0.1 &
WEB_PID=$!
trap 'kill $API_PID $WEB_PID 2>/dev/null || true' EXIT

sleep 1
echo ""
echo "  Demo ready:"
echo "  - Frontend: http://127.0.0.1:$WEB_PORT"
echo "  - API:      http://$API_PORT/healthz"
echo "  Press Ctrl+C to stop."
wait
