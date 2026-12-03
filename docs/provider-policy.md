# Provider decisions

Decision recorded 3 December 2026. No account-specific agreement or acceptance date has been supplied. The settings below are the effective Phase 0 policy. The public demo and CI use original fixtures only.

| Source | Enable decision / accepted terms date | Retained fields and IDs | Cache / purge | Covers | Attribution and export |
| --- | --- | --- | --- | --- | --- |
| Shelf fixtures | Enabled for synthetic use / original project material | Fixture reference, kind, display fields and stable app UUID | Bundled versioned catalog | Original placeholder or absent | Label the demo synthetic. Fixture titles may appear in synthetic export examples. |
| TMDB | Disabled / unrecorded | None, including movie and TV IDs | TTL zero, purge source records on disable | Placeholder | Before enablement, add the approved logo and required notice to linked Credits. Omit source fields from export. |
| Open Library | Disabled / unrecorded | None, including work and edition OLIDs | TTL zero, purge source records on disable | Placeholder | Plan work-page provenance in title details and a Credits link. Omit source fields from export. |
| IGDB | Disabled / unrecorded | None, including game IDs | TTL zero, purge source records on disable | Placeholder | Plan IGDB credit and title-level source link. Omit source fields from export. |
| RAWG | Disabled fallback / unrecorded | None, including game IDs | TTL zero, purge source records on disable | Placeholder | Free plan requires a backlink wherever its data appears. Omit source fields from export. |

Before enabling a source, record the applicable agreement/version and actual acceptance date, field and ID allowlist, numeric cache TTL, purge procedure, image origin and sizes, attribution placement, and exportable fields. Verify TMDB registration for a noncommercial release, register the Open Library use case and identify outbound requests with a contact-bearing User-Agent, and review the Twitch agreement and IGDB image permissions. Assess RAWG separately if selected.

On withdrawal, stop lookups and writes, purge disallowed metadata, references and cache, then verify title rendering and export with the provider disabled. Keep the stable app UUID and every user-owned field. Display “Metadata unavailable” when display fields are removed. Resolve books by work and keep TMDB movie and TV namespaces distinct.

Sources: [TMDB FAQ](https://developer.themoviedb.org/docs/faq), [Open Library API](https://openlibrary.org/developers/api), [licensing](https://openlibrary.org/developers/licensing), [covers](https://openlibrary.org/dev/docs/api/covers), [IGDB documentation](https://api-docs.igdb.com/), [RAWG plans](https://rawg.io/apidocs).

## Adapter configuration

The Go adapters support TMDB, Open Library and IGDB. The public configuration keeps all three flags unset. After the operator records an approved field policy above, the corresponding server configuration is:

| Source | Enable flag | Server-only configuration | Normalized fields requested |
| --- | --- | --- | --- |
| TMDB | `SHELF_ENABLE_TMDB=true` | `TMDB_TOKEN` read-access token | Namespaced ID, title, release or first-air year, source link |
| Open Library | `SHELF_ENABLE_OPENLIBRARY=true` | `OPENLIBRARY_USER_AGENT` with app name and contact email | Work OLID, title, authors, first publication year, source link |
| IGDB | `SHELF_ENABLE_IGDB=true` | `TWITCH_CLIENT_ID`, `TWITCH_CLIENT_SECRET` | Game ID, name, release year, developers, platforms, source link |

Search responses are transient. Saving a selected title persists the listed fields. Enable a source only when its approved retention policy permits that projection. The adapters do not fetch cover art. Quotas and upstream retry delays are shared through PostgreSQL. The Twitch app token stays in process memory.

To withdraw a provider, quiesce every app replica, remove its enable flag, and restart the service. Startup removes the disabled provider's references and normalized display fields before serving requests. The stable media UUID and library entries survive this purge. Restore backups under the same configuration before exposing them to clients.

For a synthetic outage rehearsal, save one fixture game, then set `SHELF_FIXTURE_OUTAGE=fixture-games` on the app and restart. Search for “loom”. The saved game remains available from the local catalog; other remote-only fixture games become unavailable. Remove the flag to restore the fixture adapter.
