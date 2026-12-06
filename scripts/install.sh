#!/bin/sh
# Mendwatch agent installer.
#
#   curl -fsSL https://hub.example.com/agent/install.sh | sudo sh -s -- --hub https://hub.example.com --token mwe_...
#
# Options:
#   --hub URL         hub address (required to enroll)
#   --token TOKEN     one-time enrollment token from the hub's "Add server" page
#   --insecure        allow a plain http:// hub (testing only)
#   --observe-only    watch and alert, never restart anything on this server
#   --download URL    fetch the agent and SHA256SUMS from URL (default: <hub>/agent)
#   --version V       install release V from GitHub releases instead (e.g. v0.1.0)
#   --binary FILE     install this local binary instead of downloading
#   --uninstall       stop and remove the agent (keeps nothing)
#
# The installer only adds Mendwatch's own files: the binary, its systemd unit,
# /etc/mendwatch and /var/lib/mendwatch. It never changes other services.
set -eu

NAME=mendwatch
BIN=/usr/local/bin/${NAME}-agent
UNIT=/etc/systemd/system/${NAME}-agent.service
CONF_DIR=/etc/${NAME}
STATE_DIR=/var/lib/${NAME}
RELEASE_URL=${MENDWATCH_RELEASE_URL:-https://github.com/Mohammed-Mojaly/mendwatch/releases}
DOWNLOAD=""

HUB=""
TOKEN=""
INSECURE=""
OBSERVE=""
VERSION="latest"
LOCAL_BINARY=""
UNINSTALL=""

say() { printf '%s\n' "mendwatch: $*"; }
die() { printf '%s\n' "mendwatch: error: $*" >&2; exit 1; }

while [ $# -gt 0 ]; do
	case "$1" in
	--hub) HUB="${2:-}"; shift 2 ;;
	--token) TOKEN="${2:-}"; shift 2 ;;
	--insecure) INSECURE="--insecure"; shift ;;
	--observe-only) OBSERVE="--observe-only"; shift ;;
	--download) DOWNLOAD="${2:-}"; shift 2 ;;
	--version) VERSION="${2:-}"; shift 2 ;;
	--binary) LOCAL_BINARY="${2:-}"; shift 2 ;;
	--uninstall) UNINSTALL=1; shift ;;
	-h | --help) sed -n '2,18p' "$0" 2>/dev/null || true; exit 0 ;;
	*) die "unknown option: $1" ;;
	esac
done

[ "$(id -u)" = "0" ] || die "run as root (sudo)"
command -v systemctl >/dev/null 2>&1 || die "systemd is required"

if [ -n "$UNINSTALL" ]; then
	systemctl disable --now ${NAME}-agent.service >/dev/null 2>&1 || true
	rm -f "$UNIT" "$BIN"
	systemctl daemon-reload
	rm -rf "$CONF_DIR" "$STATE_DIR"
	say "agent removed"
	exit 0
fi

if [ -n "$TOKEN" ] && [ -z "$HUB" ]; then die "--hub is required with --token"; fi
case "$HUB" in
"" | https://*) ;;
http://*) [ -n "$INSECURE" ] || die "the hub must use https:// (pass --insecure only for testing)" ;;
*) die "--hub must start with https://" ;;
esac

case "$(uname -m)" in
x86_64 | amd64) ARCH=amd64 ;;
aarch64 | arm64) ARCH=arm64 ;;
*) die "unsupported architecture: $(uname -m)" ;;
esac

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT INT TERM

fetch() {
	if command -v curl >/dev/null 2>&1; then
		curl -fsSL --retry 3 -o "$2" "$1"
	elif command -v wget >/dev/null 2>&1; then
		wget -q -O "$2" "$1"
	else
		die "curl or wget is required"
	fi
}

if [ -n "$LOCAL_BINARY" ]; then
	[ -f "$LOCAL_BINARY" ] || die "no such file: $LOCAL_BINARY"
	cp "$LOCAL_BINARY" "$TMP/agent"
else
	if [ -n "$DOWNLOAD" ]; then
		BASE="${DOWNLOAD%/}"
	elif [ "$VERSION" != "latest" ]; then
		BASE="$RELEASE_URL/download/$VERSION"
	elif [ -n "$HUB" ]; then
		BASE="${HUB%/}/agent"
	else
		BASE="$RELEASE_URL/latest/download"
	fi
	FILE="${NAME}-agent-linux-${ARCH}"
	say "downloading $FILE from $BASE"
	fetch "$BASE/$FILE" "$TMP/agent"
	fetch "$BASE/SHA256SUMS" "$TMP/SHA256SUMS"
	WANT=$(grep " \*\{0,1\}$FILE\$" "$TMP/SHA256SUMS" | awk '{print $1}')
	[ -n "$WANT" ] || die "no checksum for $FILE"
	GOT=$(sha256sum "$TMP/agent" | awk '{print $1}')
	[ "$WANT" = "$GOT" ] || die "checksum mismatch for $FILE"
fi
chmod 0755 "$TMP/agent"
"$TMP/agent" version >/dev/null 2>&1 || die "the downloaded binary does not run on this system"

WAS_ACTIVE=""
if systemctl is-active --quiet ${NAME}-agent.service 2>/dev/null; then
	WAS_ACTIVE=1
fi
install -m 0755 "$TMP/agent" "$BIN"
install -d -m 0700 "$CONF_DIR" "$STATE_DIR"

cat >"$UNIT" <<'UNIT'
[Unit]
Description=Mendwatch agent (monitoring and self-healing)
Documentation=https://github.com/Mohammed-Mojaly/mendwatch
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
User=root
ExecStart=/usr/local/bin/mendwatch-agent run --config /etc/mendwatch/agent.yaml
Restart=always
RestartSec=5
KillMode=process
TimeoutStopSec=30
Nice=5
LimitNOFILE=8192

[Install]
WantedBy=multi-user.target
UNIT
systemctl daemon-reload

if [ -n "$TOKEN" ]; then
	say "enrolling with $HUB"
	# shellcheck disable=SC2086
	"$BIN" enroll --hub "$HUB" --token "$TOKEN" $INSECURE $OBSERVE
fi

if [ -f "$CONF_DIR/agent.yaml" ]; then
	systemctl enable ${NAME}-agent.service >/dev/null 2>&1
	if [ -n "$WAS_ACTIVE" ]; then
		systemctl restart ${NAME}-agent.service
	else
		systemctl start ${NAME}-agent.service
	fi
	say "agent $("$BIN" version 2>/dev/null || echo installed) is running"
else
	say "installed $BIN; enroll it with: $BIN enroll --hub URL --token TOKEN && systemctl enable --now ${NAME}-agent"
fi
