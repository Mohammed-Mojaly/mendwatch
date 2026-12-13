# Mendwatch

Self-hosted monitoring and self-healing for Linux servers that run hosting control panels, starting with aaPanel.

- **One-command agent install** on each server (static Go binary, systemd service).
- **Automatic service discovery**: panel-aware (aaPanel paths, multiple PHP versions, init scripts) and generic (systemd).
- **Health checks and automatic repair** driven by rules you edit in the dashboard: restart or reload, with backoff, attempt limits, cooldowns and maintenance mode.
- **Server metrics**: CPU, memory, swap, load, disk, network; per-service CPU and memory.
- **Alerts** by email (SMTP) and Telegram, routed per server, group or rule, in English or Arabic.

It is not a general observability platform: no deep metrics, no app deployment, no web terminal.

> Status: pre-release. The code is complete through the planned milestones but has not yet run on production aaPanel servers. See [docs/progress/STATUS.md](docs/progress/STATUS.md).

## How it works

```
 server ── mendwatch-agent ──(WebSocket over TLS, outbound only)──▶ hub (Laravel for Go + PostgreSQL) ──▶ email / Telegram
```

The agent discovers services, checks them, repairs them according to the policy the hub sends, and reports metrics and events. It keeps healing with its cached policy if the hub is down. The hub never sends shell commands: it can only ask an agent to restart, reload or rescan a service the agent itself discovered, and the agent's safety limits (protected services such as SSH are never touched; at most 10 automatic actions per service per hour) cannot be changed from the hub.

## Quick start

### 1. Run the hub (Docker)

```bash
git clone https://github.com/Mohammed-Mojaly/mendwatch && cd mendwatch
cp deploy/.env.example deploy/.env           # database password, domain
cp deploy/hub.env.example deploy/hub.env     # APP_URL; APP_KEY below
docker compose -f deploy/docker-compose.yml build
docker compose -f deploy/docker-compose.yml run --rm hub key:generate --show   # paste into APP_KEY
docker compose -f deploy/docker-compose.yml --profile tls up -d               # with automatic HTTPS (Caddy)
```

Open `https://<your domain>` and create the first admin. Without Docker, see [docs/install.md](docs/install.md).

### 2. Add a server

In the dashboard choose **Servers → Add server**, then run the command it shows on the server as root:

```bash
curl -fsSL https://hub.example.com/agent/install.sh \
  | sudo sh -s -- --hub https://hub.example.com --token mwe_... --download https://hub.example.com/agent
```

The hub serves the installer and the agent binaries itself, so servers never need access to the source repository. Add `--observe-only` to watch and alert without ever restarting anything on that server. The token works once and expires after an hour. The installer verifies the binary's SHA-256 checksum, installs a systemd unit and enrolls the agent. The server appears in the dashboard within seconds, with its services already discovered and the default rules applied.

### 3. Get alerts

**Channels → Add channel** (SMTP or Telegram), send a test message, then route it: to everything, a group, one server or one rule, with a minimum severity.

## Updating

**Hub.** Back up the database, then rebuild and restart:

```bash
docker compose -f deploy/docker-compose.yml exec -T db pg_dump -U mendwatch mendwatch > mendwatch-backup.sql
git pull
docker compose -f deploy/docker-compose.yml build
docker compose -f deploy/docker-compose.yml --profile tls up -d
```

Migrations run when the hub starts, and data stays in the Docker volumes. The dashboard is part of the hub, so it is updated too. Agents reconnect on their own and resend the events they buffered while the hub was away.

**Agents.** Each hub image carries the agent of the same version. On each server, run the install command again without `--token`. The server keeps its enrollment and its settings, including `--observe-only`:

```bash
curl -fsSL https://hub.example.com/agent/install.sh \
  | sudo sh -s -- --hub https://hub.example.com --download https://hub.example.com/agent
```

The hub accepts agents one protocol version behind, so you can update servers at your own pace.

## Supported systems

Agent: Linux amd64 and arm64 with systemd. Targeted: Ubuntu 20.04+, Debian 11+, AlmaLinux/Rocky 8+, CentOS 7. aaPanel is detected automatically; other servers use the generic systemd detector.

## Agent commands

```
mendwatch-agent detect [--json]          print discovered services (changes nothing)
mendwatch-agent check  [--json]          run every health check once (changes nothing)
mendwatch-agent heal --policy FILE --dry-run   show what the healer would do
mendwatch-agent enroll --hub URL --token T
mendwatch-agent run                      service mode (started by systemd)
```

Uninstall: `curl -fsSL https://hub.example.com/agent/install.sh | sudo sh -s -- --uninstall`.

## Development

Repository layout: `agent/` (Go agent), `hub/` (Laravel for Go app, Inertia + React), `pkg/` (protocol and rules shared by both), `deploy/`, `scripts/`, `test/e2e/`. Contributor and hand-off notes are in [docs/progress/](docs/progress/README.md).

```bash
(cd pkg && go test -race ./...)
(cd agent && go test -race ./...)
(cd hub && npm ci && npm run build && go test ./...)   # needs PostgreSQL in DATABASE_URL
test/e2e/transport.sh                                  # real hub + agent in a container (needs Docker)
```

## Security

See [SECURITY.md](SECURITY.md). Please report vulnerabilities privately.

## License

MIT
