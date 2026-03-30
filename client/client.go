package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/galimru/apkdl-mcp/auth"
	"github.com/galimru/apkdl-mcp/internal/api"
	"github.com/galimru/apkdl-mcp/internal/debug"
)

// APIClient is the interface that tools use to interact with the Google Play FDFE API.
type APIClient interface {
	Details(ctx context.Context, pkg string) ([]byte, error)
	Search(ctx context.Context, query string) ([]byte, error)
	Purchase(ctx context.Context, pkg string, versionCode int64) error
	Delivery(ctx context.Context, pkg string, versionCode int64) ([]byte, error)
}

// APIError is returned when the server responds with a non-2xx status.
type APIError struct {
	URL    string
	Status int
	Body   []byte
}

func (e *APIError) Error() string {
	return fmt.Sprintf("API %s returned %d: %s", e.URL, e.Status, e.Body)
}

// IsNotFound reports whether err is a 404 API response.
func IsNotFound(err error) bool {
	var e *APIError
	return errors.As(err, &e) && e.Status == http.StatusNotFound
}

// Client makes authenticated requests to the Google Play FDFE API.
type Client struct {
	authClient *auth.Client
	httpClient *http.Client
}

// New creates an API client backed by the given auth.Client.
func New(a *auth.Client) *Client {
	var transport http.RoundTripper = http.DefaultTransport
	if os.Getenv("APKDL_DEBUG") != "" {
		transport = debug.NewTransport(transport)
	}
	return &Client{
		authClient: a,
		httpClient: &http.Client{Timeout: 30 * time.Second, Transport: transport},
	}
}

func (c *Client) buildHeaders(ctx context.Context) (map[string]string, error) {
	tok, err := c.authClient.Token(ctx)
	if err != nil {
		return nil, fmt.Errorf("get auth token: %w", err)
	}

	ua := tok.UserAgent
	if ua == "" {
		ua = api.DefaultUserAgent
	}

	headers := map[string]string{
		api.HeaderAuthorization: "Bearer " + tok.AuthToken,
		api.HeaderUserAgent:     ua,
		api.HeaderDFEDeviceID:   tok.GsfID,
		api.HeaderDFEClientID:   api.DFEClientID,
		api.HeaderDFECookie:     tok.DfeCookie,
		api.HeaderDFETargets:    api.DFEEncodedTarget,
		api.HeaderDFENetType:    "4",
		api.HeaderDFEFilters:    "",
		api.HeaderDFELang:       "en_US",
		api.HeaderDFEParams:     "timeoutMs=4000",
		api.HeaderDFENoPrefetch: "true",
		api.HeaderLimitAdTrack:  "false",
		api.HeaderAdID:          "",
		api.HeaderAcceptLang:    "en-US",
	}
	if tok.CheckinToken != "" {
		headers[api.HeaderDFECheckin] = tok.CheckinToken
	}
	if tok.ConfigToken != "" {
		headers[api.HeaderDFEConfig] = tok.ConfigToken
	}
	if tok.MccMnc != "" {
		headers[api.HeaderDFEMCCMNC] = tok.MccMnc
	}
	return headers, nil
}

func (c *Client) doRequest(ctx context.Context, method, rawURL, contentType string, body []byte) ([]byte, int, error) {
	headers, err := c.buildHeaders(ctx)
	if err != nil {
		return nil, 0, err
	}

	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
	if err != nil {
		return nil, 0, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", api.ContentTypeProtobuf)
	req.Header.Set("Accept", api.ContentTypeProtobuf)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	return respBody, resp.StatusCode, err
}

func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	body, status, err := c.doRequest(ctx, http.MethodGet, rawURL, "", nil)
	if err != nil {
		return nil, err
	}
	if status == http.StatusUnauthorized {
		c.authClient.Invalidate()
		body, status, err = c.doRequest(ctx, http.MethodGet, rawURL, "", nil)
		if err != nil {
			return nil, err
		}
	}
	if status < 200 || status >= 300 {
		return nil, &APIError{URL: rawURL, Status: status, Body: body}
	}
	return body, nil
}

// Details fetches raw protobuf app details for the given package name.
func (c *Client) Details(ctx context.Context, pkg string) ([]byte, error) {
	return c.get(ctx, api.DetailsURL+"?doc="+pkg)
}

// Search fetches raw protobuf search results for the given query.
func (c *Client) Search(ctx context.Context, query string) ([]byte, error) {
	escaped := strings.ReplaceAll(query, " ", "+")
	return c.get(ctx, api.SearchURL+"?q="+escaped+"&c=3")
}

// Purchase initiates a free app install (required before Delivery).
// Non-2xx responses are treated as non-fatal (app may already be "purchased").
func (c *Client) Purchase(ctx context.Context, pkg string, versionCode int64) error {
	body := []byte(fmt.Sprintf("doc=%s&ot=1&vc=%d", pkg, versionCode))
	_, status, err := c.doRequest(ctx, http.MethodPost, api.PurchaseURL, api.ContentTypeForm, body)
	if err != nil {
		return err
	}
	// 200 or 204 = success; anything else is treated as non-fatal.
	_ = status
	return nil
}

// Delivery fetches raw protobuf download URLs for the given package and version.
func (c *Client) Delivery(ctx context.Context, pkg string, versionCode int64) ([]byte, error) {
	url := fmt.Sprintf("%s?doc=%s&ot=1&vc=%d", api.DeliveryURL, pkg, versionCode)
	return c.get(ctx, url)
}
