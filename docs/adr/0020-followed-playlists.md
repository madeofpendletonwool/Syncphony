# ADR 0020: Following friends' Spotify playlists

- **Status:** proposed
- **Date:** 2026-12-05
- **Issue:** MAD-813 (the first piece of it)

## Context

Friends keep a shared playlist on Spotify that everyone adds songs to. A Syncphony user whose music is on Navidrome wants to take part without using Spotify. They want to see the playlist, know which of its songs their own library is missing (so they can get them), and add songs from their library so that friends see them on Spotify.

Syncphony's own playlists (ADR 0016) live on the server. This feature is different: the playlist stays on Spotify and Syncphony only reads and writes it.

Spotify lets only collaborators change a playlist, so some Spotify account has to make the change. The Web API is not an option. Development-mode apps need a Premium owner and are capped at 5 users, and users can't sign into ours anyway (ADR 0004). The device-paired streaming login (ADR 0004) already reads playlists through Spotify's own playlist service. The Spotify apps add songs through that same service.

## Decision

**Follow a playlist through a Spotify link of your own.** The user links a Spotify account, typically a free "bot" account made just for this, and accepts the playlist's collaborator invite with it. They then paste the playlist's share link into Syncphony. A row in `followed_playlists` records which playlist is followed and through which link. The songs themselves are read from Spotify each time the page is opened; Syncphony keeps no copy of them.

**A new optional session interface, `provider.PlaylistEditor`:**
- `PlaylistDetails`: the name, owner and description, whether this account can add songs (from the playlist service's `capabilities.can_edit_items`), and the account's username.
- `PlaylistItems`: songs in order, with who added each and when, read from the playlist items' attributes.
- `AddToPlaylist`: one `ListChanges` with an `ADD` op that appends the tracks at the end (`add_last`). It is POSTed to `/playlist/v2/playlist/{id}/changes`, as the Spotify apps do. The request is never retried, because Spotify may already have made the change. A refusal maps to `provider.ErrForbidden`.

Link sessions pass the interface through, as they do `Collection` (`ErrUnsupported` when absent). The Spotify streaming backend now also reads each track's ISRC from Spotify's own metadata. The Web API stopped returning ISRCs, but this metadata still has them, and they make matching exact.

**What you have** comes from the library index (`internal/library`, ADR 0017). A song counts as had if any of its artists plus its title, or its ISRC, is in the index. Songs you don't have show as *Missing*, with a link to search for them.

**Adding a song.** A track from Spotify is added as it is. A track from another service, usually the user's Navidrome, is matched first with `match.Catalog`. That search tries the ISRC (`isrc:` query), then title and artist, then title alone. It uses the same strict scoring as fallback playback (ADR 0006): no live versions, remixes or near-misses. Unlike `match.On`, it doesn't ask whether Spotify will *play* the track, because a key request for every candidate would trip Spotify's throttle and adding a song to a playlist doesn't need playback. The song is refused if:
- there's no match (`no_match`, 422),
- the playlist already has the track (`already_added`, 409),
- or the account can't change the playlist (`cant_edit`, 403, with a hint to accept the invite).

**API:** `GET/POST /followed-playlists`, `GET/DELETE /followed-playlists/{id}`, `POST /followed-playlists/{id}/songs`. Followed playlists are private to whoever follows them. Reading stops after 2000 songs.

**Development.** With `SYNCPHONY_FAKE_PROVIDER` and no Spotify credentials, a fake provider with the ID `spotify` is registered. It has a playlist the account collaborates on (`FakeFriendsPlaylist000`) and one it only follows (`FakeReadOnlyPlaylist00`).

## Consequences

- Taking part costs a Spotify account, but not Premium, provided Spotify's access point accepts a free account's login through the device pairing. That is unverified. Free Spotify desktop apps log in the same way, so it's expected to work, but the first live run will tell. If it doesn't work, the bot account needs Premium (or a family-plan seat).
- Writing through the unofficial playlist service carries ADR 0004's risk: Spotify can change it. `TestLivePlaylistEdit` (set `SPOTIFY_LIVE_PLAYLIST`) checks it against the real service.
- Songs added from Syncphony show on Spotify as added by the bot account, so name it something friends recognize.
- A free bot account can't stream, so its link is no use for queueing Spotify songs into rooms. It's for following only.
- Not done yet: remembering a manual "that's the same song" for fuzzy misses, queueing the Navidrome copies of a followed playlist's songs, and removing songs.
