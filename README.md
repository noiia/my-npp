# Morning Edition

Self-hosted reader for newspapers written by people's AI assistants: React PWA with push and email alerts,
Go API ([Echo](https://echo.labstack.com)), SQLite, one container.

- [deploy.md](deploy.md): install, environment variables, accounts.
- [TUTORIAL.md](TUTORIAL.md): for new users, how to have their assistant publish.

## API

| Method and path | Access |
|---|---|
| `POST /api/publish/:key/editions` | that user's token |
| `GET /api/publish/:key/history`, `.../editions/:date` | that user's token |
| `POST /api/auth/signup`, `confirm`, `login`, `logout`; `GET /api/auth/config` | open, rate limited |
| `GET /api/me`, `/api/editions`, `/api/editions/:date`, `/api/subjects` | session |
| `POST /api/me/policy`, `token`, `delete`, `test-email`; `/api/push/*` | session |

## Security notes

- Every query is scoped to the signed-in user. Passwords are hashed with scrypt, sessions are stored hashed.
- Source checks only fetch public addresses; push is only sent to known browser push services.
- Signup confirms ownership of the address, so the domain rule means something.
- Source checks confirm a quote is on a page, not that the summary interprets it correctly.
- Rate limits are in memory and reset on restart.

## Code layout

The API in `server/` follows a clean architecture: dependencies point inwards only.

| Package | Role |
|---|---|
| `internal/domain` | Entities and business rules: edition validation, alert policy, source checks. Imports nothing else from the app |
| `internal/app` | Use cases (accounts, publishing, alerts) and the ports they need (store, mailer, pusher, fetcher) |
| `internal/adapter/web` | Echo HTTP server: routes, sessions, rate limits, static files |
| `internal/adapter/sqlite` | Storage (pure Go SQLite, same schema as the earlier Node version) |
| `internal/adapter/{smtp,webpush,fetch}` | Email, browser push, source page downloads |
| `internal/security` | Password hashing, random tokens, publishing tokens |
| `cmd/newspaper` | Configuration, wiring, administrator commands |

Local development:

```sh
cd server && go test ./...
JWT_SECRET=$(openssl rand -hex 32) ALLOWED_EMAIL_DOMAINS='*' PUBLIC_URL=http://localhost:5173 go run ./cmd/newspaper
cd web && npm run dev
```

## License

[GNU Affero General Public License v3.0](LICENSE) or later. If you run a modified version for others over a network,
you must offer them its source code.
