package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/galimru/apkdl-mcp/internal/api"
	"github.com/galimru/apkdl-mcp/internal/profiles"
)

const maxTokenAge = 50 * time.Minute

// TokenCache holds the auth token and related fields from the dispenser response.
type TokenCache struct {
	AuthToken    string  `json:"authToken"`
	GsfID        string  `json:"gsfId"`
	DfeCookie    string  `json:"dfeCookie"`
	CheckinToken string  `json:"deviceCheckInConsistencyToken,omitempty"`
	ConfigToken  string  `json:"deviceConfigToken,omitempty"`
	UserAgent    string  `json:"userAgent,omitempty"`
	MccMnc       string  `json:"mccMnc,omitempty"`
	CachedAt     float64 `json:"_cached_at"`
}

// Client manages anonymous auth tokens from an Aurora Store token dispenser.
type Client struct {
	mu           sync.Mutex
	arch         string
	dispenserURL string
	httpClient   *http.Client
	cached       *TokenCache
}

// New creates an auth Client for the given arch ("arm64" or "armv7") and dispenser URL.
// If dispenserURL is empty, the default Aurora Store dispenser is used.
func New(arch, dispenserURL string) *Client {
	if dispenserURL == "" {
		dispenserURL = api.DefaultDispenserURL
	}
	return &Client{
		arch:         arch,
		dispenserURL: dispenserURL,
		httpClient:   &http.Client{Timeout: 30 * time.Second},
	}
}

// Token returns a valid cached token, refreshing if expired or not yet fetched.
func (c *Client) Token(ctx context.Context) (*TokenCache, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.cached == nil {
		if tok := loadCached(c.arch); tok != nil && isFresh(tok) {
			c.cached = tok
		}
	}

	if c.cached != nil && isFresh(c.cached) {
		return c.cached, nil
	}

	tok, err := c.fetchToken(ctx)
	if err != nil {
		return nil, err
	}
	c.cached = tok
	if err := saveCached(tok, c.arch); err != nil {
		// Non-fatal: token still works for this session.
		fmt.Fprintf(os.Stderr, "apkdl-mcp: warning: could not cache auth token: %v\n", err)
	}
	return tok, nil
}

// Invalidate clears the in-memory token cache, forcing a refresh on next call.
func (c *Client) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cached = nil
}

func isFresh(tok *TokenCache) bool {
	cached := time.Unix(int64(tok.CachedAt), 0)
	return time.Since(cached) < maxTokenAge
}

func (c *Client) fetchToken(ctx context.Context) (*TokenCache, error) {
	profs := profiles.Load(c.arch)
	if len(profs) == 0 {
		return nil, fmt.Errorf("no device profiles available for arch %q", c.arch)
	}

	for _, p := range profs {
		tok, err := c.tryProfile(ctx, p)
		if err != nil {
			continue
		}
		return tok, nil
	}
	return nil, fmt.Errorf("all device profiles rejected by dispenser %s", c.dispenserURL)
}

func (c *Client) tryProfile(ctx context.Context, p profiles.Profile) (*TokenCache, error) {
	body, err := json.Marshal(p.Data)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.dispenserURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", api.DispenserUserAgent)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("dispenser returned %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	// Parse raw response to extract all fields.
	var raw struct {
		AuthToken    string `json:"authToken"`
		GsfID        string `json:"gsfId"`
		DfeCookie    string `json:"dfeCookie"`
		CheckinToken string `json:"deviceCheckInConsistencyToken"`
		ConfigToken  string `json:"deviceConfigToken"`
		DeviceInfo   struct {
			UserAgentString string `json:"userAgentString"`
			MccMnc          string `json:"mccMnc"`
		} `json:"deviceInfoProvider"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse dispenser response: %w", err)
	}
	if raw.AuthToken == "" {
		return nil, fmt.Errorf("dispenser returned no authToken")
	}

	return &TokenCache{
		AuthToken:    raw.AuthToken,
		GsfID:        raw.GsfID,
		DfeCookie:    raw.DfeCookie,
		CheckinToken: raw.CheckinToken,
		ConfigToken:  raw.ConfigToken,
		UserAgent:    raw.DeviceInfo.UserAgentString,
		MccMnc:       raw.DeviceInfo.MccMnc,
		CachedAt:     float64(time.Now().Unix()),
	}, nil
}

func cachePath(arch string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Sprintf("auth-%s.json", arch)
	}
	return filepath.Join(home, ".config", "apkdl-mcp", fmt.Sprintf("auth-%s.json", arch))
}

func loadCached(arch string) *TokenCache {
	data, err := os.ReadFile(cachePath(arch))
	if err != nil {
		return nil
	}
	var tok TokenCache
	if err := json.Unmarshal(data, &tok); err != nil {
		return nil
	}
	if tok.AuthToken == "" {
		return nil
	}
	return &tok
}

func saveCached(tok *TokenCache, arch string) error {
	path := cachePath(arch)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(tok, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}
