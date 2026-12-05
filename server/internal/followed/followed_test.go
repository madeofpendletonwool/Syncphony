// SPDX-License-Identifier: AGPL-3.0-only

package followed_test

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/madeofpendletonwool/syncphony/server/internal/followed"
	"github.com/madeofpendletonwool/syncphony/server/internal/library"
	"github.com/madeofpendletonwool/syncphony/server/internal/provider"
	"github.com/madeofpendletonwool/syncphony/server/internal/store"
)

const playlistID = "2Yv7B89HIceTIPI7MGdoAC"

func TestParseRef(t *testing.T) {
	for _, in := range []string{
		"https://open.spotify.com/playlist/2Yv7B89HIceTIPI7MGdoAC?si=Yq-PiJQTSMmvNcneeLfZjw&pt=477e",
		"open.spotify.com/intl-de/playlist/2Yv7B89HIceTIPI7MGdoAC",
		"  spotify:playlist:2Yv7B89HIceTIPI7MGdoAC ",
		"2Yv7B89HIceTIPI7MGdoAC",
	} {
		ref, err := followed.ParseRef(in)
		if err != nil || ref != (followed.Ref{Provider: "spotify", PlaylistID: playlistID}) {
			t.Errorf("ParseRef(%q) = %+v, %v", in, ref, err)
		}
	}
	for _, in := range []string{
		"", "https://open.spotify.com/album/2Yv7B89HIceTIPI7MGdoAC", "https://evil.example/playlist/2Yv7B89HIceTIPI7MGdoAC",
		"spotify:playlist:short", "https://open.spotify.com/playlist/",
	} {
		var invalid *followed.InvalidInputError
		if _, err := followed.ParseRef(in); !errors.As(err, &invalid) {
			t.Errorf("ParseRef(%q): %v, want InvalidInputError", in, err)
		}
	}
}

// fakeSpotify is the bot's Spotify session: a playlist, and a catalog
// that search finds songs in.
type fakeSpotify struct {
	details provider.PlaylistDetails
	items   []provider.PlaylistItem
	catalog []provider.Track
	added   []string
}

func (f *fakeSpotify) Search(_ context.Context, q provider.SearchQuery) (provider.SearchPage, error) {
	var out provider.SearchPage
	for _, t := range f.catalog {
		if q.Text == "isrc:"+t.ISRC || q.Text == t.Title+" "+t.Artists[0].Name {
			out.Tracks = append(out.Tracks, t)
		}
	}
	return out, nil
}

func (f *fakeSpotify) Track(_ context.Context, id string) (provider.Track, error) {
	for _, t := range f.catalog {
		if t.Ref.ID == id {
			return t, nil
		}
	}
	return provider.Track{}, provider.ErrNotFound
}

func (f *fakeSpotify) Album(context.Context, string) (provider.Album, []provider.Track, error) {
	return provider.Album{}, nil, provider.ErrNotFound
}

func (f *fakeSpotify) Artist(context.Context, string) (provider.Artist, []provider.Album, error) {
	return provider.Artist{}, nil, provider.ErrNotFound
}

func (f *fakeSpotify) Artwork(context.Context, provider.ArtworkRef, int) (io.ReadCloser, string, error) {
	return nil, "", provider.ErrUnsupported
}

func (f *fakeSpotify) Close() error { return nil }

func (f *fakeSpotify) PlaylistDetails(_ context.Context, id string) (provider.PlaylistDetails, error) {
	if id != f.details.ID {
		return provider.PlaylistDetails{}, provider.ErrNotFound
	}
	return f.details, nil
}

func (f *fakeSpotify) PlaylistItems(_ context.Context, id, cursor string) (provider.Page[provider.PlaylistItem], error) {
	if id != f.details.ID {
		return provider.Page[provider.PlaylistItem]{}, provider.ErrNotFound
	}
	// Pages of one, to check paging.
	i := 0
	if cursor != "" {
		i = int(cursor[0] - '0')
	}
	if i >= len(f.items) {
		return provider.Page[provider.PlaylistItem]{}, nil
	}
	page := provider.Page[provider.PlaylistItem]{Items: f.items[i : i+1]}
	if i+1 < len(f.items) {
		page.Next = string(rune('0' + i + 1))
	}
	return page, nil
}

