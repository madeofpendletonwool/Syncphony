// SPDX-License-Identifier: AGPL-3.0-only

package httpapi_test

import (
	"net/http"
	"testing"

	"github.com/madeofpendletonwool/syncphony/server/internal/httpapi"
	"github.com/madeofpendletonwool/syncphony/server/internal/provider/fake"
)

func TestFollowedPlaylists(t *testing.T) {
	e := newEnv(t)
	alice := e.admin()
	bob := e.member(alice, "bob")

	// No Spotify link yet.
	if r := alice.do("POST", "/followed-playlists", httpapi.FollowPlaylistRequest{Url: fake.SharedPlaylist}); r.status != http.StatusBadRequest || r.code() != "invalid_input" {
		t.Errorf("following without a link: %d %s", r.status, r.body)
	}
	var bot httpapi.ServiceLink
	alice.want(http.StatusCreated, "POST", "/links", httpapi.CreateLinkRequest{Provider: "spotify", Fields: demoFields}).decode(t, &bot)
	fakeLink := linkFake(t, alice)

	var f httpapi.FollowedPlaylistSummary
	alice.want(http.StatusCreated, "POST", "/followed-playlists", httpapi.FollowPlaylistRequest{
		Url: "https://open.spotify.com/playlist/" + fake.SharedPlaylist + "?si=abc",
	}).decode(t, &f)
	if f.Name != "Friends' Mix" || f.LinkId != bot.Id || f.Url != "https://open.spotify.com/playlist/"+fake.SharedPlaylist {
		t.Errorf("followed %+v", f)
	}
	var list []httpapi.FollowedPlaylistSummary
	alice.want(http.StatusOK, "GET", "/followed-playlists", nil).decode(t, &list)
	if len(list) != 1 || list[0].Id != f.Id {
		t.Errorf("list %+v", list)
	}
	bob.want(http.StatusOK, "GET", "/followed-playlists", nil).decode(t, &list)
	if len(list) != 0 {
		t.Errorf("bob sees %+v", list)
	}
	if r := bob.do("GET", "/followed-playlists/"+f.Id, nil); r.status != http.StatusNotFound {
		t.Errorf("bob reading alice's: %d", r.status)
	}

	var p httpapi.FollowedPlaylist
	alice.want(http.StatusOK, "GET", "/followed-playlists/"+f.Id, nil).decode(t, &p)
	if len(p.Songs) != 5 || !p.CanEdit || p.Owner != "dana" || p.Account != fake.Username {
		t.Fatalf("playlist %+v", p)
	}
	if s := p.Songs[0]; s.AddedBy == nil || *s.AddedBy != "dana" || s.AddedAt == nil || s.Mine || s.InLibrary {
		t.Errorf("first song %+v", s)
	}

	// A song from the fake service is matched to "Spotify" and added.
	var added httpapi.FollowedSongAdded
	alice.want(http.StatusCreated, "POST", "/followed-playlists/"+f.Id+"/songs", httpapi.AddFollowedSongRequest{LinkId: fakeLink, TrackId: "t02"}).decode(t, &added)
	if !added.Matched || added.Track.Provider != "spotify" || added.Track.LinkId != bot.Id {
		t.Errorf("added %+v", added)
	}
	alice.want(http.StatusOK, "GET", "/followed-playlists/"+f.Id, nil).decode(t, &p)
	if len(p.Songs) != 6 || !p.Songs[5].Mine || p.Songs[5].Track.Title != added.Track.Title {
		t.Errorf("after adding: %+v", p.Songs)
	}
	if r := alice.do("POST", "/followed-playlists/"+f.Id+"/songs", httpapi.AddFollowedSongRequest{LinkId: fakeLink, TrackId: "t02"}); r.status != http.StatusConflict || r.code() != "already_added" {
		t.Errorf("adding twice: %d %s", r.status, r.body)
	}

	// A playlist alice only follows on Spotify can't be added to.
	var ro httpapi.FollowedPlaylistSummary
	alice.want(http.StatusCreated, "POST", "/followed-playlists", httpapi.FollowPlaylistRequest{Url: "spotify:playlist:" + fake.ReadOnlyPlaylist}).decode(t, &ro)
	if r := alice.do("POST", "/followed-playlists/"+ro.Id+"/songs", httpapi.AddFollowedSongRequest{LinkId: fakeLink, TrackId: "t03"}); r.status != http.StatusForbidden || r.code() != "cant_edit" {
		t.Errorf("adding to a read-only playlist: %d %s", r.status, r.body)
	}

	if r := alice.do("POST", "/followed-playlists", httpapi.FollowPlaylistRequest{Url: "https://example.com/nope"}); r.status != http.StatusBadRequest {
		t.Errorf("following a bad link: %d %s", r.status, r.body)
	}
	alice.want(http.StatusNoContent, "DELETE", "/followed-playlists/"+f.Id, nil)
	if r := alice.do("GET", "/followed-playlists/"+f.Id, nil); r.status != http.StatusNotFound {
		t.Errorf("after unfollowing: %d", r.status)
	}
}
