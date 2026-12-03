# Working in Shelf

Use the product rules in `docs/spec.md` and take one ticket from `docs/plan.md` at a time. The root specification is the original handoff. Use `docs/spec.md` for subsequent approved revisions. Document changes to design assumptions alongside the relevant ticket.

The HTTP contract lives in `api/openapi.json`. Extend it with each vertical slice and generate TypeScript types from it when the client exists. Commit migrations with their consuming changes. Use synthetic catalog data in tests, screenshots and the demo. Keep provider credentials, real catalog data and downloaded covers out of Git.

From the repository root, run `node scripts/check-foundation.mjs`, `go test ./...`, and `npm run build --prefix web`. Set TEST_DATABASE_URL to a disposable PostgreSQL database to exercise the integration suite. Run `npx playwright test` from web after installing Chromium. See docs/local.md for migrations and startup. Record exact commands and results with each implementation ticket. Review authorization, stale writes and provider failure at the database, API and browser boundaries relevant to the change.
