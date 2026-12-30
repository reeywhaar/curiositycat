#!/bin/sh
# Runs curiositycat in Docker, built from this checkout, behind a small site that asks it about
# every request. Every run makes up a new key, so a browser is challenged again. Ctrl-C stops
# it. See dev/README.md.
#
#   ./scripts/run_dev.sh                            on http://localhost:8080
#   DEV_PORT=9090 ./scripts/run_dev.sh              on another port
#   DEV_DIFFICULTY=20 ./scripts/run_dev.sh          long enough to look at the page
#   DEV_TEXT='Un petit instant...' ./scripts/run_dev.sh    in the site's own words
set -eu

cd "$(dirname "$0")/.."
export CURIOSITYCAT_KEY="${CURIOSITYCAT_KEY:-$(openssl rand -hex 32)}"
compose() { docker compose -f docker-compose.dev.yml "$@"; }

logs=""
stop() {
  trap - EXIT INT TERM
  [ -n "$logs" ] && kill "$logs" 2>/dev/null
  echo
  echo "Stopping curiositycat…"
  compose down --remove-orphans >/dev/null 2>&1 || true
}
trap stop EXIT INT TERM

# Anything left from a run that was not stopped goes first.
compose down --remove-orphans >/dev/null 2>&1 || true
compose up --build --detach --wait --wait-timeout 60

echo
echo "Ready: http://localhost:${DEV_PORT:-8080}"
echo
# In the background and waited for, so a signal ends the wait at once and everything goes down.
compose logs --follow &
logs=$!
wait "$logs"
