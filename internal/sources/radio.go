package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/martinbundschuh/cliradio/internal/core"
)

// Spiegelserver der Radio-Browser-API (werden der Reihe nach probiert).
var radioMirrors = []string{
	"https://de1.api.radio-browser.info",
	"https://de2.api.radio-browser.info",
	"https://at1.api.radio-browser.info",
	"https://nl1.api.radio-browser.info",
	"https://fi1.api.radio-browser.info",
}

const userAgent = "CLIRadio/1.0 (+terminal radio player)"

type rbStation struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	URLResolved string `json:"url_resolved"`
	Codec       string `json:"codec"`
	Bitrate     int    `json:"bitrate"`
	Country     string `json:"country"`
	CountryCode string `json:"countrycode"`
	Tags        string `json:"tags"`
	Votes       int    `json:"votes"`
	Language    string `json:"language"`
}

func (s rbStation) toTrack() core.Track {
	u := s.URLResolved
	if u == "" {
		u = s.URL
	}
	country := s.Country
	if country == "" {
		country = s.CountryCode
	}
	return core.Track{
		Kind:    core.KindRadio,
		Name:    strings.TrimSpace(s.Name),
		URL:     u,
		Genre:   strings.ReplaceAll(s.Tags, ",", ", "),
		Country: country,
		Bitrate: s.Bitrate,
		Codec:   strings.ToUpper(s.Codec),
		Votes:   s.Votes,
	}
}

var httpClient = &http.Client{Timeout: 12 * time.Second}

func radioGet(ctx context.Context, path string, q url.Values) ([]core.Track, error) {
	var lastErr error
	for _, mirror := range radioMirrors {
		endpoint := mirror + path
		if len(q) > 0 {
			endpoint += "?" + q.Encode()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			lastErr = fmt.Errorf("radio-browser: HTTP %d", resp.StatusCode)
			continue
		}
		var raw []rbStation
		err = json.NewDecoder(resp.Body).Decode(&raw)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		out := make([]core.Track, 0, len(raw))
		seen := map[string]bool{}
		for _, s := range raw {
			t := s.toTrack()
			if t.URL == "" || t.Name == "" || seen[t.URL] {
				continue
			}
			seen[t.URL] = true
			out = append(out, t)
		}
		return out, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("radio-browser nicht erreichbar")
	}
	return nil, lastErr
}

// SearchRadio sucht Sender nach Name bzw. Tag.
func SearchRadio(ctx context.Context, query string) ([]core.Track, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return TopRadio(ctx)
	}
	q := url.Values{}
	q.Set("name", query)
	q.Set("limit", "80")
	q.Set("hidebroken", "true")
	q.Set("order", "clickcount")
	q.Set("reverse", "true")

	byName, err := radioGet(ctx, "/json/stations/search", q)
	if err != nil {
		return nil, err
	}
	if len(byName) >= 12 {
		return byName, nil
	}

	// Zu wenige Treffer: zusätzlich nach Genre/Tag suchen
	qt := url.Values{}
	qt.Set("tag", strings.ToLower(query))
	qt.Set("limit", "60")
	qt.Set("hidebroken", "true")
	qt.Set("order", "clickcount")
	qt.Set("reverse", "true")
	byTag, tagErr := radioGet(ctx, "/json/stations/search", qt)
	if tagErr != nil {
		return byName, nil
	}
	seen := map[string]bool{}
	for _, t := range byName {
		seen[t.URL] = true
	}
	for _, t := range byTag {
		if !seen[t.URL] {
			byName = append(byName, t)
		}
	}
	return byName, nil
}

// SearchRadioByTag sucht gezielt nach einem Genre-Tag.
func SearchRadioByTag(ctx context.Context, tag string) ([]core.Track, error) {
	q := url.Values{}
	q.Set("tag", strings.ToLower(strings.TrimSpace(tag)))
	q.Set("limit", "80")
	q.Set("hidebroken", "true")
	q.Set("order", "clickcount")
	q.Set("reverse", "true")
	return radioGet(ctx, "/json/stations/search", q)
}

// SearchRadioByCountry sucht Sender eines Landes (ISO-Code, z. B. "DE").
func SearchRadioByCountry(ctx context.Context, code string) ([]core.Track, error) {
	q := url.Values{}
	q.Set("countrycode", strings.ToUpper(strings.TrimSpace(code)))
	q.Set("limit", "100")
	q.Set("hidebroken", "true")
	q.Set("order", "clickcount")
	q.Set("reverse", "true")
	return radioGet(ctx, "/json/stations/search", q)
}

// TopRadio liefert die weltweit meistgehörten Sender.
func TopRadio(ctx context.Context) ([]core.Track, error) {
	q := url.Values{}
	q.Set("hidebroken", "true")
	return radioGet(ctx, "/json/stations/topclick/100", q)
}
