# Deploying Atlus on a VPS

Target: a single Ubuntu 24.04 host running rootless Podman, with Caddy terminating
TLS in front of the app and Directus. Everything stateful stays on that host.

Assumed hostnames (change if needed):

- `atlus.<domain>` → the game
- `directus.<domain>` → the Directus admin

## 1. Host preparation

```bash
apt update && apt full-upgrade -y && reboot

apt install -y podman podman-compose ufw
ufw allow 22,80,443/tcp
ufw --force enable

# rootless podman for the deploy user
usermod --add-subuids 100000-165535 --add-subgids 100000-165535 core
loginctl enable-linger core

# Ubuntu 24.04 blocks unprivileged user namespaces through AppArmor by default.
# gawker-sandbox calls clone(CLONE_NEWUSER), so this must be relaxed.
echo 'kernel.apparmor_restrict_unprivileged_userns=0' > /etc/sysctl.d/99-podman-userns.conf
sysctl --system
```

If `podman-compose` is missing from apt, install it with `pipx install podman-compose`.

## 2. Clone

```bash
sudo -iu core
git clone --recurse-submodules <repo-url> atlus
cd atlus
```

## 3. Configuration

Copy both examples and fill them in with fresh secrets — never reuse dev values.

```bash
cp .env.example .env
cp deploy/stack.env.example deploy/stack.env
```

`.env` (app):

- `GITHUB_CLIENT_ID`, `GITHUB_CLIENT_SECRET` from the GitHub OAuth app.
- `PUBLIC_URL=https://atlus.<domain>` — this builds the OAuth callback.
- `HOSTNAME` / `PORT` may stay as-is; the container listens on `:8000`.

`deploy/stack.env` (infrastructure): Postgres, RabbitMQ and Directus credentials,
plus `DIRECTUS_PUBLIC_URL=https://directus.<domain>`.

`deploy/*.env` and `.env` are git-ignored.

## 4. First start

Order matters on an empty database: Directus connects as the `directus` role,
which the one-shot `bootstrap` service creates. Use `deploy/ctl.sh`, which
exports `deploy/stack.env` before calling compose (podman-compose 1.0.6 ignores
`--env-file` for `${VAR}` interpolation).

```bash
podman build -t localhost/atlus:dev .

./deploy/ctl.sh up -d postgres
# wait until postgres is healthy
./deploy/ctl.sh up -d bootstrap   # runs migrations/grants, then exits
./deploy/ctl.sh up -d
```

`up -d bootstrap` is used instead of `run --rm bootstrap`: podman-compose 1.0.6
crashes in `run` when it has to start dependencies (`remove_orphans`).

`bootstrap` runs migrations, creates the `directus` role and grants its table
access. It seeds no puzzles.

Check:

```bash
podman ps --format '{{.Names}} {{.Status}}'
curl -fsS http://127.0.0.1:8000/readyz
```

## 5. TLS (Caddy on the host)

```bash
apt install -y caddy
```

`/etc/caddy/Caddyfile`:

```caddyfile
atlus.<domain> {
    reverse_proxy 127.0.0.1:8000
}

directus.<domain> {
    reverse_proxy 127.0.0.1:8055
}
```

```bash
systemctl restart caddy
```

Caddy obtains certificates automatically. The app and Directus stay bound to
`127.0.0.1`, so only Caddy is exposed.

## 6. GitHub OAuth

In the GitHub OAuth app settings, set:

```
https://atlus.<domain>/github/callback/
```

The app derives this from `PUBLIC_URL`.

## 7. Directus and content

- The admin account is created from `DIRECTUS_ADMIN_EMAIL` / `DIRECTUS_ADMIN_PASSWORD` on first boot of an empty database.
- Create the two Directus roles (Content Manager, User Remover) with the idempotent script; run it after the stack is up:

```bash
./deploy/directus-roles.sh
```

- No puzzles are seeded. Publish levels through Directus, or restore a `pg_dump` if you want existing content.

If restoring a dump, do it after `bootstrap` and before writing new content:

```bash
podman exec -i deploy_postgres_1 psql -U atlus -d atlusdb < backup.sql
```

## 8. Start on boot

Rootless containers do not come back by themselves. Use a systemd user unit.

`~/.config/systemd/user/atlus.service`:

```ini
[Unit]
Description=Atlus stack
After=network-online.target
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
WorkingDirectory=%h/atlus
ExecStart=%h/atlus/deploy/ctl.sh up -d
ExecStop=%h/atlus/deploy/ctl.sh down
TimeoutStartSec=300

[Install]
WantedBy=default.target
```

```bash
systemctl --user daemon-reload
systemctl --user enable --now atlus.service
```

`loginctl enable-linger core` must be set, otherwise the unit stops when you log out.

## 9. Backups

```cron
0 3 * * * podman exec deploy_postgres_1 pg_dump -U atlus atlusdb | gzip > /home/core/backups/atlus-$(date +\%F).sql.gz
```

Container names come from the `deploy/` directory, so they are `deploy_<service>_1`
on any host. Keep `deploy/compose.yaml` in that directory.

## 10. Verify

```bash
curl -fsS https://atlus.<domain>/readyz
curl -sS -o /dev/null -w '%{http_code}\n' https://directus.<domain>/server/health
# 403 is expected: the Directus public role is disabled

podman exec deploy_rabbitmq_1 rabbitmqctl list_queues name consumers messages_ready
```

Then log in with GitHub, open a level, submit an answer, and confirm the
assignment turns `ready` with the queue drained.

## Gotchas

- **Sandbox / user namespaces.** Without the AppArmor sysctl above, `gawker-sandbox`
  fails to create its namespaces and the worker cannot generate puzzles. Test one
  submission immediately after the first deploy.
- **Memory.** Directus, Postgres, RabbitMQ and three Go services idle around
  1–1.5 GB; `go build` needs another 1–2 GB. 2 GB is tight; 4 GB is comfortable.
- **Fresh volumes are empty.** `puzzle_versions` starts empty by design.
- **Image pins.** Directus is pinned in `deploy/compose.yaml`; bump it deliberately.
- **`latest` local tag.** `localhost/atlus:dev` is rebuilt on the host; there is no
  registry involved.
