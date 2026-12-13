# Mendwatch

Self-hosted monitoring and self-healing for Linux servers that run hosting control panels, starting with aaPanel.

- **One-command agent install** on each server (static Go binary, systemd service).
- **Automatic service discovery**: panel-aware (aaPanel paths, multiple PHP versions, init scripts) and generic (systemd).
- **Health checks and automatic repair** driven by rules you edit in the dashboard: restart or reload, with backoff, attempt limits, cooldowns and maintenance mode.
- **Server metrics**: CPU, memory, swap, load, disk, network; per-service CPU and memory.
- **Alerts** by email (SMTP) and Telegram, routed per server, group or rule, in English or Arabic.

It is not a general observability platform: no deep metrics, no app deployment, no web terminal.

> Status: early release. Tested on aaPanel, HestiaCP, CloudPanel, CyberPanel, Docker, Coolify and Dokploy servers, on Ubuntu 26.04 and CentOS Stream 10.

## How it works

```
 server ── mendwatch-agent ──(WebSocket over TLS, outbound only)──▶ hub (Laravel for Go + PostgreSQL) ──▶ email / Telegram
```

## Quick start

You need a separate server for the hub (1 vCPU, 1–2 GB RAM, 20 GB disk, Linux with Docker) and a domain name for it.

### 1. Install the hub

```bash
git clone https://github.com/Mohammed-Mojaly/mendwatch && cd mendwatch
cp deploy/.env.example deploy/.env
cp deploy/hub.env.example deploy/hub.env
sed -i "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(openssl rand -hex 24)|" deploy/.env
sed -i "s|^APP_KEY=.*|APP_KEY=base64:$(openssl rand -base64 32)|" deploy/hub.env
sed -i "s|^APP_URL=.*|APP_URL=https://monitor.example.com|" deploy/hub.env      # your hub's address
```

Agents only connect over HTTPS. Pick one way to serve the hub:

- **Caddy (built in, simplest).** Point the domain's DNS `A` record at the hub's server; ports 80 and 443 must be free.

  ```bash
  sed -i "s|^MENDWATCH_DOMAIN=.*|MENDWATCH_DOMAIN=monitor.example.com|" deploy/.env
  docker compose -f deploy/docker-compose.yml --profile tls up -d
  ```

  Caddy gets a Let's Encrypt certificate by itself.

- **Cloudflare Tunnel** (domain on Cloudflare; no port opened). In Cloudflare, open **Zero Trust → Networks → Tunnels → Create a tunnel → Cloudflared**, copy the token from the install command it shows (the long string after `--token`), and under **Public hostname** add your hub's hostname with service `HTTP` and URL `hub:8000`. Then:

  ```bash
  sed -i "s|^CLOUDFLARE_TUNNEL_TOKEN=.*|CLOUDFLARE_TUNNEL_TOKEN=paste-the-token-here|" deploy/.env
  docker compose -f deploy/docker-compose.yml --profile cloudflare up -d
  ```

- **Your own web server** (for example nginx on a panel server). Start the hub alone with `docker compose -f deploy/docker-compose.yml up -d`; it listens on `127.0.0.1:8000`. Proxy your HTTPS site to it, passing WebSocket upgrades:

  ```nginx
  location / {
      proxy_pass http://127.0.0.1:8000;
      proxy_http_version 1.1;
      proxy_set_header Upgrade $http_upgrade;
      proxy_set_header Connection $connection_upgrade;   # map $http_upgrade $connection_upgrade { default upgrade; '' close; }
      proxy_set_header Host $host;
      proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
      proxy_set_header X-Forwarded-Proto $scheme;
      proxy_read_timeout 1h;
  }
  ```

Agents verify the certificate, so a self-signed one does not work (`--insecure` is for testing only).

### 2. Create the first admin

Open your hub's address. The setup page asks for a **setup code**, so nobody else can claim a new hub before you do. The hub prints it in its log:

```bash
docker compose -f deploy/docker-compose.yml logs hub | grep 'setup code'
```

### 3. Add a server

