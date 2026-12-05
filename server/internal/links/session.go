// SPDX-License-Identifier: AGPL-3.0-only

package links

import (
	"context"
	"io"
	"time"

	"github.com/madeofpendletonwool/syncphony/server/internal/provider"
	"github.com/madeofpendletonwool/syncphony/server/internal/store"
)

// watcher wraps a provider session so every call's outcome feeds the link's
// health. Errors other than ErrAuthExpired (not found, unavailable, ...)
// say nothing about the credentials and leave health alone.
type watcher struct {
	s     *Service
	row   store.ServiceLink
	inner provider.Session
}

func (w *watcher) see(ctx context.Context, err error) error { return w.s.observe(ctx, w.row, err) }

func (w *watcher) Search(ctx context.Context, q provider.SearchQuery) (provider.SearchPage, error) {
	r, err := w.inner.Search(ctx, q)
	return r, w.see(ctx, err)
}

func (w *watcher) Track(ctx context.Context, id string) (provider.Track, error) {
	r, err := w.inner.Track(ctx, id)
	return r, w.see(ctx, err)
}

func (w *watcher) Album(ctx context.Context, id string) (provider.Album, []provider.Track, error) {
	a, ts, err := w.inner.Album(ctx, id)
	return a, ts, w.see(ctx, err)
}

func (w *watcher) Artist(ctx context.Context, id string) (provider.Artist, []provider.Album, error) {
	a, as, err := w.inner.Artist(ctx, id)
	return a, as, w.see(ctx, err)
}

func (w *watcher) Artwork(ctx context.Context, ref provider.ArtworkRef, size int) (io.ReadCloser, string, error) {
	r, ct, err := w.inner.Artwork(ctx, ref, size)
	return r, ct, w.see(ctx, err)
}

func (w *watcher) Close() error { return w.inner.Close() }

// CheckPlayable implements provider.PlayChecker on every wrapped session, so
// wrap needn't double its variants. Sessions that can't check return
// ErrUnsupported, which callers already treat as "couldn't tell".
func (w *watcher) CheckPlayable(ctx context.Context, trackID string) error {
	pc, ok := w.inner.(provider.PlayChecker)
	if !ok {
		return provider.ErrUnsupported
	}
	return w.see(ctx, pc.CheckPlayable(ctx, trackID))
}

// Recommender is on every wrapped session too, like PlayChecker. Sessions
// that can't recommend return ErrUnsupported; callers go by the
// provider's Recommendations capability.
func (w *watcher) recommender() (provider.Recommender, error) {
	r, ok := w.inner.(provider.Recommender)
	if !ok {
		return nil, provider.ErrUnsupported
	}
	return r, nil
}

// SimilarToTrack implements provider.Recommender.
func (w *watcher) SimilarToTrack(ctx context.Context, trackID string, limit int) ([]provider.Track, error) {
	r, err := w.recommender()
	if err != nil {
		return nil, err
	}
	ts, err := r.SimilarToTrack(ctx, trackID, limit)
	return ts, w.see(ctx, err)
}

// SimilarToArtist implements provider.Recommender.
func (w *watcher) SimilarToArtist(ctx context.Context, artistID string, limit int) ([]provider.Track, error) {
	r, err := w.recommender()
	if err != nil {
		return nil, err
	}
	ts, err := r.SimilarToArtist(ctx, artistID, limit)
	return ts, w.see(ctx, err)
}

// TopTracks implements provider.Recommender.
func (w *watcher) TopTracks(ctx context.Context, artist string, limit int) ([]provider.Track, error) {
	r, err := w.recommender()
	if err != nil {
		return nil, err
	}
	ts, err := r.TopTracks(ctx, artist, limit)
	return ts, w.see(ctx, err)
}

// RandomTracks implements provider.Recommender.
func (w *watcher) RandomTracks(ctx context.Context, limit int) ([]provider.Track, error) {
	r, err := w.recommender()
	if err != nil {
		return nil, err
	}
	ts, err := r.RandomTracks(ctx, limit)
	return ts, w.see(ctx, err)
}

// Collection is on every wrapped session too, like Recommender. Sessions
// without one return ErrUnsupported; callers go by the provider's
// Collection capability.
func (w *watcher) Saved(ctx context.Context) (provider.Saved, error) {
	c, ok := w.inner.(provider.Collection)
	if !ok {
		return provider.Saved{}, provider.ErrUnsupported
	}
	saved, err := c.Saved(ctx)
	return saved, w.see(ctx, err)
}

// AlbumList implements provider.Collection.
func (w *watcher) AlbumList(ctx context.Context, kind provider.AlbumListKind, limit int) ([]provider.Album, error) {
	c, ok := w.inner.(provider.Collection)
	if !ok {
		return nil, provider.ErrUnsupported
	}
	albums, err := c.AlbumList(ctx, kind, limit)
	return albums, w.see(ctx, err)
}

// Cataloger is on every wrapped session too, like Collection. Sessions
// that can't list their library return ErrUnsupported.
func (w *watcher) CatalogSongs(ctx context.Context, cursor string) (provider.Page[provider.Track], error) {
	c, ok := w.inner.(provider.Cataloger)
	if !ok {
		return provider.Page[provider.Track]{}, provider.ErrUnsupported
	}
	p, err := c.CatalogSongs(ctx, cursor)
	return p, w.see(ctx, err)
}

