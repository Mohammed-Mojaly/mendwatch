<div align="center">

# Mendwatch

**Self-hosted monitoring that repairs your Linux servers, not just pages you about them.**

A small agent on each server finds the services that run there, checks that they are alive and answering,
restarts them by your rules, and alerts you by email or Telegram. One dashboard for all your servers, whatever runs on them.

[![Release](https://img.shields.io/github/v/release/Mohammed-Mojaly/mendwatch?sort=semver)](https://github.com/Mohammed-Mojaly/mendwatch/releases)
[![CI](https://github.com/Mohammed-Mojaly/mendwatch/actions/workflows/ci.yml/badge.svg)](https://github.com/Mohammed-Mojaly/mendwatch/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

[Quick start](#quick-start) · [What it watches](#what-it-watches) · [Updating](#updating) · [Security](SECURITY.md)

</div>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/screenshots/dashboard-dark.webp">
  <img alt="The Mendwatch dashboard: fleet health, servers that need attention and open incidents" src=".github/screenshots/dashboard.webp">
</picture>

## Why Mendwatch

- **It fixes, then tells you.** A crashed nginx, PHP-FPM pool or database is restarted with backoff and attempt limits, and you get one message that says what broke and what was done.
- **Nothing to configure per service.** The agent discovers web servers, PHP versions, databases, caches and containers on its own, and sensible default rules apply from the first minute.
- **Fits the server you already have.** aaPanel, HestiaCP, CloudPanel, CyberPanel, Coolify, Dokploy, plain Docker or plain systemd.
- **Outbound only.** The agent dials the hub over HTTPS; no open ports on your servers, no SSH keys handed over.
- **Rules where you need them.** Defaults for everything, then narrower rules for a group, one server or one service, each with its own severity and action.
- **Alerts that explain themselves.** Telegram and email messages show severity, server, service, the problem, what was done and a link to the incident. When CPU or memory runs high, they also name the processes behind it, grouped by service.
- **It watches for security holes too.** When a vulnerability is published for something you have installed, or a version stops getting security fixes, you are alerted with how serious it is and which version fixes it.
- **A dashboard built for daily use.** Health at a glance, servers in a table or cards, a tabbed page per server, sortable and filterable lists, a <kbd>Ctrl</kbd> <kbd>K</kbd> command palette, light and dark themes.

<table>
  <tr>
    <td width="50%"><img alt="A server's page: live gauges and tabs for services, metrics, incidents, rules and alerts" src=".github/screenshots/server.webp"></td>
    <td width="50%"><img alt="The servers list with status filters, sortable columns and per-server load" src=".github/screenshots/servers.webp"></td>
  </tr>
  <tr>
    <td><img alt="Rules with scope, severity and action filters" src=".github/screenshots/rules.webp"></td>
    <td><img alt="An incident's timeline: detected, repair attempts, notifications, resolved" src=".github/screenshots/incident.webp"></td>
  </tr>
</table>

A Telegram alert, with the default template:

```text
🛠️ Repaired automatically
web-01 › nginx  ·  #warning

Problem
nginx is stopped

Action
restart attempt 1 of 3

🕒 2026-12-14 09:41:07 UTC
🔗 Open the incident
```

## What it watches

| | |
| --- | --- |
| **Web servers** | nginx, Apache, OpenLiteSpeed (checked with a real request, not just an open port) |
| **PHP** | PHP-FPM, every version side by side (pool answers, not just the socket) |
| **Databases** | MySQL, MariaDB, PostgreSQL, MongoDB |
| **Caches and queues** | Redis, Valkey, Memcached, Supervisor |
| **Containers** | Docker itself, every container with a restart policy, Docker Swarm services (alerts only) |
| **System** | SSH, cron, custom systemd units you add |
| **Vulnerabilities** | Distribution packages, PHP, web servers, databases, Node.js, and the Composer and npm libraries of your projects |
| **Server** | CPU, memory, swap, load, disk, network; CPU and memory per service and per container |

It understands the server it runs on:

- **Control panels:** aaPanel (its own paths and init scripts), HestiaCP, CloudPanel, CyberPanel.
- **App platforms:** Docker, Coolify, Dokploy.
- **Plain servers:** anything with systemd, such as Ubuntu, Debian, AlmaLinux, Rocky or CentOS.

Tested on real servers with each of the panels and platforms above, on Ubuntu 26.04 and CentOS Stream 10.

**Repairs are careful.** A crashed or frozen service is restarted with backoff and attempt limits. A service whose configuration is broken is not restarted; you get an alert with the error instead. A container you stopped on purpose is left alone, and maintenance mode pauses repairs on a server or service while you work on it. SSH, Docker and the panel are never restarted automatically. Any server can run in observe-only mode: alerts, no repairs.

It is not a general observability platform: no log search, no app deployment, no web terminal.

**Less noise.** Ignore an open incident to stop its messages until the problem ends, or mark it as fixed, one at a time or many together.

## Security alerts

Each agent sends the hub a list of installed software with its versions, and sends changes as they happen. Every 15 minutes the hub compares that list with public sources: [OSV](https://osv.dev), [NVD](https://nvd.nist.gov), [Packagist](https://packagist.org), the [CISA list of exploited vulnerabilities](https://www.cisa.gov/known-exploited-vulnerabilities-catalog) and [endoflife.date](https://endoflife.date).

- **Critical:** rated critical, or already used in attacks. **Warning:** rated high, or a version past (or within 90 days of) its end of support. Anything lower, and distribution packages with no fix to install yet, is only listed on the **Security** page.
- An alert names the server or project, the installed version and the version that fixes it. It is sent again if the problem gets more serious, and closes by itself after you update.
- Ignore a package on one server or everywhere; problems published later still alert.
- Filter by severity, exploited, end of support, project type or server, then **export** what you see: an Excel workbook, JSON, or Markdown with fixing instructions, versions and commands for an AI coding agent.

**What leaves your hub:** package names and versions only, never server or project names. Private Composer and npm packages stay on the server. You can turn the checks off in **Settings**.

**Limits.** It only alerts; it never updates anything, and it does not detect a break-in. Software inside containers and WordPress plugins are not covered. Alerts are as fast and complete as the public sources: some publish a vulnerability hours or days after it becomes known. Kernel problems alert only when they are being exploited, and new projects are found within an hour.

## How it works

```mermaid
flowchart LR
  subgraph servers [Your servers]
    A1[mendwatch-agent]
    A2[mendwatch-agent]
  end
  A1 -- "WebSocket over HTTPS<br/>outbound only" --> H
  A2 --> H
  H["Hub<br/>dashboard + PostgreSQL"] --> N[Email / Telegram]
```

Each agent detects, checks and repairs locally, so a server keeps healing itself even while the hub is unreachable; it buffers its events and sends them when the connection returns. The hub stores history, applies your rules, opens incidents and sends the alerts.

## Quick start

### 1. Install the hub

**Requirements:** a Linux server with Docker (1 vCPU, 1–2 GB RAM, 20 GB disk), and an `https://` address for it. The hub serves plain HTTP on one port; put HTTPS in front of it in whatever way you prefer (a reverse proxy, a CDN, a load balancer). It must pass WebSocket connections on `/agent/v1/connect`. Agents refuse plain HTTP.

```bash
git clone https://github.com/Mohammed-Mojaly/mendwatch && cd mendwatch
cp deploy/.env.example deploy/.env
cp deploy/hub.env.example deploy/hub.env
sed -i "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(openssl rand -hex 24)|" deploy/.env
sed -i "s|^APP_KEY=.*|APP_KEY=base64:$(openssl rand -base64 32)|" deploy/hub.env
sed -i "s|^APP_URL=.*|APP_URL=https://monitor.example.com|" deploy/hub.env      # your hub's https address
```

In `deploy/.env`, set where the hub listens: `MENDWATCH_BIND` (`127.0.0.1` for a proxy on the same machine, `0.0.0.0` to reach it from outside) and `MENDWATCH_PORT` (default `8000`). Then start it:

```bash
docker compose -f deploy/docker-compose.yml up -d
```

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
docker compose -f deploy/docker-compose.yml up -d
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

Agent: Linux amd64 and arm64 with systemd. Hub: anywhere Docker runs, or one Go binary with PostgreSQL 14+.

## Agent commands

```
mendwatch-agent detect [--json]          print discovered services (changes nothing)
mendwatch-agent check  [--json]          run every health check once (changes nothing)
mendwatch-agent software [--json]        print the software it reports for security checks (changes nothing)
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

[MIT](LICENSE)
