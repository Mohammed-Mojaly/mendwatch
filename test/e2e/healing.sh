#!/bin/sh
# End-to-end healing test on an aaPanel-style container (init scripts, no systemd).
#
# A real hub (host, Docker bridge address only, throwaway database) and a real
# agent inside the container. Checks that:
#   1. a killed nginx is restarted by the agent and the hub's incident resolves;
#   2. with a broken nginx config the agent does not restart, and the incident stays open.
#
# Usage: test/e2e/healing.sh   (from the repository root, after `. .tools/env.sh`)
set -eu

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
WORK=${MW_E2E_DIR:-$(mktemp -d)}
BRIDGE=$(ip -4 -o addr show docker0 | awk '{print $4}' | cut -d/ -f1)
PORT=18091
HUB_URL="http://$BRIDGE:$PORT"
DB=mendwatch_e2e_heal
CONTAINER=mw-e2e-aapanel
DOCKER="sudo -n docker"

cleanup() {
	$DOCKER rm -f "$CONTAINER" >/dev/null 2>&1 || true
	[ -n "${HUB_PID:-}" ] && kill "$HUB_PID" 2>/dev/null || true
	wait 2>/dev/null || true
}
trap cleanup EXIT INT TERM

echo "== build"
(cd "$ROOT/agent" && CGO_ENABLED=0 go build -trimpath -o "$WORK/mendwatch-agent" ./cmd/mendwatch-agent)
(cd "$ROOT/hub" && go build -o "$WORK/hub" .)
$DOCKER build -q -t mw-e2e-aapanel -f "$ROOT/test/e2e/aapanel.Dockerfile" "$ROOT/test/e2e" >/dev/null

echo "== database $DB"
psql -q -d mendwatch -c "drop database if exists $DB" -c "create database $DB"
export DATABASE_URL="postgres://mendwatch@127.0.0.1:55432/$DB?sslmode=disable"
export APP_URL="$HUB_URL" MENDWATCH_HUB_URL="$HUB_URL" MENDWATCH_ALLOW_INSECURE_AGENTS=true
export SERVER_HOST="$BRIDGE" SERVER_PORT="$PORT"
cd "$ROOT/hub"
"$WORK/hub" migrate --force >/dev/null

"$WORK/hub" >"$WORK/hub-heal.log" 2>&1 &
HUB_PID=$!
for _ in $(seq 1 50); do curl -fs -o /dev/null "$HUB_URL/up" && break; sleep 0.2; done
TOKEN=$("$WORK/hub" enrollment:create --name e2e-aapanel --token-only | tail -1)

$DOCKER rm -f "$CONTAINER" >/dev/null 2>&1 || true
$DOCKER run -d --init --name "$CONTAINER" -v "$WORK/mendwatch-agent:/usr/local/bin/mendwatch-agent:ro" mw-e2e-aapanel >/dev/null
$DOCKER exec "$CONTAINER" mendwatch-agent enroll --hub "$HUB_URL" --token "$TOKEN" --insecure >/dev/null
$DOCKER exec -d "$CONTAINER" sh -c 'mendwatch-agent run >/var/log/mendwatch-agent.log 2>&1'

q() { psql -qtA -d "$DB" -c "$1"; }
fail() {
	echo "FAIL: $*" >&2
	echo "--- incidents"; q "select id, rule_uid, status, heal_state, attempts from incidents"
	echo "--- timeline"; q "select incident_id, kind, message from incident_events order by id"
	echo "--- agent log"; $DOCKER exec "$CONTAINER" tail -40 /var/log/mendwatch-agent.log
	exit 1
}
wait_for() { # seconds, sql, expected
	i=0
	while [ $i -lt "$1" ]; do [ "$(q "$2")" = "$3" ] && return 0; sleep 1; i=$((i + 1)); done
	return 1
}
nginx_up() { $DOCKER exec "$CONTAINER" /etc/init.d/nginx status >/dev/null 2>&1; }

wait_for 60 "select count(*) from services where service_key = 'aapanel:nginx' and state = 'running'" 1 || fail "nginx not reported running"
echo "== nginx discovered and running"

echo "== 1. kill nginx; the agent should restart it"
$DOCKER exec "$CONTAINER" sh -c 'kill -9 $(cat /www/server/nginx/logs/nginx.pid); pkill -9 nginx || true'
nginx_up && fail "nginx still running after kill"
wait_for 180 "select count(*) from incidents where service_key = 'aapanel:nginx' and status = 'resolved'" 1 || fail "incident not resolved"
nginx_up || fail "nginx is not running after the repair"
[ "$(q "select count(*) from incident_events e join incidents i on i.id = e.incident_id where i.service_key = 'aapanel:nginx' and e.kind = 'succeeded'")" -ge 1 ] || fail "no 'succeeded' in the timeline"
echo "   restarted, incident resolved"

echo "== 2. break the config and stop nginx; the agent must not restart it"
$DOCKER exec "$CONTAINER" sh -c 'echo "this is not nginx config;" >> /www/server/nginx/conf/nginx.conf; kill -9 $(cat /www/server/nginx/logs/nginx.pid); pkill -9 nginx || true'
wait_for 180 "select count(*) from incidents where service_key = 'aapanel:nginx' and status = 'open'" 1 || fail "no incident for the broken config"
sleep 60
nginx_up && fail "nginx was started despite a broken config"
[ "$(q "select count(*) from incidents where service_key = 'aapanel:nginx' and status = 'open'")" = "1" ] || fail "incident closed although nginx is down"
echo "   not restarted; timeline:"
q "select '   ' || e.kind || ': ' || e.message from incident_events e join incidents i on i.id = e.incident_id where i.status = 'open' order by e.id"

echo "PASS"
