ALTER TABLE library_entries
  ADD COLUMN season integer CHECK (season >= 0),
  ADD COLUMN episode integer CHECK (episode >= 1),
  ADD COLUMN percent integer CHECK (percent BETWEEN 0 AND 100),
  ADD COLUMN minutes integer CHECK (minutes >= 0),
  ADD CHECK ((season IS NULL) = (episode IS NULL));
ALTER VIEW entry_documents RENAME TO entry_core_documents;
CREATE VIEW entry_documents AS SELECT c.user_id,c.media_id,c.updated_at,c.kind,c.title,c.status,
 c.doc || jsonb_build_object('season',e.season,'episode',e.episode,'percent',e.percent,'minutes',e.minutes) AS doc
 FROM entry_core_documents c JOIN library_entries e USING(user_id,media_id);
