// Package openverse is the library behind the openverse command line:
// the HTTP client, request shaping, and the typed data models for the
// OpenVerse API at api.openverse.org.
//
// OpenVerse is WordPress's index of Creative Commons licensed images and audio.
// Anonymous access is free and works without an API key; each query returns up
// to 240 results (20 per page, 12 pages).
//
// The Client here is the spine every command shares. It sets a real User-Agent,
// paces requests so a busy session stays polite, and retries the transient
// failures (429 and 5xx) that any public API throws under load.
package openverse

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// DefaultUserAgent identifies the client to OpenVerse.
const DefaultUserAgent = "openverse-cli/0.1 (tamnd87@gmail.com)"

// Host is the API hostname.
const Host = "api.openverse.org"

// BaseURL is the versioned API root every request is built from.
const BaseURL = "https://api.openverse.org/v1"

// Client talks to the OpenVerse API over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	BaseURL   string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults: a 15s timeout, a 500ms
// minimum gap between requests, and three retries on transient errors.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 15 * time.Second},
		UserAgent: DefaultUserAgent,
		BaseURL:   BaseURL,
		Rate:      500 * time.Millisecond,
		Retries:   3,
	}
}

// Get fetches rawURL and returns the response body. It paces and retries
// according to the client's settings. The caller owns nothing extra; the body
// is read fully and closed here.
func (c *Client) Get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode == http.StatusNotFound {
		return nil, false, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// ErrNotFound is returned when the API responds with 404.
var ErrNotFound = fmt.Errorf("not found")

// ErrRateLimited is returned when the API responds with 429 after all retries.
var ErrRateLimited = fmt.Errorf("rate limited")

// --- wire types (internal) ---

type apiTag struct {
	Name string `json:"name"`
}

type apiImage struct {
	ID                string   `json:"id"`
	Title             string   `json:"title"`
	Creator           string   `json:"creator"`
	CreatorURL        string   `json:"creator_url"`
	URL               string   `json:"url"`
	Thumbnail         string   `json:"thumbnail"`
	DetailURL         string   `json:"detail_url"`
	ForeignLandingURL string   `json:"foreign_landing_url"`
	License           string   `json:"license"`
	LicenseVersion    string   `json:"license_version"`
	LicenseURL        string   `json:"license_url"`
	Provider          string   `json:"provider"`
	Source            string   `json:"source"`
	Width             int      `json:"width"`
	Height            int      `json:"height"`
	Tags              []apiTag `json:"tags"`
}

type apiAudio struct {
	ID                string   `json:"id"`
	Title             string   `json:"title"`
	Creator           string   `json:"creator"`
	CreatorURL        string   `json:"creator_url"`
	URL               string   `json:"url"`
	Thumbnail         string   `json:"thumbnail"`
	DetailURL         string   `json:"detail_url"`
	ForeignLandingURL string   `json:"foreign_landing_url"`
	License           string   `json:"license"`
	LicenseVersion    string   `json:"license_version"`
	LicenseURL        string   `json:"license_url"`
	Provider          string   `json:"provider"`
	Source            string   `json:"source"`
	Duration          int      `json:"duration"`
	BitRate           int      `json:"bit_rate"`
	SampleRate        int      `json:"sample_rate"`
	Tags              []apiTag `json:"tags"`
}

type imagesResponse struct {
	ResultCount int        `json:"result_count"`
	PageCount   int        `json:"page_count"`
	Results     []apiImage `json:"results"`
}

type audioResponse struct {
	ResultCount int        `json:"result_count"`
	PageCount   int        `json:"page_count"`
	Results     []apiAudio `json:"results"`
}

// --- public record types ---

// Image is one Creative Commons licensed image from OpenVerse.
type Image struct {
	ID                string   `json:"id" kit:"id" table:"id"`
	Title             string   `json:"title" table:"title"`
	Creator           string   `json:"creator,omitempty" table:"creator"`
	CreatorURL        string   `json:"creator_url,omitempty" table:"-"`
	URL               string   `json:"url" table:"url,url"`
	Thumbnail         string   `json:"thumbnail,omitempty" table:"-"`
	DetailURL         string   `json:"detail_url,omitempty" table:"-"`
	ForeignLandingURL string   `json:"foreign_landing_url,omitempty" table:"-"`
	License           string   `json:"license" table:"license"`
	LicenseVersion    string   `json:"license_version,omitempty" table:"-"`
	LicenseURL        string   `json:"license_url,omitempty" table:"-"`
	Provider          string   `json:"provider" table:"provider"`
	Source            string   `json:"source,omitempty" table:"-"`
	Width             int      `json:"width,omitempty" table:"width"`
	Height            int      `json:"height,omitempty" table:"height"`
	Tags              []string `json:"tags,omitempty" table:"tags"`
}

// Audio is one Creative Commons licensed audio track from OpenVerse.
type Audio struct {
	ID                string   `json:"id" kit:"id" table:"id"`
	Title             string   `json:"title" table:"title"`
	Creator           string   `json:"creator,omitempty" table:"creator"`
	CreatorURL        string   `json:"creator_url,omitempty" table:"-"`
	URL               string   `json:"url" table:"url,url"`
	Thumbnail         string   `json:"thumbnail,omitempty" table:"-"`
	DetailURL         string   `json:"detail_url,omitempty" table:"-"`
	ForeignLandingURL string   `json:"foreign_landing_url,omitempty" table:"-"`
	License           string   `json:"license" table:"license"`
	LicenseVersion    string   `json:"license_version,omitempty" table:"-"`
	LicenseURL        string   `json:"license_url,omitempty" table:"-"`
	Provider          string   `json:"provider" table:"provider"`
	Source            string   `json:"source,omitempty" table:"-"`
	Duration          int      `json:"duration,omitempty" table:"duration"`
	BitRate           int      `json:"bit_rate,omitempty" table:"bit_rate"`
	SampleRate        int      `json:"sample_rate,omitempty" table:"-"`
	Tags              []string `json:"tags,omitempty" table:"tags"`
}

// License describes a Creative Commons license type.
type License struct {
	Code        string `json:"code" table:"code"`
	Name        string `json:"name" table:"name"`
	URL         string `json:"url" table:"url,url"`
	Commercial  bool   `json:"commercial" table:"commercial"`
	Derivatives string `json:"derivatives" table:"derivatives"` // "yes", "no", "share-alike"
}

// --- client methods ---

// ImageSearchParams holds the optional filters for image search.
type ImageSearchParams struct {
	License  string
	Provider string
	PageSize int
	Page     int
}

// AudioSearchParams holds the optional filters for audio search.
type AudioSearchParams struct {
	License  string
	Provider string
	PageSize int
	Page     int
}

// SearchImages queries the /v1/images/ endpoint and returns the results.
func (c *Client) SearchImages(ctx context.Context, query string, p ImageSearchParams) ([]*Image, error) {
	u := c.buildURL("/images/", query, p.License, p.Provider, p.PageSize, p.Page)
	body, err := c.Get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp imagesResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse images response: %w", err)
	}
	out := make([]*Image, 0, len(resp.Results))
	for i := range resp.Results {
		out = append(out, imageFromAPI(&resp.Results[i]))
	}
	return out, nil
}

