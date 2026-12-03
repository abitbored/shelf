# Working in Shelf

Use the product rules in `docs/spec.md` and take one ticket from `docs/plan.md` at a time. The root specification is the original handoff. Use `docs/spec.md` for subsequent approved revisions. Document changes to design assumptions alongside the relevant ticket.

The HTTP contract lives in `api/openapi.json`. Extend it with each vertical slice and generate TypeScript types from it when the client exists. Commit migrations with their consuming changes. Use synthetic catalog data in tests, screenshots and the demo. Keep provider credentials, real catalog data and downloaded covers out of Git.

From the repository root, run `node scripts/check-foundation.mjs` to verify the Phase 0 artifacts. Runtime, migration and browser commands arrive with the first runnable slice. Record exact commands and results with each implementation ticket. Review authorization, stale writes and provider failure at the database, API and browser boundaries relevant to the change.
