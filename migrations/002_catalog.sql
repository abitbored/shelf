CREATE TABLE provider_budgets (
    provider text PRIMARY KEY,
    next_at timestamptz NOT NULL
);

ALTER TABLE media_items ADD COLUMN metadata_provider text;
ALTER TABLE media_items ADD COLUMN platform text;
ALTER TABLE media_items ADD COLUMN source_url text;

UPDATE media_items m
SET metadata_provider = x.provider
FROM external_refs x
WHERE x.media_id = m.id;

CREATE INDEX external_refs_media ON external_refs(media_id);

-- Phase 3 replaces this view with the public, moderation-visible review predicate.
CREATE VIEW public_title_ids AS SELECT id AS media_id FROM media_items WHERE false;
