-- Followed playlists (ADR 0020): a playlist friends keep on a service,
-- followed from Syncphony through one of the user's links, to see which of
-- its songs they have and add theirs to it.

-- +goose Up
CREATE TABLE followed_playlists (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- The link it's read, and added to, through.
    link_id     TEXT NOT NULL REFERENCES service_links (id) ON DELETE CASCADE,
    -- The playlist's ID on the link's service.
    playlist_id TEXT NOT NULL,
    -- Its name when last read, for listing without asking the service.
    name        TEXT NOT NULL,
    created_at  TIMESTAMP NOT NULL,
    UNIQUE (user_id, link_id, playlist_id)
);

-- +goose Down
DROP TABLE followed_playlists;
