package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// MusicBrainz requires a meaningful User-Agent: https://musicbrainz.org/doc/MusicBrainz_API/Rate_Limiting
const mbUserAgent = "vinyl-scanner/1.0 ( https://github.com/ChrisB2351/vinyl-scanner )"

var mbClient = &http.Client{Timeout: 10 * time.Second}

type mbRelease struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	ArtistCredit []struct {
		Name       string `json:"name"`
		JoinPhrase string `json:"joinphrase"`
	} `json:"artist-credit"`
	ReleaseGroup struct {
		ID string `json:"id"`
	} `json:"release-group"`
}

func (r *mbRelease) Artist() string {
	var artist string
	for _, c := range r.ArtistCredit {
		artist += c.Name + c.JoinPhrase
	}
	return artist
}

// MusicBrainz often sheds load with 503 and "Retry-After: 1", so retry once.
var mbBaseURLs = []string{
	"https://musicbrainz.org/ws/2/",
	"https://musicbrainz.org/ws/2/",
}

func mbGet(ctx context.Context, path string, query url.Values, v any) error {
	query.Set("fmt", "json")

	var resp *http.Response
	for i, base := range mbBaseURLs {
		if i > 0 {
			_ = resp.Body.Close()
			time.Sleep(time.Second)
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+query.Encode(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", mbUserAgent)

		resp, err = mbClient.Do(req)
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusServiceUnavailable {
			break
		}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", resp.Request.URL.Host, resp.Status)
	}

	return json.NewDecoder(resp.Body).Decode(v)
}

// findRelease returns the best match for the barcode, or nil if there is none.
// Barcode must only contain digits as it is used in a search query.
func findRelease(ctx context.Context, barcode string) (*mbRelease, error) {
	var res struct {
		Releases []mbRelease `json:"releases"`
	}
	err := mbGet(ctx, "release", url.Values{"query": {"barcode:" + barcode}, "limit": {"1"}}, &res)
	if err != nil || len(res.Releases) == 0 {
		return nil, err
	}
	return &res.Releases[0], nil
}

// getRelease looks up a release by its MBID, which must be a valid UUID.
func getRelease(ctx context.Context, id string) (*mbRelease, error) {
	var rel mbRelease
	if err := mbGet(ctx, "release/"+id, url.Values{"inc": {"artist-credits release-groups"}}, &rel); err != nil {
		return nil, err
	}
	return &rel, nil
}
