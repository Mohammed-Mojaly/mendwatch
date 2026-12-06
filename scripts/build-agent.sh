#!/bin/sh
# Builds what the hub serves at /agent/: the agent for amd64 and arm64, the
# installer and SHA256SUMS.
#
#   scripts/build-agent.sh [OUT_DIR] [VERSION]     (default: hub/storage/agent, dev)
set -eu
ROOT=$(cd "$(dirname "$0")/.." && pwd)
OUT=${1:-$ROOT/hub/storage/agent}
VERSION=${2:-dev}
COMMIT=$(git -C "$ROOT" rev-parse --short=12 HEAD 2>/dev/null || echo none)
DATE=$(date -u +%Y-%m-%dT%H:%M:%SZ)

mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
cd "$ROOT/agent"
for arch in amd64 arm64; do
	CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath \
		-ldflags "-s -w -X main.version=$VERSION -X main.commit=$COMMIT -X main.date=$DATE" \
		-o "$OUT/mendwatch-agent-linux-$arch" ./cmd/mendwatch-agent
done
cp "$ROOT/scripts/install.sh" "$OUT/install.sh"
cd "$OUT"
sha256sum mendwatch-agent-linux-* install.sh >SHA256SUMS
echo "agent $VERSION built in $OUT"
