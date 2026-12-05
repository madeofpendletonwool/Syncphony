// SPDX-License-Identifier: AGPL-3.0-only

package fake

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/madeofpendletonwool/syncphony/server/internal/provider"
)

// Shared playlists are friends' playlists the account can see by ID, as
// Spotify's are: one it collaborates on, and one it only follows. They're
// for following them from Syncphony (ADR 0020) in development.
const (
	SharedPlaylist   = "FakeFriendsPlaylist000"
	ReadOnlyPlaylist = "FakeReadOnlyPlaylist00"
)

var _ provider.PlaylistEditor = (*session)(nil)

// sharedSince is when the shared playlists' first songs were added.
var sharedSince = time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)

// sharedItems are a shared playlist's songs: a few of the library's, two
// of the dev Navidrome's sample songs (which the library hasn't), then
// whatever was added since.
func (s *session) sharedItems(id string) ([]provider.PlaylistItem, bool) {
	if id != SharedPlaylist && id != ReadOnlyPlaylist {
		return nil, false
	}
	var out []provider.PlaylistItem
	for i, n := range []int{0, 4, 8} {
		who := []string{"dana", "eli"}[i%2]
		out = append(out, provider.PlaylistItem{Track: s.track(library.tracks[n]), AddedBy: who, AddedAt: sharedSince.Add(time.Duration(i) * time.Hour)})
	}
	for i, m := range []struct{ id, title, artist, album string }{
		{"mirror-hello-hertz", "Hello Hertz", "Sine Wave Collective", "First Contact"},
		{"mirror-rolloff", "Rolloff", "The Square Roots", "Low Pass"},
	} {
		out = append(out, provider.PlaylistItem{
			Track: provider.Track{
				Ref:   provider.TrackRef{Provider: s.p.opts.ID, LinkID: s.link.ID, ID: m.id},
				Title: m.title, Artists: []provider.ArtistCredit{{Name: m.artist}}, Album: provider.AlbumCredit{Title: m.album},
				Duration: 20 * time.Second,
			},
			AddedBy: "dana", AddedAt: sharedSince.Add(time.Duration(3+i) * time.Hour),
		})
	}
	if id == SharedPlaylist {
		s.p.mu.Lock()
		out = append(out, s.p.added...)
		s.p.mu.Unlock()
	}
	return out, true
}

// PlaylistDetails implements provider.PlaylistEditor.
func (s *session) PlaylistDetails(ctx context.Context, id string) (provider.PlaylistDetails, error) {
	if err := s.begin(ctx); err != nil {
		return provider.PlaylistDetails{}, err
	}
	items, ok := s.sharedItems(id)
	if !ok {
		return provider.PlaylistDetails{}, fmt.Errorf("fake: playlist %q: %w", id, provider.ErrNotFound)
	}
	d := provider.PlaylistDetails{
		Playlist:    provider.Playlist{ID: id, Name: "Friends' Mix", Owner: "dana", TrackCount: len(items)},
		Description: "Everyone adds a song or two.",
		CanEdit:     id == SharedPlaylist,
		Account:     Username,
	}
	if id == ReadOnlyPlaylist {
		d.Name = "Dana's Favourites"
	}
	return d, nil
}

// PlaylistItems implements provider.PlaylistEditor, a few songs a page.
func (s *session) PlaylistItems(ctx context.Context, id, cursor string) (provider.Page[provider.PlaylistItem], error) {
	if err := s.begin(ctx); err != nil {
		return provider.Page[provider.PlaylistItem]{}, err
	}
	items, ok := s.sharedItems(id)
	if !ok {
		return provider.Page[provider.PlaylistItem]{}, fmt.Errorf("fake: playlist %q: %w", id, provider.ErrNotFound)
	}
	offset := 0
	if cursor != "" {
		n, err := strconv.Atoi(cursor)
		if err != nil || n < 0 {
			return provider.Page[provider.PlaylistItem]{}, fmt.Errorf("fake: bad cursor %q", cursor)
		}
		offset = n
	}
	var page provider.Page[provider.PlaylistItem]
	if window(&items, offset, playlistPageSize) {
		page.Next = strconv.Itoa(offset + playlistPageSize)
	}
	page.Items = items
	return page, nil
}

// AddToPlaylist implements provider.PlaylistEditor: the library's tracks,
// to the playlist the account collaborates on.
func (s *session) AddToPlaylist(ctx context.Context, id string, trackIDs []string) error {
	d, err := s.PlaylistDetails(ctx, id)
	if err != nil {
		return err
	}
	if !d.CanEdit {
		return fmt.Errorf("fake: playlist %q: %w", id, provider.ErrForbidden)
	}
	var add []provider.PlaylistItem
	for _, tid := range trackIDs {
		t, ok := get[*track](library, tid)
		if !ok {
			return fmt.Errorf("fake: track %q: %w", tid, provider.ErrNotFound)
		}
		add = append(add, provider.PlaylistItem{Track: s.track(t), AddedBy: Username, AddedAt: s.p.opts.Now()})
	}
	s.p.mu.Lock()
	s.p.added = append(s.p.added, add...)
	s.p.mu.Unlock()
	return nil
}
