package openverse

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the URI driver's pure string functions
// and the host wiring (mint, body, resolve), which need no network. The client's
// HTTP behaviour is covered in openverse_test.go.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "openverse" {
		t.Errorf("Scheme = %q, want openverse", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "openverse" {
		t.Errorf("Identity.Binary = %q, want openverse", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"abc-123", "image", "abc-123"},
		{"some-uuid-here", "image", "some-uuid-here"},
		{"https://api.openverse.org/v1/images/abc-123/", "image", "abc-123"},
		{"https://api.openverse.org/v1/audio/xyz-456/", "audio", "xyz-456"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		uriType string
		id      string
		want    string
	}{
		{"image", "abc-123", "https://api.openverse.org/v1/images/abc-123/"},
		{"audio", "xyz-456", "https://api.openverse.org/v1/audio/xyz-456/"},
	}
	for _, tc := range cases {
		got, err := Domain{}.Locate(tc.uriType, tc.id)
		if err != nil || got != tc.want {
			t.Errorf("Locate(%q, %q) = (%q, %v), want (%q, nil)", tc.uriType, tc.id, got, err, tc.want)
		}
	}

	// Unknown type should error.
	_, err := Domain{}.Locate("video", "abc-123")
	if err == nil {
		t.Error("Locate with unknown type should return error")
	}
}

// TestHostWiring mounts the driver in a kit Host and checks the host-level
// functions: domain discovery, resolve, and URI classification.
func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	// The domain should be registered and discoverable.
	domains := h.Domains()
	found := false
	for _, d := range domains {
		if d == "openverse" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("openverse domain not found in host domains: %v", domains)
	}

	// ResolveOn turns a bare id into a URI using the domain's Classify.
	got, err := h.ResolveOn("openverse", "some-uuid")
	if err != nil || got.String() != "openverse://image/some-uuid" {
		t.Errorf("ResolveOn = (%q, %v), want openverse://image/some-uuid", got.String(), err)
	}
}

func TestParseAPIURL(t *testing.T) {
	cases := []struct {
		url     string
		wantTyp string
		wantID  string
	}{
		{"https://api.openverse.org/v1/images/abc-123/", "image", "abc-123"},
		{"https://api.openverse.org/v1/audio/xyz-456/", "audio", "xyz-456"},
		{"https://api.openverse.org/v1/images/no-trailing-slash", "image", "no-trailing-slash"},
	}
	for _, tc := range cases {
		typ, id := parseAPIURL(tc.url)
		if typ != tc.wantTyp || id != tc.wantID {
			t.Errorf("parseAPIURL(%q) = (%q, %q), want (%q, %q)",
				tc.url, typ, id, tc.wantTyp, tc.wantID)
		}
	}
}
