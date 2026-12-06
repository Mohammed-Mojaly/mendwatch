#!/bin/sh
# End-to-end transport test: a real hub and a real agent in a container.
#
# The hub runs on the host, bound to the Docker bridge address only, with a
# throwaway database in the private PostgreSQL cluster. The agent runs inside a
# plain Ubuntu container (no systemd), so it enrolls, connects, sends metrics and
# receives its policy, but finds no services to heal. Nothing touches the host's
# own services.
#
# Usage: test/e2e/transport.sh   (from the repository root, after `. .tools/env.sh`)
set -eu

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
WORK=${MW_E2E_DIR:-$(mktemp -d)}
BRIDGE=$(ip -4 -o addr show docker0 | awk '{print $4}' | cut -d/ -f1)
PORT=18090
HUB_URL="http://$BRIDGE:$PORT"
DB=mendwatch_e2e
CONTAINER=mw-e2e-transport
DOCKER="sudo -n docker"

[ -n "$BRIDGE" ] || { echo "docker0 has no address" >&2; exit 1; }

cleanup() {
	$DOCKER rm -f "$CONTAINER" >/dev/null 2>&1 || true
	[ -n "${HUB_PID:-}" ] && kill "$HUB_PID" 2>/dev/null || true
	wait 2>/dev/null || true
}
trap cleanup EXIT INT TERM

echo "== build"
(cd "$ROOT/agent" && CGO_ENABLED=0 go build -trimpath -o "$WORK/mendwatch-agent" ./cmd/mendwatch-agent)
(cd "$ROOT/hub" && go build -o "$WORK/hub" .)

echo "== database $DB"
psql -q -d mendwatch -c "drop database if exists $DB" -c "create database $DB"
export DATABASE_URL="postgres://mendwatch@127.0.0.1:55432/$DB?sslmode=disable"
export APP_URL="$HUB_URL" MENDWATCH_HUB_URL="$HUB_URL" MENDWATCH_ALLOW_INSECURE_AGENTS=true MENDWATCH_OFFLINE_THRESHOLD=20
export SERVER_HOST="$BRIDGE" SERVER_PORT="$PORT"
cd "$ROOT/hub"
"$WORK/hub" migrate --force >/dev/null

echo "== hub on $HUB_URL"
"$WORK/hub" >"$WORK/hub.log" 2>&1 &
HUB_PID=$!
for _ in $(seq 1 50); do curl -fs -o /dev/null "$HUB_URL/up" && break; sleep 0.2; done
curl -fs -o /dev/null "$HUB_URL/up" || { cat "$WORK/hub.log"; exit 1; }

TOKEN=$("$WORK/hub" enrollment:create --name e2e-ubuntu --token-only | tail -1)

echo "== agent in container"
$DOCKER rm -f "$CONTAINER" >/dev/null 2>&1 || true
$DOCKER run -d --name "$CONTAINER" -v "$WORK/mendwatch-agent:/usr/local/bin/mendwatch-agent:ro" ubuntu:22.04 sleep infinity >/dev/null
$DOCKER exec "$CONTAINER" mendwatch-agent enroll --hub "$HUB_URL" --token "$TOKEN" --insecure
$DOCKER exec -d "$CONTAINER" sh -c 'mendwatch-agent run >/var/log/mendwatch-agent.log 2>&1'

q() { psql -qtA -d "$DB" -c "$1"; }
fail() { echo "FAIL: $*" >&2; echo "--- hub log"; tail -30 "$WORK/hub.log"; echo "--- agent log"; $DOCKER exec "$CONTAINER" tail -30 /var/log/mendwatch-agent.log; exit 1; }

echo "== waiting for the agent"
for _ in $(seq 1 60); do
	[ "$(q "select status from servers limit 1")" = "online" ] && [ "$(q "select count(*) from metric_samples")" -gt 0 ] && break
	sleep 1
done
[ "$(q "select status from servers limit 1")" = "online" ] || fail "server is not online"
[ "$(q "select count(*) from metric_samples")" -gt 0 ] || fail "no metric samples stored"
[ "$(q "select coalesce(latest->>'cpu_percent','') from servers limit 1")" != "" ] || fail "no snapshot"
[ "$(q "select policy_version from servers limit 1")" -gt 0 ] || fail "policy was not built"
[ "$(q "select os_id from servers limit 1")" = "ubuntu" ] || fail "hello did not record the OS"

echo "== agent goes away"
$DOCKER stop -t 2 "$CONTAINER" >/dev/null
for _ in $(seq 1 90); do
	[ "$(q "select status from servers limit 1")" = "offline" ] && break
	sleep 1
done
[ "$(q "select status from servers limit 1")" = "offline" ] || fail "server did not go offline"
[ "$(q "select count(*) from incidents where kind = 'offline' and status = 'open'")" = "1" ] || fail "no offline incident"

echo "== agent comes back"
$DOCKER start "$CONTAINER" >/dev/null
$DOCKER exec -d "$CONTAINER" sh -c 'mendwatch-agent run >>/var/log/mendwatch-agent.log 2>&1'
for _ in $(seq 1 60); do
	[ "$(q "select status from servers limit 1")" = "online" ] && break
	sleep 1
done
[ "$(q "select status from servers limit 1")" = "online" ] || fail "server did not come back online"
[ "$(q "select count(*) from incidents where kind = 'offline' and status = 'resolved'")" = "1" ] || fail "offline incident not resolved"

echo "PASS"