func (f *fakeSpotify) AddToPlaylist(_ context.Context, _ string, trackIDs []string) error {
	if !f.details.CanEdit {
		return provider.ErrForbidden
	}
	for _, t := range trackIDs {
		tr, _ := f.Track(context.Background(), t)
		f.items = append(f.items, provider.PlaylistItem{Track: tr, AddedBy: f.details.Account})
	}
	f.added = append(f.added, trackIDs...)
	return nil
}

// fakeNavidrome is the user's own library.
type fakeNavidrome struct{ fakeSpotify }

// links opens the test's sessions by link ID.
type links struct {
	db       *store.Store
	sessions map[string]provider.Session
}

func (l *links) List(ctx context.Context, userID string) ([]store.ServiceLink, error) {
	return l.db.ListServiceLinks(ctx, userID)
}

func (l *links) OpenFor(_ context.Context, _, linkID string) (provider.Session, error) {
	s, ok := l.sessions[linkID]
	if !ok {
		return nil, provider.ErrNotFound
	}
	return s, nil
}

// lib holds fixed songs.
type lib struct{ songs []provider.Track }

func (l lib) For(context.Context, string) (*library.Owned, error) {
	return library.Holding(l.songs...), nil
}

func track(prov, link, id, title, artist, isrc string) provider.Track {
	return provider.Track{
		Ref: provider.TrackRef{Provider: prov, LinkID: link, ID: id}, Title: title, ISRC: isrc,
		Artists: []provider.ArtistCredit{{Name: artist}}, Duration: 200 * time.Second,
	}
}

