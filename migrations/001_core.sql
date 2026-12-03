CREATE TABLE users (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), handle text NOT NULL UNIQUE);
CREATE TABLE identities (issuer text NOT NULL, subject text NOT NULL, user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE, PRIMARY KEY(issuer,subject));
CREATE TABLE sessions (token_hash bytea PRIMARY KEY, user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE, csrf text NOT NULL, authenticated_at timestamptz NOT NULL, expires_at timestamptz NOT NULL);
CREATE TABLE login_attempts (state_hash bytea PRIMARY KEY, nonce text NOT NULL, verifier text NOT NULL, expires_at timestamptz NOT NULL);
CREATE TABLE media_items (id uuid PRIMARY KEY DEFAULT gen_random_uuid(), kind text NOT NULL CHECK(kind IN ('movie','series','book','game')), title text, creator text, year integer);
CREATE TABLE external_refs (provider text NOT NULL, namespace text NOT NULL, external_id text NOT NULL, media_id uuid NOT NULL REFERENCES media_items, verified_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(provider,namespace,external_id));
CREATE TABLE library_entries (user_id uuid REFERENCES users ON DELETE CASCADE, media_id uuid REFERENCES media_items, status text NOT NULL DEFAULT 'planned' CHECK(status IN ('planned','in_progress','completed','paused','dropped')), revision bigint NOT NULL DEFAULT 1, completed_at timestamptz, updated_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(user_id,media_id));
CREATE INDEX library_recent ON library_entries(user_id,updated_at DESC,media_id DESC);
CREATE VIEW entry_documents AS SELECT e.user_id,e.media_id,e.updated_at,m.kind,m.title,e.status,
 jsonb_build_object('mediaId',m.id,'title',coalesce(m.title,'Metadata unavailable'),'kind',m.kind,'creator',m.creator,'year',m.year,'status',e.status,'revision',e.revision,'completedAt',e.completed_at) AS doc
 FROM library_entries e JOIN media_items m ON m.id=e.media_id;
