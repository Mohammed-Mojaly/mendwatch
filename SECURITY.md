# Security policy

## Reporting a vulnerability

Please do not open a public issue. Report it privately through GitHub's
"Report a vulnerability" button on the repository's Security tab. You will get
an answer within a few days. Please include the version, what an attacker can do,
and steps to reproduce.

## Threat model

Mendwatch treats a compromised hub as the main threat. The design limits what a
hub can do to a monitored server:

- The hub never sends shell commands. An agent only runs commands its own
  detectors define, for services in its own inventory (restart, reload, rescan).
- Protected services (SSH and the panel itself) are never acted on.
- At most 10 automatic actions per service per hour, enforced by the agent and
  kept across agent restarts. These limits cannot be changed from the hub.
- Agents connect outbound only; they open no listening port.

Other measures:

- Agent traffic uses TLS; plain HTTP needs an explicit `--insecure` flag on both sides.
- Enrollment tokens are single-use, expire after one hour and are stored hashed.
  Agent secrets are stored hashed.
- Notification channel secrets (SMTP passwords, bot tokens) are encrypted at rest
  with the application key and are never sent back to the browser.
- Every agent message is size-limited and validated; unknown types and service IDs
  are rejected.
- Login, enrollment and agent authentication are rate-limited.
- Release binaries ship with SHA-256 checksums, which the install script verifies.
- Every dashboard action that changes something is written to the audit log.

## Supported versions

Until 1.0, only the latest release receives fixes.
