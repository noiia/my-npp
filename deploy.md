# Deploying Morning Edition

Go version (Echo), multi-user. Target: `srv-ubu-02` (Docker, Caddy), at `news.elnoia.fr`.
CI builds the image on every push to `main` and publishes it as `ghcr.io/noiia/my-npp:latest`.

## Prerequisites

- Docker with Compose v2, and access to `ghcr.io` to pull the image.
- Caddy with ports 80 and 443 reachable from the internet, and a public `A` record for the domain.
- An SMTP account if people should sign up themselves or receive email.

## Environment variables

Set these in `.env`, next to `compose.yaml`. The server refuses to start on a missing or half-filled setting.

| Variable | Required | Default | Purpose |
|---|---|---|---|
| `JWT_SECRET` | yes | none | Signs publishing tokens. 32 characters or more: `openssl rand -hex 32` |
| `ALLOWED_EMAIL_DOMAINS` | yes | none | Domains that may register, e.g. `elnoia.fr,school.fr`. `*` allows anyone |
| `VAPID_SUBJECT` | yes | none | Contact for push services, e.g. `mailto:you@elnoia.fr` |
| `PUBLIC_URL` | no | `https://news.elnoia.fr` | Used in links, emails and publishing addresses. With `https`, cookies are `Secure` |
| `RETENTION_DAYS` | no | `90` | Default and maximum days an edition is kept |
| `SMTP_HOST` | no | none | SMTP server. Empty: no signup and no email |
| `SMTP_PORT` | no | 587, or 465 with `tls` | SMTP port |
| `SMTP_SECURITY` | no | `starttls` | `starttls`, `tls`, or `none` (trusted local relay only) |
| `SMTP_USER` | if the server needs a login | none | Login |
| `SMTP_PASS` | with `SMTP_USER` | none | Password or app password. Single-quote it if it contains `$` or `#` |
| `MAIL_FROM` | if no `SMTP_USER` | `SMTP_USER` | Sender address |
| `MAIL_FROM_NAME` | no | `Morning Edition` | Sender display name |

`PORT` (8080), `DB_PATH` (`/data/newspaper.db`) and `PUBLIC_DIR` (`/app/public`) are set in the image.
Push (VAPID) keys are generated on first start and kept in the database. Never commit `.env`.

## 1. Start

```sh
git clone https://github.com/noiia/my-npp.git newspaper && cd newspaper   # for compose.yaml and .env.example
cp .env.example .env
openssl rand -hex 32          # paste into JWT_SECRET
nano .env
docker compose up -d          # pulls the image; CI ran the tests when it built it
docker compose ps             # wait for "healthy"
docker compose logs newspaper
```

If you ran the earlier single-user version, its database is not compatible:
`docker compose down -v` deletes it (and its editions) before you start again.

## 2. Caddy

Add `deploy/Caddyfile` and reload. If Caddy runs in a container, attach `newspaper` to its network,
use `reverse_proxy newspaper:8080` and remove `ports` from `compose.yaml`.
Keep the app behind the proxy only: it trusts the address the proxy forwards for its login limits.

## 3. Create accounts

With SMTP, people register on the site. Without it (or for the first account):

```sh
docker compose exec newspaper /app/newspaper user add you@elnoia.fr Noia   # prints the password once
docker compose exec newspaper /app/newspaper user list
docker compose exec newspaper /app/newspaper user password you@elnoia.fr   # reset
docker compose exec newspaper /app/newspaper user delete you@elnoia.fr
```

There is no password reset by email; use `user password`.

## 4. Check

| Request | Expected |
|---|---|
| `https://news.elnoia.fr/` | the sign-in screen |
| `https://news.elnoia.fr/api/editions` when signed out | 401 |

## 5. Connect your scheduled task

1. Sign in, open **Settings**, copy your address, create a token.
2. In the task "Daily tech and CVE briefing", replace `PASTE_ADDRESS_HERE` and `PASTE_TOKEN_HERE`.
3. Add `news.elnoia.fr` to the allowed domains of the environment the task runs in.
4. Run it once and check that the edition appears.

Other users follow `TUTORIAL.md`.

## Maintenance

```sh
docker compose pull && docker compose up -d           # apply an update
docker compose stop && docker compose cp newspaper:/data ./backup && docker compose start
```

The backup holds password hashes, email addresses and push keys: store it safely.
Changing `JWT_SECRET` revokes every publishing token.

## Troubleshooting

| Symptom | Check |
|---|---|
| Container restarts | `docker compose logs newspaper` names the missing or invalid variable |
| No "Create an account" | `SMTP_HOST` is empty |
| No confirmation email | Logs for `mail failed`; spam folder. The same message shows if the account exists |
| Signed out right after sign-in | `PUBLIC_URL` is `https` but you are browsing over `http` |
| 401 when publishing | Address and token belong to different users, or the token was replaced |
| No notification option | HTTPS needed; on iPhone, open the home screen app |
