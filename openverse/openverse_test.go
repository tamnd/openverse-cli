package openverse

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0 // no pacing in the test

	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0
	c.Retries = 5

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestSearchImages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/images/" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if q := r.URL.Query().Get("q"); q != "mountain" {
			t.Errorf("q = %q, want mountain", q)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"result_count": 240,
			"page_count":   24,
			"results": []map[string]interface{}{
				{
					"id":       "abc-123",
					"title":    "Mountain View",
					"creator":  "Test Creator",
					"url":      "https://example.com/image.jpg",
					"license":  "cc0",
					"provider": "flickr",
					"width":    1024,
					"height":   768,
					"tags":     []map[string]interface{}{{"name": "mountain"}, {"name": "sunset"}},
				},
			},
		})
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0
	c.BaseURL = srv.URL

	results, err := c.SearchImages(context.Background(), "mountain", ImageSearchParams{PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	img := results[0]
	if img.ID != "abc-123" {
		t.Errorf("ID = %q, want abc-123", img.ID)
	}
	if img.Title != "Mountain View" {
		t.Errorf("Title = %q, want Mountain View", img.Title)
	}
	if img.Creator != "Test Creator" {
		t.Errorf("Creator = %q, want Test Creator", img.Creator)
	}
	if img.License != "cc0" {
		t.Errorf("License = %q, want cc0", img.License)
	}
	if img.Provider != "flickr" {
		t.Errorf("Provider = %q, want flickr", img.Provider)
	}
	if img.Width != 1024 {
		t.Errorf("Width = %d, want 1024", img.Width)
	}
	if img.Height != 768 {
		t.Errorf("Height = %d, want 768", img.Height)
	}
	if len(img.Tags) != 2 || img.Tags[0] != "mountain" || img.Tags[1] != "sunset" {
		t.Errorf("Tags = %v, want [mountain sunset]", img.Tags)
	}
}

func TestSearchAudio(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/audio/" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if q := r.URL.Query().Get("q"); q != "jazz" {
			t.Errorf("q = %q, want jazz", q)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"result_count": 10,
			"page_count":   1,
			"results": []map[string]interface{}{
				{
					"id":          "xyz-456",
					"title":       "Jazz Melody",
					"creator":     "Jazz Artist",
					"url":         "https://example.com/audio.mp3",
					"license":     "by",
					"provider":    "jamendo",
					"duration":    180,
					"bit_rate":    128000,
					"sample_rate": 44100,
					"tags":        []map[string]interface{}{{"name": "jazz"}, {"name": "piano"}},
				},
			},
		})
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0
	c.BaseURL = srv.URL

	results, err := c.SearchAudio(context.Background(), "jazz", AudioSearchParams{PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	audio := results[0]
	if audio.ID != "xyz-456" {
		t.Errorf("ID = %q, want xyz-456", audio.ID)
	}
	if audio.Title != "Jazz Melody" {
		t.Errorf("Title = %q, want Jazz Melody", audio.Title)
	}
	if audio.Creator != "Jazz Artist" {
		t.Errorf("Creator = %q, want Jazz Artist", audio.Creator)
	}
	if audio.License != "by" {
		t.Errorf("License = %q, want by", audio.License)
	}
	if audio.Provider != "jamendo" {
		t.Errorf("Provider = %q, want jamendo", audio.Provider)
	}
	if audio.Duration != 180 {
		t.Errorf("Duration = %d, want 180", audio.Duration)
	}
	if audio.BitRate != 128000 {
		t.Errorf("BitRate = %d, want 128000", audio.BitRate)
	}
	if len(audio.Tags) != 2 || audio.Tags[0] != "jazz" || audio.Tags[1] != "piano" {
		t.Errorf("Tags = %v, want [jazz piano]", audio.Tags)
	}
}

func TestKnownLicenses(t *testing.T) {
	licenses := KnownLicenses()
	if len(licenses) == 0 {
		t.Fatal("KnownLicenses returned empty list")
	}
	found := false
	for _, l := range licenses {
		if l.Code == "cc0" {
			found = true
			if !l.Commercial {
				t.Error("cc0 should be commercial")
			}
			if l.Derivatives != "yes" {
				t.Errorf("cc0 derivatives = %q, want yes", l.Derivatives)
			}
		}
	}
	if !found {
		t.Error("cc0 license not found in KnownLicenses")
	}
}

func TestFlatTags(t *testing.T) {
	tags := []apiTag{{Name: "mountain"}, {Name: "sunset"}, {Name: ""}}
	got := flatTags(tags)
	if len(got) != 2 {
		t.Fatalf("flatTags = %v, want 2 elements", got)
	}
	if got[0] != "mountain" || got[1] != "sunset" {
		t.Errorf("flatTags = %v, want [mountain sunset]", got)
	}
}

func TestBuildURL(t *testing.T) {
	c := NewClient()
	c.BaseURL = "https://api.openverse.org/v1"

	u := c.buildURL("/images/", "ocean sunset", "cc0", "flickr", 10, 2)
	if u == "" {
		t.Fatal("buildURL returned empty string")
	}
	// Verify it contains expected params.
	for _, want := range []string{"q=ocean+sunset", "license=cc0", "provider=flickr", "page_size=10", "page=2"} {
		if indexOf(u, want) < 0 {
			t.Errorf("URL %q missing %q", u, want)
		}
	}
}