In the dashboard choose **Servers → Add server**, then run the command it shows on the server as root:

```bash
curl -fsSL https://monitor.example.com/agent/install.sh \
  | sudo sh -s -- --hub https://monitor.example.com --token mwe_... --download https://monitor.example.com/agent
```

The hub serves the installer and the agent binaries itself. Add `--observe-only` to watch and alert without ever restarting anything on that server. The token works once and expires after an hour. The installer verifies the binary's SHA-256 checksum, installs a systemd unit and enrolls the agent. The server appears in the dashboard within seconds, with its services already discovered and the default rules applied.

### 4. Get alerts

**Channels → New channel** (SMTP or Telegram), press **Send test**, then route it: to everything, a group, one server or one rule, with a minimum severity. For Telegram, create a bot with [@BotFather](https://t.me/BotFather), send your bot a message, then paste its token and press **Detect chats**.

## Updating

**Hub.** Back up the database, then fetch the new image and restart:

```bash
cd mendwatch
docker compose -f deploy/docker-compose.yml exec -T db pg_dump -U mendwatch mendwatch > ~/mendwatch-backup.sql
git pull
docker compose -f deploy/docker-compose.yml pull
docker compose -f deploy/docker-compose.yml --profile tls up -d   # the same profile you installed with, or none
```

Migrations run when the hub starts, and data stays in the Docker volumes. The dashboard is part of the hub, so it is updated too. Agents reconnect on their own and resend the events they buffered while the hub was away. To stay on one release, set `MENDWATCH_VERSION=v0.1.0` (for example) in `deploy/.env`.

**Agents.** Each hub image carries the agent of the same version. On each server, run the install command again without `--token`. The server keeps its enrollment and its settings, including `--observe-only`:

```bash
curl -fsSL https://monitor.example.com/agent/install.sh \
  | sudo sh -s -- --hub https://monitor.example.com --download https://monitor.example.com/agent
```

The hub accepts agents one protocol version behind, so you can update servers at your own pace.

## Other setups

### Without Docker

The hub is one Go binary plus `public/`, and needs PostgreSQL 14 or newer. Build it with `cd hub && npm ci && npm run build && CGO_ENABLED=0 go build -trimpath -o app .`, and the agent files it serves with `scripts/build-agent.sh storage/agent v0.1.0`. Set `APP_KEY`, `APP_URL`, `DATABASE_URL`, and `SESSION_DRIVER=database CACHE_STORE=database QUEUE_CONNECTION=database` in its `.env`, then use the units in `deploy/systemd/`: `mendwatch-hub` (migrates, serves the dashboard, holds agent connections; run exactly one) and `mendwatch-hub-worker` (sends notifications).

### Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `MENDWATCH_HUB_URL` | `APP_URL` | Address agents and alert links use |
| `MENDWATCH_OFFLINE_THRESHOLD` | `60` | Seconds without contact before a server is offline |
| `MENDWATCH_TRUSTED_PROXIES` | none | Proxy addresses or networks whose forwarded headers are trusted, or `*` |
| `MENDWATCH_AGENT_RELEASE_URL` | the hub (`<hub>/agent`) | Another download location for the agent |
| `MENDWATCH_ALLOW_INSECURE_AGENTS` | `false` | Accept agents over plain HTTP (testing only) |
| `TELEGRAM_API_URL` | Telegram | Bot API base URL (for a local Bot API server) |

## Supported systems

Agent: Linux amd64 and arm64 with systemd. Tested on Ubuntu 26.04 and CentOS Stream 10; built for Ubuntu 20.04+, Debian 11+ and AlmaLinux/Rocky 8+ as well. Panels and platforms: aaPanel (detected automatically), and any systemd server through the generic detector, including HestiaCP, CloudPanel, CyberPanel, Docker containers and swarm services (alerts only).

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

Repository layout: `agent/` (Go agent), `hub/` (Laravel for Go app, Inertia + React), `pkg/` (protocol and rules shared by both), `deploy/`, `scripts/`, `test/e2e/`.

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