// SearchAudio queries the /v1/audio/ endpoint and returns the results.
func (c *Client) SearchAudio(ctx context.Context, query string, p AudioSearchParams) ([]*Audio, error) {
	u := c.buildURL("/audio/", query, p.License, p.Provider, p.PageSize, p.Page)
	body, err := c.Get(ctx, u)
	if err != nil {
		return nil, err
	}
	var resp audioResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("parse audio response: %w", err)
	}
	out := make([]*Audio, 0, len(resp.Results))
	for i := range resp.Results {
		out = append(out, audioFromAPI(&resp.Results[i]))
	}
	return out, nil
}

// KnownLicenses returns the static list of Creative Commons license types
// that OpenVerse supports. No API call is made.
func KnownLicenses() []*License {
	return []*License{
		{Code: "cc0", Name: "CC0 1.0 Universal", URL: "https://creativecommons.org/publicdomain/zero/1.0/", Commercial: true, Derivatives: "yes"},
		{Code: "pdm", Name: "Public Domain Mark 1.0", URL: "https://creativecommons.org/publicdomain/mark/1.0/", Commercial: true, Derivatives: "yes"},
		{Code: "by", Name: "Attribution 4.0 International", URL: "https://creativecommons.org/licenses/by/4.0/", Commercial: true, Derivatives: "yes"},
		{Code: "by-sa", Name: "Attribution-ShareAlike 4.0 International", URL: "https://creativecommons.org/licenses/by-sa/4.0/", Commercial: true, Derivatives: "share-alike"},
		{Code: "by-nd", Name: "Attribution-NoDerivatives 4.0 International", URL: "https://creativecommons.org/licenses/by-nd/4.0/", Commercial: true, Derivatives: "no"},
		{Code: "by-nc", Name: "Attribution-NonCommercial 4.0 International", URL: "https://creativecommons.org/licenses/by-nc/4.0/", Commercial: false, Derivatives: "yes"},
		{Code: "by-nc-sa", Name: "Attribution-NonCommercial-ShareAlike 4.0 International", URL: "https://creativecommons.org/licenses/by-nc-sa/4.0/", Commercial: false, Derivatives: "share-alike"},
		{Code: "by-nc-nd", Name: "Attribution-NonCommercial-NoDerivatives 4.0 International", URL: "https://creativecommons.org/licenses/by-nc-nd/4.0/", Commercial: false, Derivatives: "no"},
	}
}