// LibraryChanged implements provider.Cataloger.
func (w *watcher) LibraryChanged(ctx context.Context) (time.Time, error) {
	c, ok := w.inner.(provider.Cataloger)
	if !ok {
		return time.Time{}, provider.ErrUnsupported
	}
	t, err := c.LibraryChanged(ctx)
	return t, w.see(ctx, err)
}

// PlaylistEditor is on every wrapped session too, like Collection.
// Sessions that can't edit playlists return ErrUnsupported.
func (w *watcher) PlaylistDetails(ctx context.Context, id string) (provider.PlaylistDetails, error) {
	e, ok := w.inner.(provider.PlaylistEditor)
	if !ok {
		return provider.PlaylistDetails{}, provider.ErrUnsupported
	}
	d, err := e.PlaylistDetails(ctx, id)
	return d, w.see(ctx, err)
}

// PlaylistItems implements provider.PlaylistEditor.
func (w *watcher) PlaylistItems(ctx context.Context, id, cursor string) (provider.Page[provider.PlaylistItem], error) {
	e, ok := w.inner.(provider.PlaylistEditor)
	if !ok {
		return provider.Page[provider.PlaylistItem]{}, provider.ErrUnsupported
	}
	p, err := e.PlaylistItems(ctx, id, cursor)
	return p, w.see(ctx, err)
}

// AddToPlaylist implements provider.PlaylistEditor.
func (w *watcher) AddToPlaylist(ctx context.Context, id string, trackIDs []string) error {
	e, ok := w.inner.(provider.PlaylistEditor)
	if !ok {
		return provider.ErrUnsupported
	}
	return w.see(ctx, e.AddToPlaylist(ctx, id, trackIDs))
}

type streamer struct{ *watcher }

func (w streamer) Stream(ctx context.Context, trackID string, opts provider.StreamOpts) (*provider.AudioStream, error) {
	a, err := w.inner.(provider.Streamer).Stream(ctx, trackID, opts)
	return a, w.see(ctx, err)
}

type remote struct{ *watcher }

func (w remote) r() provider.Remote { return w.inner.(provider.Remote) }

func (w remote) Play(ctx context.Context, trackID string, at time.Duration) error {
	return w.see(ctx, w.r().Play(ctx, trackID, at))
}
func (w remote) Pause(ctx context.Context) error  { return w.see(ctx, w.r().Pause(ctx)) }
func (w remote) Resume(ctx context.Context) error { return w.see(ctx, w.r().Resume(ctx)) }
func (w remote) Seek(ctx context.Context, to time.Duration) error {
	return w.see(ctx, w.r().Seek(ctx, to))
}

func (w remote) State(ctx context.Context) (provider.RemoteState, error) {
	st, err := w.r().State(ctx)
	return st, w.see(ctx, err)
}

type playlists struct{ *watcher }

func (w playlists) Playlists(ctx context.Context, cursor string) (provider.Page[provider.Playlist], error) {
	p, err := w.inner.(provider.PlaylistLister).Playlists(ctx, cursor)
	return p, w.see(ctx, err)
}

func (w playlists) PlaylistTracks(ctx context.Context, id, cursor string) (provider.Page[provider.Track], error) {
	p, err := w.inner.(provider.PlaylistLister).PlaylistTracks(ctx, id, cursor)
	return p, w.see(ctx, err)
}

type lyrics struct{ *watcher }

func (w lyrics) Lyrics(ctx context.Context, trackID string) (provider.Lyrics, error) {
	l, err := w.inner.(provider.Lyricist).Lyrics(ctx, trackID)
	return l, w.see(ctx, err)
}

// wrap returns a session with exactly the optional interfaces the inner
// session has, since callers discover features by type assertion.
func wrap(w *watcher) provider.Session {
	_, isStream := w.inner.(provider.Streamer)
	_, isRemote := w.inner.(provider.Remote)
	_, hasPL := w.inner.(provider.PlaylistLister)
	_, hasLy := w.inner.(provider.Lyricist)
	S, R, P, L := streamer{w}, remote{w}, playlists{w}, lyrics{w}

	switch {
	case isStream && hasPL && hasLy:
		return struct {
			*watcher
			streamer
			playlists
			lyrics
		}{w, S, P, L}
	case isStream && hasPL:
		return struct {
			*watcher
			streamer
			playlists
		}{w, S, P}
	case isStream && hasLy:
		return struct {
			*watcher
			streamer
			lyrics
		}{w, S, L}
	case isStream:
		return struct {
			*watcher
			streamer
		}{w, S}
	case isRemote && hasPL && hasLy:
		return struct {
			*watcher
			remote
			playlists
			lyrics
		}{w, R, P, L}
	case isRemote && hasPL:
		return struct {
			*watcher
			remote
			playlists
		}{w, R, P}
	case isRemote && hasLy:
		return struct {
			*watcher
			remote
			lyrics
		}{w, R, L}
	case isRemote:
		return struct {
			*watcher
			remote
		}{w, R}
	case hasPL && hasLy:
		return struct {
			*watcher
			playlists
			lyrics
		}{w, P, L}
	case hasPL:
		return struct {
			*watcher
			playlists
		}{w, P}
	case hasLy:
		return struct {
			*watcher
			lyrics
		}{w, L}
	default:
		return w
	}
}
