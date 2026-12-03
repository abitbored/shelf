ALTER TABLE library_entries ADD COLUMN rating smallint CHECK(rating BETWEEN 1 AND 10);
ALTER VIEW entry_documents RENAME TO entry_progress_documents;
CREATE VIEW entry_documents AS SELECT c.user_id,c.media_id,c.updated_at,c.kind,c.title,c.status,
 c.doc || jsonb_build_object('rating',e.rating) AS doc FROM entry_progress_documents c JOIN library_entries e USING(user_id,media_id);

CREATE TABLE reviews (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), user_id uuid NOT NULL, media_id uuid NOT NULL,
 body text NOT NULL CHECK(char_length(body) BETWEEN 1 AND 5000), visibility text NOT NULL DEFAULT 'private' CHECK(visibility IN ('private','public')),
 spoiler boolean NOT NULL DEFAULT false, moderation text NOT NULL DEFAULT 'visible' CHECK(moderation IN ('visible','hidden')),
 published_at timestamptz, revision bigint NOT NULL DEFAULT 1, UNIQUE(user_id,media_id),
 FOREIGN KEY(user_id,media_id) REFERENCES library_entries ON DELETE CASCADE);
CREATE INDEX reviews_title_public ON reviews(media_id,published_at DESC) WHERE visibility='public' AND moderation='visible';
CREATE TABLE review_reports (review_id uuid REFERENCES reviews ON DELETE CASCADE, reporter_id uuid REFERENCES users ON DELETE CASCADE,
 reason text NOT NULL CHECK(char_length(reason) BETWEEN 1 AND 500), status text NOT NULL DEFAULT 'open',PRIMARY KEY(review_id,reporter_id));
CREATE VIEW owner_reviews AS SELECT user_id,media_id,id,jsonb_build_object('id',id,'body',body,'visibility',visibility,'spoiler',spoiler,
 'moderation',moderation,'publishedAt',published_at,'revision',revision) AS doc FROM reviews;
CREATE VIEW public_reviews AS SELECT r.id,r.media_id,r.published_at,r.body,
 jsonb_build_object('id',r.id,'mediaId',r.media_id,'title',coalesce(m.title,'Metadata unavailable'),'handle',u.handle,'publishedAt',r.published_at,'spoiler',r.spoiler)
 || CASE WHEN r.spoiler THEN '{}'::jsonb ELSE jsonb_build_object('body',r.body) END AS doc
 FROM reviews r JOIN users u ON u.id=r.user_id JOIN media_items m ON m.id=r.media_id WHERE r.visibility='public' AND r.moderation='visible';
CREATE OR REPLACE VIEW public_title_ids AS SELECT DISTINCT media_id FROM public_reviews;
