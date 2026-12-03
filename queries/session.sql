-- name: CurrentSession :one
SELECT s.user_id::text AS user_id,u.handle,s.csrf,s.authenticated_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE token_hash=$1 AND expires_at>now();
