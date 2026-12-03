# Run Shelf locally

Run `docker compose up --build -d` from the repository root. Open http://localhost:8080. Sign in through the loopback-only Dex fixture to track titles. The catalog is embedded in the binary, so a fresh database is already searchable. Saving a title materializes its catalog record. The local identity configuration supplies a synthetic user and must stay on loopback.

Run `docker compose run --rm migrate` to apply pending migrations. Run `docker compose run --rm app maintenance` to expire old sessions and login attempts. To reset **only this local Compose project's disposable data**, run `docker compose down -v`, then start again.

For source development use `npm ci --prefix web`, `npm run build --prefix web`, `sqlc generate`, `go test ./...` and `node scripts/check-foundation.mjs`. Set `TEST_DATABASE_URL` to a disposable PostgreSQL database for the integration suite. The test creates and drops its own schema. To run the service outside Compose, set `DATABASE_URL`, run `go run . migrate`, then `go run .`. Hosted identity uses `PUBLIC_ORIGIN`, `OIDC_ISSUER`, `OIDC_CLIENT_ID` and `OIDC_CLIENT_SECRET`. Register the callback at `/auth/callback`.

For browser checks, run `npx playwright install chromium` and `npx playwright test` in `web`. For the real Compose walkthrough, start the local stack, set `SHELF_COMPOSE_SMOKE=1`, then run `npx playwright test tests/compose.spec.ts`. This creates synthetic library data in the local fixture account. Optional `SHELF_EVIDENCE_DIR` records screenshots and video.
