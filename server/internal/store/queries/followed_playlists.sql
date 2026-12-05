-- Followed playlists (ADR 0020).

-- name: CreateFollowedPlaylist :one
INSERT INTO followed_playlists (id, user_id, link_id, playlist_id, name, created_at)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: GetFollowedPlaylist :one
SELECT * FROM followed_playlists WHERE id = ?;

-- name: FindFollowedPlaylist :one
SELECT * FROM followed_playlists WHERE user_id = ? AND link_id = ? AND playlist_id = ?;

-- name: ListFollowedPlaylists :many
SELECT followed_playlists.*, service_links.provider
FROM followed_playlists
JOIN service_links ON service_links.id = followed_playlists.link_id
WHERE followed_playlists.user_id = ?
ORDER BY followed_playlists.created_at DESC, followed_playlists.id DESC;

-- name: RenameFollowedPlaylist :exec
UPDATE followed_playlists SET name = ? WHERE id = ?;

-- name: DeleteFollowedPlaylist :exec
DELETE FROM followed_playlists WHERE id = ?;
