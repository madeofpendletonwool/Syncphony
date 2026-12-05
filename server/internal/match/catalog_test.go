// SPDX-License-Identifier: AGPL-3.0-only

package match_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"testing"
	"time"

	"github.com/madeofpendletonwool/syncphony/server/internal/match"
	"github.com/madeofpendletonwool/syncphony/server/internal/provider"
)

// catalog is a session whose search answers fixed queries, and refuses
// to play everything.
type catalog struct {
	results map[string][]provider.Track
	failOn  string
	asked   []string
}

func (c *catalog) Search(_ context.Context, q provider.SearchQuery) (provider.SearchPage, error) {
	c.asked = append(c.asked, q.Text)
	if q.Text == c.failOn {
		return provider.SearchPage{}, errors.New("bad query")
	}
	return provider.SearchPage{Tracks: c.results[q.Text]}, nil
}

func (c *catalog) CheckPlayable(context.Context, string) error { return provider.ErrNotPlayable }

func (c *catalog) Track(context.Context, string) (provider.Track, error) {
	return provider.Track{}, provider.ErrNotFound
}

func (c *catalog) Album(context.Context, string) (provider.Album, []provider.Track, error) {
	return provider.Album{}, nil, provider.ErrNotFound
}

func (c *catalog) Artist(context.Context, string) (provider.Artist, []provider.Album, error) {
	return provider.Artist{}, nil, provider.ErrNotFound
}

func (c *catalog) Artwork(context.Context, provider.ArtworkRef, int) (io.ReadCloser, string, error) {
	return nil, "", provider.ErrUnsupported
}

func (c *catalog) Close() error { return nil }

func song(id, title, artist string) provider.Track {
	return provider.Track{
		Ref: provider.TrackRef{ID: id}, Title: title,
		Artists: []provider.ArtistCredit{{Name: artist}}, Duration: 200 * time.Second,
	}
}

func TestCatalog(t *testing.T) {
	want := song("nd1", "Heroes - 2017 Remaster", "David Bowie")
	want.ISRC = "GBAYE1700001"
	live := song("live", "Heroes (Live)", "David Bowie")
	studio := song("studio", "Heroes", "David Bowie")
	c := &catalog{results: map[string][]provider.Track{
		"isrc:GBAYE1700001": {live, studio},
	}}
	got, score, err := match.Catalog(t.Context(), c, want)
	if err != nil || got.Ref.ID != "studio" || score <= 0 {
		t.Fatalf("Catalog: %+v, %v, %v", got.Ref, score, err)
	}
	if !slices.Equal(c.asked, []string{"isrc:GBAYE1700001"}) {
		t.Errorf("asked %q", c.asked)
	}

	// On passes over what the service won't play; Catalog doesn't ask.
	if got, _, _ := match.On(t.Context(), c, want); got.Ref.ID != "" {
		t.Errorf("On found %+v, which won't play", got.Ref)
	}

	// Without an ISRC result (or a service that can't search by ISRC), it
	// falls back to title and artist.
	c = &catalog{failOn: "isrc:GBAYE1700001", results: map[string][]provider.Track{"Heroes David Bowie": {studio}}}
	if got, _, err := match.Catalog(t.Context(), c, want); err != nil || got.Ref.ID != "studio" {
		t.Errorf("fallback: %+v, %v (asked %q)", got.Ref, err, c.asked)
	}

	// A malformed ISRC isn't searched by.
	want.ISRC = "nope"
	c = &catalog{}
	if got, score, err := match.Catalog(t.Context(), c, want); err != nil || got.Ref.ID != "" || score != 0 {
		t.Errorf("no match: %+v, %v, %v", got.Ref, score, err)
	}
	if !slices.Equal(c.asked, []string{"Heroes David Bowie", "Heroes"}) {
		t.Errorf("asked %q", c.asked)
	}
}
