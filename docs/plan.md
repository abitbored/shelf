# Delivery plan

| Phase | Reviewable tickets in delivery order | Exit evidence |
| --- | --- | --- |
| 0 · Foundation | Preserve the spec; record provider decisions; sketch storage, HTTP and responsive flows; prepare catalog scenarios; publish the public repository. | Foundation check passes and the remote main commit matches the local commit. |
| 1 · Movie slice | Implement the fixture movie slice below; complete hosted OIDC configuration and verify sign-in/sign-out. | Clean-clone run, real Postgres concurrency and ownership checks, browser save and conflict recovery. |
| 2 · Four media | Implement typed progress and validation; add provider adapters with partial results and quota handling; deliver Continue shelf and filterable grid/list library. | All four fixture kinds save, namespace collisions stay distinct, invalid progress returns 422 and existing entries remain editable during outage. Verify live sources only after policy clearance. |
| 3 · Reviews and accounts | Add half-star ratings and private review editing; add public projections, spoiler reveal, reporting and moderation; deliver consistent export and confirmed deletion. | Boundary ratings and unrated reviews pass. Initial payloads exclude spoiler/private text. Unpublishing and moderation block both reads. Export preserves user data and deletion ends sessions and public access. |
| 4 · Release | Deliver fixture-only demo, credits and accessibility checks; run usability study; prepare budgeted AWS infrastructure and release pipeline; rehearse rollout, rollback and restore. | Record five-person usability results, staging load and recovery measurements, credits review, mobile/keyboard smoke results, cost estimate, runbook and portfolio evidence. |
| 5 · Optional | Decide priority from usability sessions; scope private mixed lists and one previewable import format as separate tickets. | All kinds fit a list; ambiguous matches require a choice and retries preserve existing entries and reviews. |

## First implementation ticket · fixture movie search to library

**Outcome.** A signed-in user searches for “Loom”, distinguishes two movies by year and creator, saves one, finds it in their library and changes its status.

**Scope.** Deliver Compose, Go HTTP service, PostgreSQL migrations and sqlc queries, OpenAPI-derived TypeScript types, React search/library screens, and a fixture adapter. Use a managed OIDC code flow with PKCE and server-side sessions. Select the provider before hosted integration. Keep automated test identity isolated from deployable authentication. Include CSRF/origin validation for authenticated writes. Keep live providers and AWS work in their scheduled tickets.

**Acceptance checks**

1. Start, migrate and seed from a fresh checkout using documented commands. Verify anonymous private requests return 401.
2. Save a fixture movie. First add returns 201, repeated add returns 200 and preserves edits. Race two requests against real PostgreSQL and verify one item, one reference and one owned entry.
3. A second user may save the same movie independently. Reading or patching the first user's private entry yields 404 when the second user has no entry of their own.
4. Exercise all status transitions and completion timestamp rules. Missing revision returns 428; stale revision returns 412. The browser reloads the current record and retains the draft.
5. Verify the clean-clone setup, Go unit and PostgreSQL integration suites, frontend lint/build and browser smoke suite. Add exact runnable commands with the toolchain and attach results to the change.

**Release decisions.** Choose the OIDC service for Phase 1, resolve provider agreements before public enablement, and choose an AWS region and monthly cap before provisioning. Target four of five usability participants completing the mixed-media flow unaided and median known-title save time below 30 seconds.