type env struct {
	svc            *followed.Service
	user           string
	bot, navidrome string
	spotify        *fakeSpotify
	nd             *fakeNavidrome
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	u, err := db.CreateUser(t.Context(), store.CreateUserParams{
		ID: store.NewID(), Username: "collin", DisplayName: "Collin", Color: "#000", Role: store.RoleMember, CreatedAt: store.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	link := func(prov string) string {
		l, err := db.CreateServiceLink(t.Context(), store.CreateServiceLinkParams{
			ID: store.NewID(), UserID: u.ID, Provider: prov, AccountID: prov, AccountLabel: prov,
			EncryptedCredentials: []byte("sealed"), Now: store.Now(),
		})
		if err != nil {
			t.Fatal(err)
		}
		return l.ID
	}
	e := &env{user: u.ID, bot: link("spotify"), navidrome: link("navidrome")}
	heroes := track("spotify", e.bot, "spHeroes0000000000000a", "Heroes - 2017 Remaster", "David Bowie", "GBAYE1700001")
	alison := track("spotify", e.bot, "spAlison0000000000000a", "Alison", "Slowdive", "")
	stars := track("spotify", e.bot, "spStars00000000000000a", "Stars", "The Hum", "")
	e.spotify = &fakeSpotify{
		details: provider.PlaylistDetails{
			Playlist: provider.Playlist{ID: playlistID, Name: "Friends", Owner: "dana"}, CanEdit: true, Account: "collinbot",
		},
		items: []provider.PlaylistItem{
			{Track: heroes, AddedBy: "dana"},
			{Track: alison, AddedBy: "eli"},
		},
		catalog: []provider.Track{heroes, alison, stars},
	}
	e.nd = &fakeNavidrome{fakeSpotify{catalog: []provider.Track{
		track("navidrome", e.navidrome, "nd-stars", "Stars", "The Hum", ""),
		track("navidrome", e.navidrome, "nd-heroes", "Heroes", "David Bowie", "GBAYE1700001"),
		track("navidrome", e.navidrome, "nd-rare", "B-Side Nobody Has", "Nobody", ""),
	}}}
	ls := &links{db: db, sessions: map[string]provider.Session{e.bot: e.spotify, e.navidrome: e.nd}}
	// The user's library has Heroes (as the remaster's ISRC) but not Alison.
	e.svc = followed.New(db, ls, lib{songs: []provider.Track{
		track("navidrome", e.navidrome, "nd-heroes", "Heroes", "David Bowie", "GBAYE1700001"),
	}})
	return e
}

func TestFollowAndRead(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	f, err := e.svc.Follow(ctx, e.user, "https://open.spotify.com/playlist/"+playlistID+"?si=x", "")
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "Friends" || f.LinkID != e.bot || f.Provider != "spotify" {
		t.Errorf("followed %+v", f)
	}
	// Following again is the same playlist.
	again, err := e.svc.Follow(ctx, e.user, playlistID, "")
	if err != nil || again.ID != f.ID {
		t.Errorf("following again: %+v, %v", again, err)
	}
	list, err := e.svc.List(ctx, e.user)
	if err != nil || len(list) != 1 || list[0].ID != f.ID {
		t.Errorf("List: %+v, %v", list, err)
	}

	p, err := e.svc.Get(ctx, e.user, f.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Songs) != 2 || !p.Songs[0].InLibrary || p.Songs[1].InLibrary || p.Songs[0].AddedBy != "dana" {
		t.Errorf("songs %+v", p.Songs)
	}
	if !p.Details.CanEdit || p.Details.Account != "collinbot" {
		t.Errorf("details %+v", p.Details)
	}

	// Someone else's, or a playlist Spotify won't show, isn't found.
	if _, err := e.svc.Get(ctx, "someone-else", f.ID); !errors.Is(err, followed.ErrNotFound) {
		t.Errorf("someone else's: %v", err)
	}
	var invalid *followed.InvalidInputError
	if _, err := e.svc.Follow(ctx, e.user, "spotify:playlist:0000000000000000000000", ""); !errors.As(err, &invalid) {
		t.Errorf("a playlist Spotify can't find: %v", err)
	}
	if _, err := e.svc.Follow(ctx, e.user, playlistID, e.navidrome); !errors.As(err, &invalid) {
		t.Errorf("through a Navidrome link: %v", err)
	}

	if err := e.svc.Unfollow(ctx, e.user, f.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Get(ctx, e.user, f.ID); !errors.Is(err, followed.ErrNotFound) {
		t.Errorf("after unfollowing: %v", err)
	}
}

func TestAdd(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	f, err := e.svc.Follow(ctx, e.user, playlistID, "")
	if err != nil {
		t.Fatal(err)
	}

	// A Navidrome song is matched to Spotify and added.
	added, err := e.svc.Add(ctx, e.user, f.ID, followed.SongRef{LinkID: e.navidrome, TrackID: "nd-stars"})
	if err != nil {
		t.Fatal(err)
	}
	if !added.Matched || added.Track.Ref.ID != "spStars00000000000000a" || !slices.Equal(e.spotify.added, []string{"spStars00000000000000a"}) {
		t.Errorf("added %+v; Spotify got %v", added, e.spotify.added)
	}
	p, err := e.svc.Get(ctx, e.user, f.ID)
	if err != nil || len(p.Songs) != 3 || !p.Songs[2].Mine {
		t.Errorf("after adding: %+v, %v", p.Songs, err)
	}

	// Already there: Heroes matches by ISRC, and the playlist has it.
	if _, err := e.svc.Add(ctx, e.user, f.ID, followed.SongRef{LinkID: e.navidrome, TrackID: "nd-heroes"}); !errors.Is(err, followed.ErrAlreadyAdded) {
		t.Errorf("adding Heroes again: %v", err)
	}
	// Not on Spotify.
	if _, err := e.svc.Add(ctx, e.user, f.ID, followed.SongRef{LinkID: e.navidrome, TrackID: "nd-rare"}); !errors.Is(err, followed.ErrNoMatch) {
		t.Errorf("adding a song Spotify hasn't: %v", err)
	}
	// Not a collaborator.
	e.spotify.details.CanEdit = false
	if _, err := e.svc.Add(ctx, e.user, f.ID, followed.SongRef{LinkID: e.navidrome, TrackID: "nd-stars"}); !errors.Is(err, followed.ErrCantEdit) {
		t.Errorf("adding without collaborating: %v", err)
	}
	if len(e.spotify.added) != 1 {
		t.Errorf("Spotify got %v", e.spotify.added)
	}
}
