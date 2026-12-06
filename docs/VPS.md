# VPS setup

To be written at milestone 4 / 7.

Planned contents:

1. Create a non-root user `ariadne`, lock down `~/.gnokey` (perms 600).
2. Install Go and gno tools.
3. Install the crawler as a systemd service + 10-minute timer.
4. Install `/healthz` writer (last synced block as plain text).
5. Caddy for the stretch web app (automatic HTTPS).
6. Optional: alert bot (Telegram/Discord webhook).

Before this file is filled in, ask the user for the VPS OS and whether they
have a domain (per `ARIADNE_SPEC.md` section 10b).
