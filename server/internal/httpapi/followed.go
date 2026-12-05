// SPDX-License-Identifier: AGPL-3.0-only

package httpapi

import (
	"context"
	"errors"

	"github.com/madeofpendletonwool/syncphony/server/internal/followed"
)

// Playlists followed on a service (ADR 0020).

// ErrNoFollowing is following playlists on a server without the service.
var ErrNoFollowing = errors.New("following playlists isn't set up on this server")

// followedURL is where a followed playlist opens on its service.
func followedURL(providerID, playlistID string) string {
	if providerID == "spotify" {
		return "https://open.spotify.com/playlist/" + playlistID
	}
	return ""
}

func toFollowedSummary(f followed.Summary) FollowedPlaylistSummary {
	return FollowedPlaylistSummary{
		Id: f.ID, LinkId: f.LinkID, Provider: f.Provider, PlaylistId: f.PlaylistID, Name: f.Name,
		Url: followedURL(f.Provider, f.PlaylistID), CreatedAt: f.CreatedAt,
	}
}

func (s *Server) followedUser(ctx context.Context) (string, error) {
	if s.Followed == nil {
		return "", ErrNoFollowing
	}
	u, err := member(ctx)
	if err != nil {
		return "", err
	}
	return u.ID, nil
}

// ListFollowedPlaylists lists the playlists the caller follows.
func (s *Server) ListFollowedPlaylists(ctx context.Context, _ ListFollowedPlaylistsRequestObject) (ListFollowedPlaylistsResponseObject, error) {
	userID, err := s.followedUser(ctx)
	if err != nil {
		return nil, err
	}
	fs, err := s.Followed.List(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make(ListFollowedPlaylists200JSONResponse, len(fs))
	for i, f := range fs {
		out[i] = toFollowedSummary(f)
	}
	return out, nil
}

// FollowPlaylist follows a playlist by its link.
func (s *Server) FollowPlaylist(ctx context.Context, req FollowPlaylistRequestObject) (FollowPlaylistResponseObject, error) {
	userID, err := s.followedUser(ctx)
	if err != nil {
		return nil, err
	}
	f, err := s.Followed.Follow(ctx, userID, req.Body.Url, deref(req.Body.LinkId))
	if err != nil {
		return nil, err
	}
	return FollowPlaylist201JSONResponse(toFollowedSummary(f)), nil
}

// GetFollowedPlaylist reads a followed playlist from its service.
func (s *Server) GetFollowedPlaylist(ctx context.Context, req GetFollowedPlaylistRequestObject) (GetFollowedPlaylistResponseObject, error) {
	userID, err := s.followedUser(ctx)
	if err != nil {
		return nil, err
	}
	p, err := s.Followed.Get(ctx, userID, req.FollowedId)
	if err != nil {
		return nil, err
	}
	sum := toFollowedSummary(p.Summary)
	out := FollowedPlaylist{
		Id: sum.Id, LinkId: sum.LinkId, Provider: sum.Provider, PlaylistId: sum.PlaylistId, Name: sum.Name, Url: sum.Url, CreatedAt: sum.CreatedAt,
		Owner: p.Details.Owner, CanEdit: p.Details.CanEdit, Account: p.Details.Account,
		SongCount: p.Details.TrackCount, Truncated: p.Truncated,
		Library: FollowedLibrary{Links: p.Library.Links, Songs: p.Library.Songs, Building: p.Library.Building},
		Songs:   make([]FollowedSong, len(p.Songs)),
	}
	if p.Details.Description != "" {
		out.Description = ptr(p.Details.Description)
	}
	if p.Details.Artwork != "" {
		out.Artwork = ptr(string(p.Details.Artwork))
	}
	for i, song := range p.Songs {
		fs := FollowedSong{Track: toTrackResult(song.Track), InLibrary: song.InLibrary, Mine: song.Mine}
		if song.AddedBy != "" {
			fs.AddedBy = ptr(song.AddedBy)
		}
		if !song.AddedAt.IsZero() {
			fs.AddedAt = ptr(song.AddedAt)
		}
		out.Songs[i] = fs
	}
	return GetFollowedPlaylist200JSONResponse(out), nil
}

// UnfollowPlaylist stops following a playlist.
func (s *Server) UnfollowPlaylist(ctx context.Context, req UnfollowPlaylistRequestObject) (UnfollowPlaylistResponseObject, error) {
	userID, err := s.followedUser(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.Followed.Unfollow(ctx, userID, req.FollowedId); err != nil {
		return nil, err
	}
	return UnfollowPlaylist204Response{}, nil
}

// AddFollowedPlaylistSong adds a song to a followed playlist, on its
// service.
func (s *Server) AddFollowedPlaylistSong(ctx context.Context, req AddFollowedPlaylistSongRequestObject) (AddFollowedPlaylistSongResponseObject, error) {
	userID, err := s.followedUser(ctx)
	if err != nil {
		return nil, err
	}
	added, err := s.Followed.Add(ctx, userID, req.FollowedId, followed.SongRef{LinkID: req.Body.LinkId, TrackID: req.Body.TrackId})
	if err != nil {
		return nil, err
	}
	return AddFollowedPlaylistSong201JSONResponse{Track: toTrackResult(added.Track), Matched: added.Matched}, nil
}
