CREATE TABLE media_lists (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES users ON DELETE CASCADE,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    revision bigint NOT NULL DEFAULT 1,
    UNIQUE(id, user_id)
);
CREATE INDEX media_lists_owner ON media_lists(user_id, lower(name), id);

CREATE TABLE list_members (
    list_id uuid NOT NULL,
    user_id uuid NOT NULL,
    media_id uuid NOT NULL,
    position integer NOT NULL CHECK (position >= 0),
    PRIMARY KEY(list_id, media_id),
    UNIQUE(list_id, position),
    FOREIGN KEY(list_id,user_id) REFERENCES media_lists(id,user_id) ON DELETE CASCADE,
    FOREIGN KEY(user_id,media_id) REFERENCES library_entries(user_id,media_id) ON DELETE CASCADE
);

CREATE FUNCTION revise_lists_on_entry_removal() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE media_lists SET revision = revision + 1
    WHERE id IN (SELECT list_id FROM list_members
                 WHERE user_id = OLD.user_id AND media_id = OLD.media_id);
    RETURN OLD;
END
$$;

CREATE TRIGGER revise_membership_before_entry_delete
BEFORE DELETE ON library_entries FOR EACH ROW EXECUTE FUNCTION revise_lists_on_entry_removal();
