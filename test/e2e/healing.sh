#!/bin/sh
# End-to-end healing test on an aaPanel-style container (init scripts, no systemd).
#
# A real hub (host, Docker bridge address only, throwaway database) and a real
# agent inside the container. Checks that:
#   1. a killed nginx is restarted by the agent and the hub's incident resolves;
#   2. with a broken nginx config the agent does not restart, and the incident stays open.
#
#   3. disabling the rule in the hub stops repairs; the agent heals with the hub down;
#   4. the init script, whose status codes are inverted like aaPanel's, is only
#      called to repair (never to check).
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
# Not through the init script: like aaPanel's, its status exit codes are inverted.
nginx_up() { $DOCKER exec "$CONTAINER" sh -c 'kill -0 $(cat /www/server/nginx/logs/nginx.pid 2>/dev/null) 2>/dev/null'; }
init_calls() { $DOCKER exec "$CONTAINER" sh -c 'grep -cv "^\(restart\|stop\|start\|reload\)$" /var/log/nginx-init.calls || true'; }

wait_for 60 "select count(*) from services where service_key = 'aapanel:nginx' and state = 'running'" 1 || fail "nginx not reported running"
echo "== nginx discovered and running"

echo "== 1. kill nginx; the agent should restart it"
$DOCKER exec "$CONTAINER" sh -c 'kill -9 $(cat /www/server/nginx/logs/nginx.pid); pkill -9 nginx || true'
nginx_up && fail "nginx still running after kill"
wait_for 180 "select count(*) from incidents where service_key = 'aapanel:nginx' and status = 'resolved'" 1 || fail "incident not resolved"
nginx_up || fail "nginx is not running after the repair"
[ "$(q "select count(*) from incident_events e join incidents i on i.id = e.incident_id where i.service_key = 'aapanel:nginx' and e.kind = 'succeeded'")" -ge 1 ] || fail "no 'succeeded' in the timeline"
echo "   restarted, incident resolved"
[ "$(init_calls)" = "0" ] || fail "the agent called the init script for something other than a repair: $($DOCKER exec "$CONTAINER" sort /var/log/nginx-init.calls | uniq -c)"

kill_nginx() { $DOCKER exec "$CONTAINER" sh -c 'kill -9 $(cat /www/server/nginx/logs/nginx.pid) 2>/dev/null; pkill -9 nginx || true'; }
policies() { $DOCKER exec "$CONTAINER" grep -c "policy applied" /var/log/mendwatch-agent.log || true; }
wait_policy() { # previous count
	i=0
	while [ $i -lt 20 ]; do [ "$(policies)" -gt "$1" ] && { echo "   policy reached the agent in ${i}s"; return 0; }; sleep 1; i=$((i + 1)); done
	fail "policy change did not reach the agent within 20s"
}
set_rule() { # enabled true|false
	q "update rules set enabled = $1, definition = jsonb_set(definition::jsonb, '{enabled}', '$1')::jsonb, updated_at = now() where uid = 'default-down-nginx'" >/dev/null
}
wait_nginx() { # seconds
	i=0
	while [ $i -lt "$1" ]; do nginx_up && return 0; sleep 1; i=$((i + 1)); done
	return 1
}

echo "== 2. disable the rule in the hub; the agent must stop repairing"
before=$(policies)
set_rule false
wait_policy "$before"
kill_nginx
sleep 50
nginx_up && fail "nginx was restarted although its rule is disabled"
echo "   not restarted while disabled"
before=$(policies)
set_rule true
wait_policy "$before"
wait_nginx 90 || fail "nginx not restarted after the rule was enabled again"
wait_for 60 "select count(*) from incidents where service_key = 'aapanel:nginx' and status = 'resolved'" 2 || fail "second incident not resolved"
echo "   restarted after re-enabling"

echo "== 3. stop the hub; the agent keeps healing with its cached policy"
kill "$HUB_PID"; wait "$HUB_PID" 2>/dev/null || true; HUB_PID=""
kill_nginx
wait_nginx 90 || fail "nginx not restarted while the hub was down"
echo "   restarted with the hub down"
"$WORK/hub" >>"$WORK/hub-heal.log" 2>&1 &
HUB_PID=$!
for _ in $(seq 1 50); do curl -fs -o /dev/null "$HUB_URL/up" && break; sleep 0.2; done
wait_for 60 "select count(*) from incident_events where kind = 'succeeded'" 3 || fail "events from the outage were not delivered after the hub came back"
echo "   events queued during the outage arrived"

echo "== 4. break the config and stop nginx; the agent must not restart it"
$DOCKER exec "$CONTAINER" sh -c 'echo "this is not nginx config;" >> /www/server/nginx/conf/nginx.conf; kill -9 $(cat /www/server/nginx/logs/nginx.pid); pkill -9 nginx || true'
wait_for 180 "select count(*) from incidents where service_key = 'aapanel:nginx' and status = 'open'" 1 || fail "no incident for the broken config"
sleep 60
nginx_up && fail "nginx was started despite a broken config"
[ "$(q "select count(*) from incidents where service_key = 'aapanel:nginx' and status = 'open'")" = "1" ] || fail "incident closed although nginx is down"
echo "   not restarted; timeline:"
q "select '   ' || e.kind || ': ' || e.message from incident_events e join incidents i on i.id = e.incident_id where i.status = 'open' order by e.id"

[ "$(init_calls)" = "0" ] || fail "the agent called the init script for something other than a repair"
echo "   init script calls: $($DOCKER exec "$CONTAINER" sort /var/log/nginx-init.calls | uniq -c | tr -s ' \n' ' ')"

echo "PASS"
