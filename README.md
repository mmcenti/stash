# Stash

<p align="center">
  <img src="docs/images/stash.jpeg" alt="Stash" width="600">
</p>

Stash is a self-hosted wishlist app for families and small groups. Owners sign in by email, build lists, and share an unlisted URL. Gift givers can mark items purchased without an account. Surprise Mode hides purchase status and buyer details from the owner by default.

The SvelteKit frontend is compiled and embedded in a single Go binary. Stash uses SQLite and runs migrations when it opens the database. Use one running instance per database.

If you enjoy Stash and would like to support its development, you can buy me a coffee. Support is entirely optional.

[![Buy me a coffee](https://img.shields.io/badge/Buy%20me%20a%20coffee-FFDD00?logo=buymeacoffee&logoColor=black)](https://buymeacoffee.com/mmcenti)

## Run with Docker Compose

```sh
cp .env.example .env
docker compose up --build -d
```

Set `ADMIN_EMAILS` in `.env` before starting and visit http://localhost:8080. In development with no email provider, run `docker compose logs -f stash` to find the sign-in link after requesting it. Use `localhost` for local HTTP; cookies always use the Secure attribute. The SQLite database lives in the `stash_data` named volume.

For production, set `APP_ENV=production`, set `PUBLIC_ORIGIN` to the HTTPS URL users will visit, and terminate HTTPS with a reverse proxy. Generate `SESSION_SIGNING_KEY` with `openssl rand -hex 32`. Choose one email configuration:

| Provider | Required settings |
| --- | --- |
| Resend | `EMAIL_FROM` from a verified domain and `RESEND_API_KEY` |
| SMTP | `EMAIL_FROM`, `SMTP_HOST`, `SMTP_USERNAME`, and `SMTP_PASSWORD`. `SMTP_PORT` defaults to 587 and uses STARTTLS. |

Production startup requires an email provider and a signing key of at least 32 bytes. Only development can print login links. A comma-separated `ADMIN_EMAILS` seeds the initial owners. The first address alone can access the admin dashboard; keep it first to retain access. The dashboard lists accounts and records sign-ins from this version onward (older sign-ins are not available). After signing in, existing owners can invite others from the dashboard. Removing an address from `ADMIN_EMAILS` does not revoke an existing account.

## Develop locally

Requires Go 1.26+, Node 24.19+, and npm. Install sqlc if changing queries or the database schema.

```sh
make setup
cp apps/api/.env.example apps/api/.env
# Edit ADMIN_EMAILS in apps/api/.env.
make dev
```

Vite runs on http://localhost:5173 and proxies API and sign-in traffic to Go on port 8080. Set `SMTP_ADDR` and `EMAIL_FROM` to use a loopback SMTP capture tool in native development.

```sh
make test
make bundle
APP_ENV=development ADMIN_EMAILS=you@example.com ./apps/api/dist/stash
```

The standalone binary serves the full app at http://localhost:8080 by default. Set `DATABASE_URL` to a writable SQLite file path. Run `stash migrate` to apply migrations separately. To make a schema change, add a numbered migration in `apps/api/db/migrations`, update the schema snapshot in `packages/db/schema.sql`, and run `make sqlc`.

## Deploy to Fly.io

Create a uniquely named app and a volume in the same region. The settings use one shared 256 MB machine and stop it when idle. The volume remains provisioned while the machine is stopped. Set `FLY_APP` in your local environment to your app name when running the commands below.

```sh
fly apps create YOUR_APP --org personal
fly volumes create stash_data --app YOUR_APP --region iad --size 1
fly secrets import --stage --app YOUR_APP < /secure/path/to/stash-secrets.env
fly deploy --app "$FLY_APP" --remote-only --ha=false
curl -fsS https://YOUR_APP.fly.dev/health
```

Include `PUBLIC_ORIGIN`, `ADMIN_EMAILS`, `SESSION_SIGNING_KEY`, `EMAIL_FROM`, and the chosen provider credentials in the Fly secrets file. For the manual deploy workflow, add `FLY_API_TOKEN`, `FLY_APP`, and `PUBLIC_ORIGIN` as GitHub Actions secrets in the production environment. The two `PUBLIC_ORIGIN` values should match. Keep periodic off-machine backups of SQLite with SQLite’s backup command or a stopped-volume snapshot. Fly mounts the data volume only on the app Machine, so migrations run there during startup.

For a custom hostname, add its Fly TLS certificate and publish the DNS records Fly provides. Set `PUBLIC_ORIGIN` in both Fly and GitHub Actions secrets to the custom HTTPS URL so sign-in links, browser requests, and deployment checks all use that hostname.

Anyone with the unlisted link can view the shared wishlist and mark or undo purchases. Regenerating the link immediately invalidates the previous URL. A signed-in owner preview follows the list’s Surprise Mode settings. The app stores purchase details in SQLite and shares order numbers only with the wishlist owner when both purchase visibility settings are enabled.

Each gift starts with a quantity of one. Gift givers can mark how many they bought and see how many are still available. Lowering the requested quantity keeps any purchases already recorded. Owners can restore a deleted item and its purchase history for 10 minutes. Expired deleted items are removed on startup or the next item deletion.

## License

MIT.
