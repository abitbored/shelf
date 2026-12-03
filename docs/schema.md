# PostgreSQL storage sketch

| Relation | Keys and invariants |
| --- | --- |
| users | UUID primary key, unique normalized handle |
| identities | Unique (issuer, subject), user FK with cascade |
| sessions | Unique hashed opaque token, user FK with cascade, expiry and revocation |
| media_items | Stable UUID primary key and immutable kind. Survives removal of provider metadata. |
| external_refs | Unique (provider, namespace, external_id), media FK, provenance and verified time. Store permitted display fields with their source so they can be purged independently. |
| library_entries | Unique (user_id, media_id), user FK with cascade, status, rating, typed progress, completion and update timestamps, integer revision |
| reviews | Unique entry FK with cascade, stable public UUID, revision, trimmed body, spoiler, visibility, moderation and publication timestamp |
| review_reports | Review and reporter FKs with cascade, unique (reporter, review), reason and status |
| provider_cache | Composite provider/cache key, expiry index. Contents follow the provider field allowlist. |

**Saving.** Resolve an existing permitted reference locally. Fetch remote details outside a write transaction if needed. In one transaction, serialize materialization for the external key, recheck the unique reference, create or reuse its app item, then insert the owned entry with conflict handling. Return the existing entry untouched on repeat save. A failed resolution writes nothing. Title/year equality never establishes identity.

**Editing.** Derive the user from the session. Match owner, media ID and revision in the update; increment revision on success. Distinguish inaccessible (404), stale (412), and missing precondition (428). Use the sort key plus app ID as a stable cursor; index recent order on (user_id, updated_at, media_id).

**Domain checks.** Constrain status to the five spec values and rating to null or integer 1–10. Require both episode fields together, season ≥ 0 and episode ≥ 1. Bound book percentage to integer 0–100 and game minutes to a nonnegative integer. Validate progress against item kind in the service. Entering completed sets a timestamp, leaving clears it, and editing an already completed entry preserves it.

**Public reads.** Both review lookup and spoiler reveal require public visibility and visible moderation state at request time. Suppress spoiler body and preview in initial responses. Author edits preserve moderation state. Delete the account and owned records in one transaction after recent reauthentication. Export from a consistent snapshot with source-policy filtering.
