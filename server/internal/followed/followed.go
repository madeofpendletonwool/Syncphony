// SPDX-License-Identifier: AGPL-3.0-only

// Package followed follows playlists friends keep on a service (ADR 0020):
// a user who doesn't use Spotify links a Spotify account of their own (a
// "bot" account that collaborates on the playlist), follows the playlist
// through it, and sees which of its songs their own library already has.
// Songs they add from their library are matched to the playlist's service
// and added there, so friends see them in Spotify.
//
// The playlist stays on the service. Syncphony keeps only which playlist
// is followed, through which link; its songs are read afresh each time.
package followed

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/madeofpendletonwool/syncphony/server/internal/library"
	"github.com/madeofpendletonwool/syncphony/server/internal/match"
	"github.com/madeofpendletonwool/syncphony/server/internal/provider"
	"github.com/madeofpendletonwool/syncphony/server/internal/store"
)

// Errors returned by Service, besides the errors of opening links and
// reading playlists.
var (
	ErrNotFound = errors.New("followed playlist not found")
	// ErrCantEdit is adding to a playlist the link's account can't change.
	ErrCantEdit = errors.New("this account can't add to the playlist; accept the playlist's invite to collaborate with it first")
	// ErrNoMatch is a song the playlist's service doesn't seem to have.
	ErrNoMatch = errors.New("couldn't find that song on the playlist's service")
	// ErrAlreadyAdded is a song the playlist already has.
	ErrAlreadyAdded = errors.New("the playlist already has that song")
)

// InvalidInputError is a bad request, such as a link that isn't a
// playlist's.
type InvalidInputError struct{ Message string }

func (e *InvalidInputError) Error() string { return e.Message }

// Limits.
const (
	// MaxSongs is the most of a playlist's songs read. Friends' shared
	// playlists are rarely longer.
	MaxSongs = 2000
	// readTimeout bounds reading a playlist; addTimeout, finding and
	// adding a song.
	readTimeout = 60 * time.Second
	addTimeout  = 30 * time.Second
)

// Links opens users' links. It's links.Service in production.
type Links interface {
	List(ctx context.Context, userID string) ([]store.ServiceLink, error)
	OpenFor(ctx context.Context, userID, linkID string) (provider.Session, error)
}

// Library says what music a user has. It's library.Service in production.
type Library interface {
	For(ctx context.Context, userID string) (*library.Owned, error)
}

// Service follows playlists.
type Service struct {
	db      *store.Store
	links   Links
	library Library
	// Now is the clock. Default store.Now.
	Now func() time.Time
}

// New returns a Service. lib may be nil.
func New(db *store.Store, links Links, lib Library) *Service {
	return &Service{db: db, links: links, library: lib, Now: store.Now}
}

// Summary is a followed playlist in a list.
type Summary struct {
	store.FollowedPlaylist
	// Provider is the service it's on.
	Provider string
}

// Song is one of a followed playlist's songs.
type Song struct {
	provider.PlaylistItem
	// InLibrary is whether the user's own library has it.
	InLibrary bool
	// Mine is whether the followed link's account added it: the user, from
	// Syncphony.
	Mine bool
}

// Playlist is a followed playlist and its songs, as the service has them
// now.
type Playlist struct {
	Summary
	Details provider.PlaylistDetails
	Songs   []Song
	// Truncated is whether the playlist is longer than MaxSongs, so only
	// its first MaxSongs are here.
	Truncated bool
	// Library is how far the user's library is indexed: until it is, songs
	// they have may show as missing.
	Library library.Status
}

// Added is a song added to a followed playlist.
type Added struct {
	// Track is the song as the playlist's service has it.
	Track provider.Track
	// Matched is whether it was found by matching a song from another
	// service, rather than added as given.
	Matched bool
}

// SongRef is a song to add: a track on one of the user's links (their
// Navidrome, usually), or a shared one.
type SongRef struct {
	LinkID, TrackID string
}

// Ref is a playlist named by a link to it.
type Ref struct {
	Provider, PlaylistID string
}

var spotifyID = regexp.MustCompile(`^[0-9A-Za-z]{22}$`)

