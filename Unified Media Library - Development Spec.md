# Unified Media Library — Development Specification

**Status:** Proposed v1 · **Research checked:** 3 December 2026  
**Release assumption:** Solo-built, English-first, noncommercial web portfolio. Working title: Unified Media Library.

## 1. Product and market

Give people who track several kinds of media one place to capture what they want to experience, resume current titles, and remember what they thought. The core loop is **search → save → track → rate or review → revisit or share**. A user can get value with an empty social graph.

| Benchmark | What exists | Design implication |
| --- | --- | --- |
| Backlog | All four types, episode progress, half stars, public/private spoiler reviews, imports and exports. | Four-way coverage alone offers little differentiation. Benchmark logging speed and portability. [Backlog](https://usebacklog.app/) |
| Catalogie and Atrium | Cross-media tracking with detailed progress or broad import coverage. | Validate a browser-first workflow and data quality before expanding scope. [Catalogie](https://catalogie.com/) · [Atrium](https://atriumlibrary.com/) |
| Letterboxd | Film diary with dated logging, ratings, reviews and lists. | Put the user's current state and review action on each title. [Letterboxd welcome](https://letterboxd.com/welcome/) |
| The StoryGraph | Reading wrap-ups and nuanced reading statistics. | Keep progress units specific to the medium and label aggregates clearly. [StoryGraph wrap-up](https://roadmap.thestorygraph.com/changelog/reading-wrap-up) |
| Backloggd | Game statuses, playthrough logs, platform detail and reviews. | Start with one game entry and preserve a path to later playthroughs. [Backloggd about](https://backloggd.com/about) |

**Product hypothesis.** A single “In progress” view and a fast, consistent save flow will make a mixed-media library worth keeping. Test with five people who consume at least three supported media types. Ask each to find two similarly named titles, save four mixed items, update progress and locate a review. Target four of five completing the flow unaided and a median under 30 seconds from opening search to saving a known title once signed in. Treat this as a usability check, not market validation.

**MVP.** Signed-in personal library, on-demand catalog search, typed media details, statuses, coarse or type-specific progress, half-star ratings, one editable text review per title, opt-in public reviews, and account export/deletion. A read-only synthetic demo makes the project explorable without signing in. Curate through the library and filters initially. Add named mixed-media lists afterward. Defer feeds, comments, follows, notifications, recommendation engines, native apps, bulk imports and repeated playthroughs.

## 2. Product rules

- Kinds are `movie`, `series`, `book`, `game`. Statuses are `planned`, `in_progress`, `completed`, `paused`, `dropped`. The write model accepts any status transition. Returning to completed sets a new completion timestamp. Leaving completed clears that timestamp and preserves progress, rating and review.
- Movies use status only. Series store an optional last-watched season and episode pair (season ≥ 0, episode ≥ 1) and display it as a bookmark. This supports specials and does not imply a complete episode history. Books use an optional integer percentage from 0 to 100, avoiding page counts that depend on edition. Games use optional cumulative minutes, integer ≥ 0, displayed as hours and minutes. Progress can be corrected and never changes status automatically.
- Store rating as nullable integer 1–10, rendered as 0.5–5 stars. Clearing a rating preserves the review. A review is plain text, 1–5,000 Unicode code points after trimming, with private/public visibility and a spoiler flag. Ratings are private in v1. Private is the default for reviews. Only the author can edit, remove or publish their review. Public review removal or unpublishing takes effect on the next request. Removing a library entry explicitly confirms removal of its rating and review.
- A public review shows the title, display handle, publication date and text after spoiler reveal when applicable. A spoiler response omits its body and preview until a separate user-triggered request. Sensitive reviews and session-bound responses use `Cache-Control: no-store`. Provide a public report action for abuse with sign-in required to submit. Give the operator a documented way to hide reported reviews immediately. Hidden reviews remain author-visible with status, and author updates never clear moderation state.
- An export contains the user's statuses, progress, ratings, reviews and stable app title references in versioned JSON, plus current display title and source link only where permitted. A confirmed account deletion removes reviews, library entries, sessions and owned records in a transaction, with documented backup expiration. Public and private records must honor the same deletion rule.

## 3. Metadata and release permissions

| Media | Provider and identifiers | Conditions and implementation |
| --- | --- | --- |
| Movies and series | TMDB, separate movie/TV namespaces. Search with their respective endpoints and pull details on save. | Developer use is free for noncommercial projects with attribution. Put the approved logo and required notice on a visibly linked Credits page: “This product uses the TMDB API but is not endorsed or certified by TMDB.” Seek a commercial license before commercial use. Verify the registered account's terms before enabling metadata retention or image handling. [TMDB FAQ](https://developer.themoviedb.org/docs/faq) · [Rate limiting](https://developer.themoviedb.org/docs/rate-limiting) |
| Books | Open Library Search API and work OLID. Treat edition OLID/ISBN as optional provenance for a selected edition later. | Identify the app with a contact-bearing User-Agent, register the use case per provider guidance, cache where appropriate and use demand-driven lookup. Published rate is 1 request/s by default or 3 request/s when identified. Internet Archive asserts no new rights over the database and notes possible existing rights. Use the Covers API for display only in v1 with a no-cover fallback. It has separate access restrictions. [API guidance](https://openlibrary.org/developers/api) · [Licensing](https://openlibrary.org/developers/licensing) · [Covers](https://openlibrary.org/dev/docs/api/covers) |
| Games | IGDB game ID, Twitch confidential application credentials and server-side app access token. | IGDB documents free noncommercial access under Twitch's agreement, local data caching, and a commercial partnership path with visible attribution. Credit IGDB on the Credits page and link to the source from title details. Provider limits list 4 requests/s and eight open requests. Verify accepted Twitch terms and permitted image use before publishing. [IGDB setup](https://api-docs.igdb.com/#account-creation) · [Limits](https://api-docs.igdb.com/#rate-limits) · [FAQ](https://api-docs.igdb.com/#faq) |
| Games fallback | RAWG API key and game ID. | Free plan advertises noncommercial use, a 20,000-request monthly quota and backlinks on pages displaying the data. Confirm applicable plan terms before enabling. Switch via an adapter and source-aware identity. [RAWG plans and terms](https://rawg.io/apidocs) |

For each provider, record the accepted terms date, enabled fields, ID retention, cache TTL and purging rules, cover display policy, attribution placement and export policy in `docs/provider-policy.md`. Keep the provider off in public environments until those settings are reviewed. Treat descriptive text, artwork and database records as separate rights questions. Store only explicitly permitted normalized fields. For permitted assets, use provider-hosted URLs with approved dimensions and origins when allowed. Default to placeholders if display permission is unresolved. Use original synthetic data and artwork in seed files, tests, demo screenshots and public fixtures. Keep real catalog dumps, cover binaries and credentials out of Git. Keep author-owned library data exportable if a provider is disabled. Preserve stable app item references and show “Metadata unavailable” if the display fields must be removed.

## 4. UX and interface

**Direction.** A compact editorial library with neutral surfaces, readable typography and one accent. Give cards a consistent cover area, title, medium badge, year and status. Use containment and neutral placeholders for missing or mismatched aspect ratios. A list view exposes creator and progress for scanning. Start with responsive dark and light tokens if both can pass contrast checks, otherwise ship one theme.

| Route | Layout and primary action |
| --- | --- |
| `/` | Continue shelf across all media, recently updated entries and Search/Add. Signed-out users can open the synthetic demo or sign in. |
| `/search` | Search with All, Movies, TV, Books, Games filters, local title matches and source-aware results. Show year and creator or platform when present. Primary action is Save. Represent empty, loading, and partial provider failure separately. |
| `/library` | Grid/list, type and status filters, title or recent sorting, all shareable via URL parameters without sharing underlying private data. Keep focus and scroll after a quick status edit. |
| `/titles/:id` | Cover, title, metadata and provenance. A prominent Track panel shows status, progress, rating and review. A separate public-review area keeps personal settings clear. |
| `/reviews/:id` | Public review permalink, spoiler reveal and report action. Return 404 for unavailable reviews. |
| `/settings`, `/credits` | Data export, account deletion, display handle and provider attribution. |

On mobile, place Library and Search in easy reach and use a sheet for quick edits with an explicit Save action for multi-field changes. On desktop, use a keyboard-accessible search control plus visible navigation. Announce async changes, preserve typed values after a failed save, and give actionable error text. Make status and ratings understandable without color. Use labelled rating controls with a clear option, visible focus, correct dialog focus return, 44 px primary touch targets, and real text for progress. Validate keyboard navigation, screen-reader names, 200% zoom and a 320 CSS px viewport against the applicable WCAG 2.2 AA criteria. [WCAG 2.2](https://www.w3.org/TR/WCAG22/)

## 5. Architecture and persistence

**Frontend.** React + TypeScript + Vite, React Router, TanStack Query, and CSS variables/modules. This account-centered interface needs interactive state and a small deployable bundle. Serve the compiled frontend and JSON API from the same Go container in v1, with hashed immutable assets and an uncached HTML shell. Serve the shell fallback only on known frontend routes. Revisit server rendering if public review indexing or rich page previews become priorities. [Vite guide](https://vite.dev/guide/)

**Backend.** Go modular monolith using `net/http`, `pgx`, sqlc, PostgreSQL and versioned SQL migrations. Split by catalog, library, reviews, identity and account lifecycle. Go owns authorization and provider integration. Use a fixture adapter that works without credentials. No separate queue or search cluster in MVP. PostgreSQL title search is sufficient initially, with trigram indexing when a measured query needs it. Keep external network waits outside write transactions. A scheduled maintenance command purges expired provider cache and sessions. Add a durable job table when imports or refreshes need background work, with unique job keys, bounded retries and leases.

```mermaid
flowchart LR
  Browser --> HTTPS[HTTPS ingress]
  HTTPS --> App[Go app and React assets]
  App --> DB[(PostgreSQL)]
  App --> Identity[OIDC provider]
  App --> Metadata[TMDB / Open Library / IGDB]
  App --> Logs[Logs and metrics]
```

| Table | Keys and invariants |
| --- | --- |
| `users`, `identities`, `sessions` | UUID user ID, unique normalized handle, unique identity by issuer + subject, hashed opaque session tokens, expiration and revocation. |
| `media_items`, `external_refs` | Stable UUID per title. Unique (provider, namespace, external_id), e.g. `tmdb/movie/123` vs `tmdb/tv/123`. Keep provenance, last verified time, and permitted metadata separately from user records. Multiple references may point to one item after an explicit verified mapping. |
| `library_entries` | Unique (user_id, media_id). Status, nullable rating, typed progress columns, timestamps, revision. Use checks for numeric bounds and paired episode values. Service validates progress kind. Index by (user_id, updated_at, id) for keyset paging. |
| `reviews`, `review_reports` | One review foreign-keyed to an owned entry with cascade on removal. Review has a stable public UUID, revision, visibility, spoiler, moderation state and publication timestamp. Reports capture reporter, reason and status with a uniqueness constraint per reporter/review. Public reads require both public visibility and a visible moderation state. |
| `provider_cache` | Per-provider cache keys and expiry where permitted. Cache writes never change user fields. Delete expired entries and clear cached assets or metadata on provider disable where required. |

**Identity.** Use a managed OIDC provider, Authorization Code with PKCE, and validate issuer, ID token audience, state and nonce. The callback creates a server-side session and sets a Secure, HttpOnly, SameSite=Lax cookie in deployed environments. Rotate session IDs on sign-in and revoke on sign-out. Require a CSRF token and validate Origin for cookie-authenticated writes, with the OIDC callback protected by its own state and nonce. Derive ownership from the session. Keep secrets server-side, limit request bodies and sign-in/search/write rates, and render review bodies as text. Avoid logging queries, review bodies, emails or credentials. Restrict outbound provider connections to known endpoints. Document provider, personal-data and public-review trust boundaries.

## 6. API and provider behavior

OpenAPI is the contract. Generate TypeScript types from it. Use JSON problem responses with `status`, stable `code`, optional `fieldErrors`, and `requestId`. Return 401 for missing authentication, 404 for missing or inaccessible private resources, 422 for invalid domain fields, 412 for stale revisions and 429 for application limits. Cap page size at 50. Library results use an opaque cursor keyed by selected sort, direction and ID tie-breaker. Client updates send `If-Match` with the latest revision on edits/deletes. The UI reloads on conflict and preserves the user's draft.

| Endpoint group | Contract |
| --- | --- |
| `GET /api/v1/search?q=&kind=` | Authenticated catalog lookup. The read-only demo uses a separate fixture-only route and data set with no write actions. Normalize and bound query to 2–120 characters, debounce in UI, return up to five stable suggestions per kind plus per-source outcomes `ok`, `unavailable` or `disabled`. Local saved catalog results remain searchable. No pagination for suggestions in MVP. |
| `GET /api/v1/titles/{id}` | Fetch normalized detail by internal ID. Limited signed-out access for demo or titles with a visible public review. Provider status and missing fields use explicit values. |
| `POST /api/v1/library` | Accept internal title ID or validated provider/kind/external ID. Resolve on the server. Materialize title/reference and insert planned entry atomically with uniqueness handling. First add returns 201. Repeat add returns 200 with the existing entry, preserving edits. |
| `GET /api/v1/library`, `GET/PATCH/DELETE /api/v1/library/{mediaId}` | Owner-only list, lookup, partial update and removal. PATCH distinguishes omitted fields from null. Return refreshed entry and revision on successful edits. |
| `GET/PUT/DELETE /api/v1/library/{mediaId}/review` | Owner-only review operations. Use `If-None-Match: *` for creation and current `If-Match` for mutations to existing reviews. |
| `GET /api/v1/reviews/{id}`, `GET /api/v1/reviews/{id}/body`, `POST /api/v1/reviews/{id}/reports` | Public projection, explicit spoiler reveal and authenticated report. Recheck visibility at every read, including body reveal. |
| `GET /api/v1/me/export`, `DELETE /api/v1/me` | Authenticated export and recently reauthenticated deletion. Stream bounded export from a consistent snapshot. |

Require current revision on entry and review mutations, returning 428 if a precondition is missing. A remote save already present in the local catalog can proceed without a provider call when its stored reference is still permitted.

Search runs local and enabled provider lookups concurrently with a shared 1.5-second deadline and per-provider sub-deadlines. Interleave results by kind and provider rank, prefer matching local records and deduplicate by external reference. Avoid automatic merges by title or year. Bound provider request budgets across replicas using shared PostgreSQL-backed quota accounting where needed and respect 429 backoff. Coalesce concurrent identical requests within each instance. Search can return HTTP 200 with partial results and source status. A selected remote item that cannot be resolved returns a retryable 503, leaving the library unchanged. For existing entries, edits remain independent of providers. Surface 429/5xx counters without using raw title queries as metric labels.

## 7. DevOps portfolio delivery

- **Local.** Docker Compose for Postgres and the app. Supply reproducible commands for start, migrate, seed, test and reset of local demo data. Use synthetic provider fixtures with the same contract as live adapters. Include non-secret sample configuration.
- **Hosted reference.** Terraform provisions AWS ECS Fargate, ECR, ALB with ACM TLS, private RDS PostgreSQL, Secrets Manager, CloudWatch, and networking. Start with one app task for the budget demo. Document the availability tradeoff and rehearse two-task rollout compatibility. Give RDS no public access. Document outbound internet routing for metadata and identity, including NAT cost if choosing private tasks. Set budgets and log retention before provisioning. Compare ALB, database, egress, NAT and logging in the AWS Pricing Calculator for the chosen region before applying. Preserve the local demo if the hosted estimate exceeds the project budget. [ECS Fargate](https://docs.aws.amazon.com/AmazonECS/latest/developerguide/AWS_Fargate.html) · [AWS Pricing Calculator](https://calculator.aws/)
- **Delivery.** Pull requests run Go tests, real Postgres integration tests, frontend lint/build and browser smoke tests. Validate Terraform and scan dependencies, image and secrets. Build a non-root image and publish by immutable digest. Use GitHub Actions OIDC for scoped deployment credentials. Run migrations as a one-off task before service update, using a migration lock and backwards-compatible schema changes. Promote the same image digest from staging, run smoke checks, and roll back to the prior digest on failure. Rehearse restoring a backup into a separate database. [GitHub AWS OIDC](https://docs.github.com/en/actions/how-tos/secure-your-work/security-harden-deployments/oidc-in-aws)
- **Operations.** Expose liveness and DB-backed readiness. Collect structured logs and request IDs, request rate, error rate, latency, provider budget/degradation, and DB pool saturation. Use CloudWatch dashboards and alerts with low-cardinality labels. At staging, target p95 under 300 ms for library reads and under 2 seconds for search under 10 concurrent synthetic users over five minutes, with no unexpected 5xx. Treat these as test targets. Record actual measurements and fixture/live conditions separately.
- **Portfolio evidence.** Publish a README with demo link, architecture diagram and local start steps. Keep decision records for monolith, identity, metadata policy and deployment. Show a short video that saves all four media, demonstrates provider failure with library writes still working, then rolls back a failed staging release. Publish redacted dashboard screenshots, load-test results, a restore drill with measured recovery time, and the hosted cost estimate.

## 8. Phases and acceptance criteria

| Phase | Deliverable | Exit criteria |
| --- | --- | --- |
| 0 · Feasibility | Provider policy matrix, fixture catalog, schema/API sketch, responsive wireframes. | Every provider has an explicit enable decision and documented retention, image and attribution rules. Synthetic fixtures include all four kinds, same-name titles, missing covers and an outage. |
| 1 · Vertical slice | Fixture-backed movie search, sign-in, save, library and status. | Fresh clone runs with documented commands. Saving the same title concurrently yields one internal item and one entry per user. A second user cannot read or change the first user's entry. A stale edit returns 412 and retains the draft in UI. |
| 2 · Four kinds | Movie/TV, book and game adapters, type-specific progress, library filters. | Save one title from each enabled provider and every kind in fixtures. Same-number TMDB movie/TV IDs remain distinct. With one provider down, healthy results and local records appear, and an existing entry can still be edited. Invalid progress returns 422. |
| 3 · Ratings, reviews and privacy | Half-stars, editing, spoiler masking, reports, export, deletion. | UI accepts 0.5 and 5 stars and offers a clear action. API accepts integer steps 1 and 10 and rejects 0, 11 and fractional values. An unrated review works. Private text and spoiler text stay out of public initial HTML/API payloads. Unpublishing or hiding blocks both public endpoints. Export round-trip parsing preserves user fields. Deletion revokes the session and removes public reads. |
| 4 · Hosted MVP | Infrastructure, release pipeline, monitoring, demo and runbook. | Staging deploy and simulated rollback complete. A separate restore recovers seeded records. Capture load results, review credits and real-provider permissions, and complete mobile/keyboard smoke checks. With credentials disabled, the read-only synthetic demo remains usable. |
| 5 · Optional expansion | Named mixed-media lists and one import format first. | Lists can contain all kinds and are private by default. Imports preview matches, flag ambiguous rows for manual choice, and can be retried without duplicates or silently replacing existing ratings/reviews. |

## 9. Codex workflow

1. Save this spec as `docs/spec.md`. Start a small `AGENTS.md` with repository commands, data fixture rules, where the API contract lives, and how to run only the relevant checks. Keep design decisions in short records when assumptions change.
2. Convert each phase into independently reviewable tickets. Deliver database, API and UI together where a vertical slice is useful. Commit migrations and contract changes with the feature. Use a separate branch or worktree for changes that can be developed independently.
3. Give Codex one ticket with the required behavior, acceptance checks, allowed scope and test commands. Add targeted cases for cross-user access, concurrent saves, partial provider failure and spoiler redaction because they can regress across layers. Prefer synthetic provider responses in CI.
4. Review generated diffs and test evidence before merging, especially privacy predicates, external calls, migration/rollback compatibility and credentials handling. Record actual evidence and outstanding checks in each PR. Keep deployment behind the repository's environment controls.

**First ticket to paste into Codex**

> Implement the fixture-backed movie search-to-library slice in Phase 1 of docs/spec.md. Start from a clean checkout and use the existing conventions if present. Add Go routes, PostgreSQL migrations, React search and library screens, and a local Compose setup. Use OIDC for hosted authentication and a clearly isolated test identity fixture for automated tests. Verify authenticated save, duplicate/concurrent save, owner-only reads and writes, status update and stale-revision handling. Document exact setup and verification commands. Use synthetic data. Leave live metadata adapters and hosted infrastructure for their own tickets.

**Release decisions still open.** Choose a product name, identity provider, AWS region and monthly spend cap before provisioning. Confirm account-specific provider terms and retention before enabling live data in the public demo. Decide whether to expand with lists or imports based on the usability sessions.

