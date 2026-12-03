# Shelf

Shelf brings movies, series, books, and games into one personal library. Its home screen answers a simple question: what was I in the middle of?

Run `docker compose up --build -d` and open the [local demo](http://localhost:8080/demo). To save and track your own test entries, choose **Sign in** on the home screen. The development stack uses a loopback-only synthetic identity and needs no provider accounts.

The app serves a React/TypeScript client and a Go JSON API from one container. PostgreSQL stores the catalog, library, sessions and reviews. Real metadata sources are disabled by default. See the [local setup](docs/local.md), [moderation guide](docs/moderation.md), [AWS release runbook and measured results](docs/operations.md), and [five-person study protocol](docs/usability.md).

Create private lists with any mix of movies, series, books and games. Import a Shelf v1 JSON file from Settings to preview matches, resolve ambiguous titles and add missing entries. Existing ratings and reviews survive repeated imports.

[Watch the local walkthrough](docs/evidence/shelf-walkthrough.webm) or [view the demo library](docs/evidence/demo-library.png). The recording exercises the synthetic OIDC sign-in, all four media types, progress, a spoiler reveal, private lists and import against PostgreSQL.

```mermaid
flowchart LR
  Browser --> App[Go service and React client]
  App --> DB[(PostgreSQL)]
  App --> Identity[OIDC provider]
  App --> Catalog[Enabled catalog providers]
```

| Start here | What it covers |
| --- | --- |
| [Development specification](docs/spec.md) | Product rules, architecture, privacy, and release criteria |
| [Delivery plan](docs/plan.md) | Reviewable tickets, dependencies, and first implementation handoff |
| [Wireframes](docs/wireframes.md) | Desktop and mobile search, save, and resume flows |
| [Storage design](docs/schema.md) | Ownership, concurrency, and deletion boundaries |
| [OpenAPI contract](api/openapi.json) | Search, library, tracking, reviews and account data |
| [Provider decisions](docs/provider-policy.md) | Permitted source usage and release decisions |
| [Synthetic catalog](fixtures/catalog.json) | Test titles, identity collisions, and an outage scenario |

See [AGENTS.md](AGENTS.md) for repository checks.
