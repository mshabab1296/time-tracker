# TimeTracker

Organization-based time tracking for teams: projects, tags, timers, and timesheet reporting.

## Prerequisites

- Go 1.25+
- Node.js 20+ and pnpm
- Docker with Docker Compose

## Run locally

1. Copy `.env.example` to `.env`.
2. Start PostgreSQL and local email capture: `docker compose -f deploy/compose/compose.yaml up -d`.
3. From the repository root in PowerShell, run `./scripts/dev-api.ps1`. It reads `DATABASE_URL` from the environment or the root `.env`, applies pending migrations to the local database, then starts the API. Use `./scripts/dev-api.ps1 -MigrateOnly` to apply migrations without starting the API.
4. In `apps/web`, run `pnpm install` then `pnpm dev`.

For a local webhook test with a public API tunnel, set `VITE_PUBLIC_API_ORIGIN` in `apps/web/.env.development.local` to the tunnel's HTTPS origin and restart the web dev server. The Jira Settings page will then display a complete callback URL. This setting is optional in same-origin deployments.

The local launcher accepts only a localhost PostgreSQL URL. Production migrations run separately with the migration-owner credential before the API is deployed; see [operations](docs/operations.md).

Health endpoints: `http://localhost:8080/health/live` and `http://localhost:8080/health/ready`.
For local verification and password-reset messages, open Mailpit at `http://localhost:8025`.

Production deployments must use HTTPS and set `COOKIE_SECURE=true`.

## Production email

The API supports any SMTP server offering PLAIN authentication over TLS, as well as Amazon SES. Local Mailpit continues to work with the defaults in `.env.example`.

For example, to use Gmail on a VPS, set the following environment variables on the production API:

```dotenv
EMAIL_PROVIDER=smtp
SMTP_ADDRESS=smtp.gmail.com:587
SMTP_TLS=true
SMTP_USERNAME=your-account@gmail.com
SMTP_PASSWORD=<google-app-password>
EMAIL_FROM=your-account@gmail.com
WEB_BASE_URL=https://yourdomain.com
COOKIE_SECURE=true
```

Use a dedicated Gmail account with 2-Step Verification enabled and an app password (not the account password). Keep the password in the deployment's private environment or secret store, never in Git. The SMTP provider must authorize the configured sender address, and the VPS must allow outbound connections to the SMTP port.

`SMTP_TLS=true` requires STARTTLS and verifies the server certificate; on port 465 it uses implicit TLS instead. Both SMTP credentials must be supplied together and authentication is rejected without TLS. For SES, use `EMAIL_PROVIDER=ses`, `AWS_REGION`, an authorized `EMAIL_FROM`, and AWS credentials instead.

## Import a Quidlo timesheet

After applying migrations, sign in as an organization Admin and open **Entries → Import timesheet**. Upload the Quidlo XLSX export, review the row count and sample, map each person to a member and review existing or new projects, then import. The importer skips Quidlo total and month rows and stores dated durations without inventing start or end times. Imported work appears in Tracker totals, Entries, Reports, and report downloads. Recent import batches can be removed from the same dialog. For each source tag, select a workspace tag, create one with the source name, or choose Ignore. Names match automatically regardless of case.

## Layout

```text
apps/api          Go API
apps/web          React + TypeScript application
db/migrations     PostgreSQL migrations
deploy/compose    Local Docker Compose environment
docs              Requirements and design documents
```