// --- helpers ---

func (c *Client) buildURL(path, query, license, provider string, pageSize, page int) string {
	base := strings.TrimRight(c.BaseURL, "/") + path
	q := url.Values{}
	q.Set("q", query)
	if pageSize > 0 {
		q.Set("page_size", strconv.Itoa(pageSize))
	} else {
		q.Set("page_size", "20")
	}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if license != "" {
		q.Set("license", license)
	}
	if provider != "" {
		q.Set("provider", provider)
	}
	return base + "?" + q.Encode()
}

func flatTags(tags []apiTag) []string {
	if len(tags) == 0 {
		return nil
	}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		if t.Name != "" {
			out = append(out, t.Name)
		}
	}
	return out
}

func imageFromAPI(a *apiImage) *Image {
	return &Image{
		ID:                a.ID,
		Title:             a.Title,
		Creator:           a.Creator,
		CreatorURL:        a.CreatorURL,
		URL:               a.URL,
		Thumbnail:         a.Thumbnail,
		DetailURL:         a.DetailURL,
		ForeignLandingURL: a.ForeignLandingURL,
		License:           a.License,
		LicenseVersion:    a.LicenseVersion,
		LicenseURL:        a.LicenseURL,
		Provider:          a.Provider,
		Source:            a.Source,
		Width:             a.Width,
		Height:            a.Height,
		Tags:              flatTags(a.Tags),
	}
}

func audioFromAPI(a *apiAudio) *Audio {
	return &Audio{
		ID:                a.ID,
		Title:             a.Title,
		Creator:           a.Creator,
		CreatorURL:        a.CreatorURL,
		URL:               a.URL,
		Thumbnail:         a.Thumbnail,
		DetailURL:         a.DetailURL,
		ForeignLandingURL: a.ForeignLandingURL,
		License:           a.License,
		LicenseVersion:    a.LicenseVersion,
		LicenseURL:        a.LicenseURL,
		Provider:          a.Provider,
		Source:            a.Source,
		Duration:          a.Duration,
		BitRate:           a.BitRate,
		SampleRate:        a.SampleRate,
		Tags:              flatTags(a.Tags),
	}
}
