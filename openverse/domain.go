package openverse

import (
	"context"
	"errors"
	"fmt"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes openverse as a kit Domain: a driver that a multi-domain
// host (ant) enables with a single blank import,
//
//	import _ "github.com/tamnd/openverse-cli/openverse"
//
// exactly as a database/sql program enables a driver with `import _
// "github.com/lib/pq"`. The init below registers it; the host then routes
// openverse:// URIs to the operations Register installs. The same Domain also
// builds the standalone openverse binary (see cli.NewApp), so the binary and a
// host share one source of truth.
func init() { kit.Register(Domain{}) }

// Domain is the openverse driver. It carries no state; the per-run client is
// built by the factory Register hands to kit.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against, and
// the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "openverse",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "openverse",
			Short:  "Search Creative Commons licensed images and audio via the OpenVerse API.",
			Long: `Search Creative Commons licensed images and audio via the OpenVerse API.

openverse reads public OpenVerse data over plain HTTPS, shapes it into
clean records, and prints output that pipes into the rest of your tools. No API
key, nothing to run alongside it. Anonymous access returns up to 240 results
per query.`,
			Site: "openverse.org",
			Repo: "https://github.com/tamnd/openverse-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{Name: "images", Group: "read", List: true,
		Summary: "Search Creative Commons licensed images",
		Args:    []kit.Arg{{Name: "query", Help: "search terms"}}}, searchImages)

	kit.Handle(app, kit.OpMeta{Name: "audio", Group: "read", List: true,
		Summary: "Search Creative Commons licensed audio",
		Args:    []kit.Arg{{Name: "query", Help: "search terms"}}}, searchAudio)

	kit.Handle(app, kit.OpMeta{Name: "licenses", Group: "read", List: true,
		Summary: "List available Creative Commons license types"}, listLicenses)
}

// newClient builds the client from the host-resolved config, so a host and the
// standalone binary pace and identify themselves the same way.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClient()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.HTTP.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type mediaInput struct {
	Query    string  `kit:"arg" help:"search terms"`
	License  string  `kit:"flag" help:"license code (cc0, by, by-nc, by-nc-sa, by-nc-nd, by-nd, by-sa)"`
	Provider string  `kit:"flag" help:"content provider (flickr, jamendo, etc)"`
	PageSize int     `kit:"flag" help:"results per page (max 20 anonymous)"`
	Page     int     `kit:"flag" help:"page number (1-based)"`
	Limit    int     `kit:"flag,inherit" help:"max results"`
	Client   *Client `kit:"inject"`
}

type licensesInput struct {
	Client *Client `kit:"inject"`
}

// --- handlers ---

func searchImages(ctx context.Context, in mediaInput, emit func(*Image) error) error {
	results, err := in.Client.SearchImages(ctx, in.Query, ImageSearchParams{
		License:  in.License,
		Provider: in.Provider,
		PageSize: in.PageSize,
		Page:     in.Page,
	})
	if err != nil {
		return mapErr(err)
	}
	for i, img := range results {
		if in.Limit > 0 && i >= in.Limit {
			break
		}
		if err := emit(img); err != nil {
			return err
		}
	}
	return nil
}

func searchAudio(ctx context.Context, in mediaInput, emit func(*Audio) error) error {
	results, err := in.Client.SearchAudio(ctx, in.Query, AudioSearchParams{
		License:  in.License,
		Provider: in.Provider,
		PageSize: in.PageSize,
		Page:     in.Page,
	})
	if err != nil {
		return mapErr(err)
	}
	for i, audio := range results {
		if in.Limit > 0 && i >= in.Limit {
			break
		}
		if err := emit(audio); err != nil {
			return err
		}
	}
	return nil
}

func listLicenses(_ context.Context, _ licensesInput, emit func(*License) error) error {
	for _, l := range KnownLicenses() {
		if err := emit(l); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver: the URI-native string functions, pure and network-free ---

// Classify turns any accepted input (a UUID or a full API URL) into the
// canonical (type, id) pair so `ant resolve` and `ant url` touch no network.
func (Domain) Classify(input string) (uriType, id string, err error) {
	// Try to parse a full API URL like https://api.openverse.org/v1/images/uuid/
	if isURL(input) {
		typ, parsed := parseAPIURL(input)
		if parsed != "" {
			return typ, parsed, nil
		}
	}
	// Bare UUID or unknown: treat as image by default.
	if input == "" {
		return "", "", errs.Usage("unrecognized openverse reference: %q", input)
	}
	return "image", input, nil
}

// Locate is the inverse: the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "image":
		return fmt.Sprintf("%s/images/%s/", BaseURL, id), nil
	case "audio":
		return fmt.Sprintf("%s/audio/%s/", BaseURL, id), nil
	default:
		return "", errs.Usage("openverse has no resource type %q", uriType)
	}
}

// --- helpers ---

func isURL(s string) bool {
	return (len(s) >= 7 && s[:7] == "http://") || (len(s) >= 8 && s[:8] == "https://")
}

// parseAPIURL extracts the (type, id) from an OpenVerse API URL.
// Handles: https://api.openverse.org/v1/images/<uuid>/
//
//	https://api.openverse.org/v1/audio/<uuid>/
func parseAPIURL(rawURL string) (uriType, id string) {
	// Strip the base prefix and parse the rest.
	const prefix = "/v1/"
	idx := indexOf(rawURL, prefix)
	if idx < 0 {
		return "", ""
	}
	rest := rawURL[idx+len(prefix):]
	// rest = "images/<uuid>/" or "audio/<uuid>/"
	parts := splitPath(rest)
	if len(parts) < 2 {
		return "", ""
	}
	switch parts[0] {
	case "images":
		return "image", parts[1]
	case "audio":
		return "audio", parts[1]
	}
	return "", ""
}

func indexOf(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func splitPath(s string) []string {
	var parts []string
	for _, p := range splitSlash(s) {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

func splitSlash(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '/' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}

// mapErr converts a library error into the kit error kind that carries the
// right exit code, so a host renders the same outcomes the standalone binary does.
func mapErr(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return errs.NotFound("%s", err.Error())
	case errors.Is(err, ErrRateLimited):
		return errs.RateLimited("%s", err.Error())
	default:
		return err
	}
}