// ParseRef reads a link to a playlist: a Spotify share link
// (open.spotify.com/playlist/…, with or without a locale or query), a
// spotify:playlist: URI, or a bare Spotify playlist ID.
func ParseRef(s string) (Ref, error) {
	s = strings.TrimSpace(s)
	bad := &InvalidInputError{Message: "That isn't a link to a Spotify playlist. In Spotify, use Share › Copy link to playlist."}
	if id, ok := strings.CutPrefix(s, "spotify:playlist:"); ok {
		if !spotifyID.MatchString(id) {
			return Ref{}, bad
		}
		return Ref{Provider: "spotify", PlaylistID: id}, nil
	}
	if spotifyID.MatchString(s) {
		return Ref{Provider: "spotify", PlaylistID: s}, nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Host != "open.spotify.com" && u.Host != "play.spotify.com") {
		return Ref{}, bad
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	for i := 0; i+1 < len(parts); i++ {
		if parts[i] == "playlist" && spotifyID.MatchString(parts[i+1]) {
			return Ref{Provider: "spotify", PlaylistID: parts[i+1]}, nil
		}
	}
	return Ref{}, bad
}

// Follow follows a playlist through one of the user's own links to its
// service: linkID's, or else their first that's working. Following one
// already followed returns it.
func (s *Service) Follow(ctx context.Context, userID, link, linkID string) (Summary, error) {
	ref, err := ParseRef(link)
	if err != nil {
		return Summary{}, err
	}
	row, err := s.pickLink(ctx, userID, ref.Provider, linkID)
	if err != nil {
		return Summary{}, err
	}
	if f, err := s.db.FindFollowedPlaylist(ctx, store.FindFollowedPlaylistParams{UserID: userID, LinkID: row.ID, PlaylistID: ref.PlaylistID}); err == nil {
		return Summary{FollowedPlaylist: f, Provider: row.Provider}, nil
	} else if !store.IsNotFound(err) {
		return Summary{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	ed, err := s.editor(ctx, userID, row.ID)
	if err != nil {
		return Summary{}, err
	}
	defer ed.Close()
	d, err := ed.PlaylistDetails(ctx, ref.PlaylistID)
	if errors.Is(err, provider.ErrNotFound) {
		return Summary{}, &InvalidInputError{Message: "Spotify can't find that playlist, or it's private. Ask its owner to share it with your account."}
	} else if err != nil {
		return Summary{}, err
	}
	f, err := s.db.CreateFollowedPlaylist(ctx, store.CreateFollowedPlaylistParams{
		ID: store.NewID(), UserID: userID, LinkID: row.ID, PlaylistID: ref.PlaylistID,
		Name: nameOr(d.Name), CreatedAt: s.Now(),
	})
	if err != nil {
		return Summary{}, err
	}
	return Summary{FollowedPlaylist: f, Provider: row.Provider}, nil
}

// pickLink returns the user's own link to use for a service: linkID's,
// or their first working one.
func (s *Service) pickLink(ctx context.Context, userID, providerID, linkID string) (store.ServiceLink, error) {
	rows, err := s.links.List(ctx, userID)
	if err != nil {
		return store.ServiceLink{}, err
	}
	var fallback *store.ServiceLink
	for i, r := range rows {
		if r.Provider != providerID {
			continue
		}
		if linkID != "" {
			if r.ID == linkID {
				return r, nil
			}
			continue
		}
		if r.Status == store.LinkOK {
			return r, nil
		}
		if fallback == nil {
			fallback = &rows[i]
		}
	}
	if linkID != "" {
		return store.ServiceLink{}, &InvalidInputError{Message: "That isn't one of your Spotify accounts."}
	}
	if fallback != nil {
		return *fallback, nil
	}
	return store.ServiceLink{}, &InvalidInputError{Message: "Link a Spotify account first, in Settings › Services. It can be a free account made just for this."}
}

// editor is a session that edits playlists.
type editor interface {
	provider.Session
	provider.PlaylistEditor
}

// editor opens a link as a playlist editor. Close it when done.
func (s *Service) editor(ctx context.Context, userID, linkID string) (editor, error) {
	sess, err := s.links.OpenFor(ctx, userID, linkID)
	if err != nil {
		return nil, err
	}
	ed, ok := sess.(editor)
	if !ok {
		sess.Close()
		return nil, fmt.Errorf("followed: link %s: %w", linkID, provider.ErrUnsupported)
	}
	return ed, nil
}

// List lists the playlists the user follows, newest first.
func (s *Service) List(ctx context.Context, userID string) ([]Summary, error) {
	rows, err := s.db.ListFollowedPlaylists(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Summary, len(rows))
	for i, r := range rows {
		out[i] = Summary{
			FollowedPlaylist: store.FollowedPlaylist{
				ID: r.ID, UserID: r.UserID, LinkID: r.LinkID, PlaylistID: r.PlaylistID, Name: r.Name, CreatedAt: r.CreatedAt,
			},
			Provider: r.Provider,
		}
	}
	return out, nil
}

// get returns one of the user's followed playlists.
func (s *Service) get(ctx context.Context, userID, id string) (Summary, error) {
	f, err := s.db.GetFollowedPlaylist(ctx, id)
	if store.IsNotFound(err) || (err == nil && f.UserID != userID) {
		return Summary{}, ErrNotFound
	} else if err != nil {
		return Summary{}, err
	}
	rows, err := s.links.List(ctx, userID)
	if err != nil {
		return Summary{}, err
	}
	for _, r := range rows {
		if r.ID == f.LinkID {
			return Summary{FollowedPlaylist: f, Provider: r.Provider}, nil
		}
	}
	return Summary{}, ErrNotFound
}

// Get reads a followed playlist from its service, marking the songs the
// user's library has.
func (s *Service) Get(ctx context.Context, userID, id string) (Playlist, error) {
	f, err := s.get(ctx, userID, id)
	if err != nil {
		return Playlist{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	ed, err := s.editor(ctx, userID, f.LinkID)
	if err != nil {
		return Playlist{}, err
	}
	defer ed.Close()
	d, err := ed.PlaylistDetails(ctx, f.PlaylistID)
	if err != nil {
		return Playlist{}, err
	}
	if name := nameOr(d.Name); name != f.Name {
		if err := s.db.RenameFollowedPlaylist(ctx, store.RenameFollowedPlaylistParams{Name: name, ID: f.ID}); err != nil {
			return Playlist{}, err
		}
		f.Name = name
	}
	items, truncated, err := readAll(ctx, ed, f.PlaylistID)
	if err != nil {
		return Playlist{}, err
	}
	// Without a library, nothing shows as had.
	var owned *library.Owned
	var status library.Status
	if s.library != nil {
		if owned, err = s.library.For(ctx, userID); err != nil {
			return Playlist{}, err
		}
		status = owned.Status()
	}
	out := Playlist{Summary: f, Details: d, Truncated: truncated, Library: status, Songs: make([]Song, len(items))}
	for i, it := range items {
		out.Songs[i] = Song{
			PlaylistItem: it,
			InLibrary:    Has(owned, it.Track),
			Mine:         d.Account != "" && it.AddedBy == d.Account,
		}
	}
	return out, nil
}

// Has reports whether a library has a track, by its ISRC or by any of its
// artists and its title.
func Has(owned *library.Owned, t provider.Track) bool {
	if len(t.Artists) == 0 {
		return owned.Has(library.Song{Title: t.Title, ISRC: t.ISRC, MBID: t.MBID})
	}
	for _, a := range t.Artists {
		if owned.Has(library.Song{Artist: a.Name, Title: t.Title, ISRC: t.ISRC, MBID: t.MBID}) {
			return true
		}
	}
	return false
}

// readAll reads up to MaxSongs of a playlist's songs.
func readAll(ctx context.Context, ed provider.PlaylistEditor, playlistID string) ([]provider.PlaylistItem, bool, error) {
	var out []provider.PlaylistItem
	for cursor := ""; ; {
		page, err := ed.PlaylistItems(ctx, playlistID, cursor)
		if err != nil {
			return nil, false, err
		}
		out = append(out, page.Items...)
		if len(out) >= MaxSongs {
			return out[:MaxSongs], len(out) > MaxSongs || page.Next != "", nil
		}
		if cursor = page.Next; cursor == "" {
			return out, false, nil
		}
	}
}

// Unfollow stops following a playlist. The playlist itself is left alone.
func (s *Service) Unfollow(ctx context.Context, userID, id string) error {
	f, err := s.db.GetFollowedPlaylist(ctx, id)
	if store.IsNotFound(err) || (err == nil && f.UserID != userID) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return s.db.DeleteFollowedPlaylist(ctx, id)
}

// Add adds a song to a followed playlist. A song from the playlist's own
// service is added as it is; one from another service (the user's
// Navidrome) is matched to the playlist's service first, strictly, so a
// live version or a remix is never added in its place.
func (s *Service) Add(ctx context.Context, userID, id string, song SongRef) (Added, error) {
	f, err := s.get(ctx, userID, id)
	if err != nil {
		return Added{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, addTimeout)
	defer cancel()
	ed, err := s.editor(ctx, userID, f.LinkID)
	if err != nil {
		return Added{}, err
	}
	defer ed.Close()
	d, err := ed.PlaylistDetails(ctx, f.PlaylistID)
	if err != nil {
		return Added{}, err
	}
	if !d.CanEdit {
		return Added{}, ErrCantEdit
	}

	src, err := s.links.OpenFor(ctx, userID, song.LinkID)
	if err != nil {
		return Added{}, err
	}
	defer src.Close()
	want, err := src.Track(ctx, song.TrackID)
	if err != nil {
		return Added{}, err
	}
	out := Added{Track: want}
	if want.Ref.Provider != f.Provider {
		// The playlist's link searches its service.
		got, score, err := match.Catalog(ctx, ed, want)
		if err != nil {
			return Added{}, err
		}
		if score == 0 {
			return Added{}, ErrNoMatch
		}
		out = Added{Track: got, Matched: true}
	}

	items, _, err := readAll(ctx, ed, f.PlaylistID)
	if err != nil {
		return Added{}, err
	}
	for _, it := range items {
		if it.Track.Ref.ID == out.Track.Ref.ID {
			return Added{}, ErrAlreadyAdded
		}
	}
	if err := ed.AddToPlaylist(ctx, f.PlaylistID, []string{out.Track.Ref.ID}); err != nil {
		if errors.Is(err, provider.ErrForbidden) {
			return Added{}, ErrCantEdit
		}
		return Added{}, err
	}
	return out, nil
}

// nameOr is a playlist's name, or a stand-in for one without.
func nameOr(name string) string {
	if strings.TrimSpace(name) == "" {
		return "Untitled playlist"
	}
	return name
}
