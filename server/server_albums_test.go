package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCreateOrUpdateAlbumMusicBrainz(t *testing.T) {
	db, err := newDatabase(filepath.Join(t.TempDir(), "data.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	s := &server{db: db}
	ctx := context.Background()

	var calls atomic.Int32
	var busy atomic.Bool
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if busy.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(mbSearchFixture))
	}))
	defer fake.Close()

	orig := mbBaseURLs
	mbBaseURLs = []string{fake.URL + "/ws/2/"}
	defer func() { mbBaseURLs = orig }()

	save := func(existing *Album, form url.Values) int {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		s.createOrUpdateAlbum(rec, req, existing)
		return rec.Code
	}

	// New album with only a barcode: name and artist come from MusicBrainz.
	if code := save(nil, url.Values{"tag": {"t1"}, "barcode": {"123"}}); code != http.StatusSeeOther {
		t.Fatalf("create: status %d", code)
	}
	album, err := db.GetAlbumByTag(ctx, "t1")
	if err != nil || album.Name != "Lulu" || album.Artist != "Lou Reed & Metallica" || album.ReleaseGroupID == "" {
		t.Fatalf("create: err = %v, album = %+v", err, album)
	}

	// Edit with the same release: no MusicBrainz call, release group kept.
	save(album, url.Values{"tag": {"t1"}, "name": {"Lulu (Deluxe)"}, "artist": {album.Artist}, "barcode": {"123"}, "release_id": {album.ReleaseID}})
	edited, _ := db.GetAlbumByTag(ctx, "t1")
	if calls.Load() != 1 || edited.Name != "Lulu (Deluxe)" || edited.ReleaseGroupID != album.ReleaseGroupID {
		t.Fatalf("edit: calls = %d, album = %+v", calls.Load(), edited)
	}

	// MusicBrainz busy: an album not on MusicBrainz still saves when name and artist are set...
	busy.Store(true)
	rare := &Album{Name: "Rare", Artist: "Nobody", Tag: "t2", Barcode: "456"}
	if err := db.CreateAlbum(ctx, rare); err != nil {
		t.Fatal(err)
	}
	if code := save(rare, url.Values{"tag": {"t2"}, "name": {"Rare (2nd)"}, "artist": {"Nobody"}, "barcode": {"456"}}); code != http.StatusSeeOther {
		t.Fatalf("busy edit: status %d", code)
	}
	if rare, _ = db.GetAlbumByTag(ctx, "t2"); rare.Name != "Rare (2nd)" {
		t.Fatalf("busy edit: album = %+v", rare)
	}

	// ...but fails when it needs MusicBrainz for the name.
	if code := save(nil, url.Values{"tag": {"t3"}, "barcode": {"789"}}); code != http.StatusBadGateway {
		t.Fatalf("busy create: status %d", code)
	}
}
