package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// Trimmed response of https://musicbrainz.org/ws/2/release/?query=release:Lulu%20AND%20artist:%22Lou%20Reed%22&limit=1&fmt=json
const mbSearchFixture = `{"releases": [{"id": "6ef40668-3e56-476f-9539-cebf45df16b8", "title": "Lulu", "artist-credit": [{"joinphrase": " & ", "name": "Lou Reed", "artist": {"id": "9d1ebcfe-4c15-4d18-95d3-d919898638a1", "name": "Lou Reed", "sort-name": "Reed, Lou"}}, {"name": "Metallica", "artist": {"id": "65f4f0c5-ef9e-490c-aee3-909e7ae6b2ab", "name": "Metallica", "sort-name": "Metallica"}}], "release-group": {"id": "38d1077e-c270-49a8-92ca-87e7eb8d9fe4", "title": "Lulu", "primary-type": "Album"}}]}`

func TestDecodeRelease(t *testing.T) {
	var res struct {
		Releases []mbRelease `json:"releases"`
	}
	if err := json.Unmarshal([]byte(mbSearchFixture), &res); err != nil {
		t.Fatal(err)
	}

	rel := res.Releases[0]
	if rel.ID != "6ef40668-3e56-476f-9539-cebf45df16b8" || rel.Title != "Lulu" || rel.ReleaseGroup.ID != "38d1077e-c270-49a8-92ca-87e7eb8d9fe4" {
		t.Errorf("unexpected release: %+v", rel)
	}
	if got := rel.Artist(); got != "Lou Reed & Metallica" {
		t.Errorf("Artist() = %q", got)
	}
}

func TestMBGetRetriesWhenBusy(t *testing.T) {
	busy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer busy.Close()

	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ws/2/release/x" || r.URL.Query().Get("fmt") != "json" || r.UserAgent() != mbUserAgent {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte(`{"id": "x", "title": "Lulu"}`))
	}))
	defer ok.Close()

	orig := mbBaseURLs
	mbBaseURLs = []string{busy.URL + "/ws/2/", ok.URL + "/ws/2/"}
	defer func() { mbBaseURLs = orig }()

	var rel mbRelease
	if err := mbGet(context.Background(), "release/x", url.Values{}, &rel); err != nil || rel.Title != "Lulu" {
		t.Fatalf("err = %v, release = %+v", err, rel)
	}

	mbBaseURLs = []string{busy.URL + "/ws/2/"}
	if err := mbGet(context.Background(), "release/x", url.Values{}, &rel); err == nil {
		t.Fatal("expected an error when every attempt is busy")
	}
}
