// Package forgejo implements backend.Backend against a Forgejo instance's
// REST API directly (no shelling out to tea), per ADR-0001. The API is Gitea
// API v1 compatible, so this client is expected to share its shape with a
// future Gitea adapter.
//
// Unlike GitHub or GitLab, Forgejo has no public multi-tenant SaaS instance,
// so there is no default base URL: callers must always supply one (from
// --base-url or auto-detected from Forgejo Actions' FORGEJO_API_URL).
package forgejo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/brpaz/pr-autolabeler/internal/backend"
	"github.com/brpaz/pr-autolabeler/internal/rules"
)

// perPage is the page size used for every paginated list request.
const perPage = 50

// Client implements backend.Backend against the Forgejo REST API (API v1).
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// Option configures a Client.
type Option func(*Client)

// WithHTTPClient overrides the underlying *http.Client.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) { c.http = h }
}

// New returns a Client authenticated with token against the Forgejo instance
// at baseURL. baseURL may be either the instance root (e.g.
// "https://forge.example.com") or the full API endpoint (e.g.
// "https://forge.example.com/api/v1", the form Forgejo Actions exposes via
// FORGEJO_API_URL) — both are normalized to the same API root.
func New(baseURL, token string, opts ...Option) *Client {
	c := &Client{
		baseURL: normalizeBaseURL(baseURL),
		token:   token,
		http:    http.DefaultClient,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// normalizeBaseURL strips a trailing slash and ensures the API's "/api/v1"
// base path is present exactly once, regardless of whether raw already
// includes it.
func normalizeBaseURL(raw string) string {
	u := strings.TrimSuffix(raw, "/")
	if strings.HasSuffix(u, "/api/v1") {
		return u
	}
	return u + "/api/v1"
}

var _ backend.Backend = (*Client)(nil)

type pullRequestResponse struct {
	Title string `json:"title"`
	Draft bool   `json:"draft"`
	Head  struct {
		Ref string `json:"ref"`
	} `json:"head"`
}

// changedFile mirrors Forgejo's ChangedFile API schema: a rename surfaces
// both Filename (new path) and PreviousFilename (old path), the same shape
// GitHub uses.
type changedFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
}

type label struct {
	Name string `json:"name"`
}

type createLabelRequest struct {
	Name        string `json:"name"`
	Color       string `json:"color,omitempty"`
	Description string `json:"description,omitempty"`
}

// issueLabelsRequest replaces an issue's (or PR's) full label set. Forgejo
// accepts either label IDs or label names in this field; we always send
// names.
type issueLabelsRequest struct {
	Labels []string `json:"labels"`
}

// PRFacts implements backend.Backend.
func (c *Client) PRFacts(ctx context.Context, ref backend.Ref) (rules.PRFacts, error) {
	var pr pullRequestResponse
	path := fmt.Sprintf("/repos/%s/%s/pulls/%d", ref.Owner, ref.Repo, ref.Number)
	if err := c.do(ctx, http.MethodGet, path, nil, &pr); err != nil {
		return rules.PRFacts{}, fmt.Errorf("fetch pull request: %w", err)
	}

	changedPaths, err := c.changedPaths(ctx, ref)
	if err != nil {
		return rules.PRFacts{}, err
	}

	return rules.PRFacts{
		ChangedPaths: changedPaths,
		Title:        pr.Title,
		Branch:       pr.Head.Ref,
	}, nil
}

// changedPaths fetches every changed file across all pages, contributing
// both the old and new path for a renamed file.
func (c *Client) changedPaths(ctx context.Context, ref backend.Ref) ([]string, error) {
	var paths []string
	for page := 1; ; page++ {
		var files []changedFile
		path := fmt.Sprintf("/repos/%s/%s/pulls/%d/files?limit=%d&page=%d",
			ref.Owner, ref.Repo, ref.Number, perPage, page)
		if err := c.do(ctx, http.MethodGet, path, nil, &files); err != nil {
			return nil, fmt.Errorf("fetch pull request files: %w", err)
		}
		for _, f := range files {
			paths = append(paths, f.Filename)
			if f.PreviousFilename != "" {
				paths = append(paths, f.PreviousFilename)
			}
		}
		if len(files) < perPage {
			break
		}
	}
	return paths, nil
}

// CurrentLabels implements backend.Backend.
func (c *Client) CurrentLabels(ctx context.Context, ref backend.Ref) ([]string, error) {
	var labels []label
	path := fmt.Sprintf("/repos/%s/%s/issues/%d/labels", ref.Owner, ref.Repo, ref.Number)
	if err := c.do(ctx, http.MethodGet, path, nil, &labels); err != nil {
		return nil, fmt.Errorf("fetch current labels: %w", err)
	}

	names := make([]string, len(labels))
	for i, l := range labels {
		names[i] = l.Name
	}
	return names, nil
}

// EnsureLabel implements backend.Backend. Forgejo's API v1 has no
// get-label-by-name endpoint (only by numeric ID), so existence is checked
// by paging through the repo's labels and matching on name.
func (c *Client) EnsureLabel(ctx context.Context, ref backend.Ref, l backend.Label) error {
	exists, err := c.labelExists(ctx, ref, l.Name)
	if err != nil {
		return fmt.Errorf("check label %q: %w", l.Name, err)
	}
	if exists {
		return nil
	}

	createPath := fmt.Sprintf("/repos/%s/%s/labels", ref.Owner, ref.Repo)
	body := createLabelRequest{
		Name:        l.Name,
		Color:       l.Color,
		Description: l.Description,
	}
	if err := c.do(ctx, http.MethodPost, createPath, body, nil); err != nil {
		return fmt.Errorf("create label %q: %w", l.Name, err)
	}
	return nil
}

func (c *Client) labelExists(ctx context.Context, ref backend.Ref, name string) (bool, error) {
	for page := 1; ; page++ {
		var labels []label
		path := fmt.Sprintf("/repos/%s/%s/labels?limit=%d&page=%d", ref.Owner, ref.Repo, perPage, page)
		if err := c.do(ctx, http.MethodGet, path, nil, &labels); err != nil {
			return false, err
		}
		for _, l := range labels {
			if l.Name == name {
				return true, nil
			}
		}
		if len(labels) < perPage {
			return false, nil
		}
	}
}

// SetLabels implements backend.Backend. Forgejo's issue labels endpoint
// replaces the full label set in one call.
func (c *Client) SetLabels(ctx context.Context, ref backend.Ref, names []string) error {
	path := fmt.Sprintf("/repos/%s/%s/issues/%d/labels", ref.Owner, ref.Repo, ref.Number)
	body := issueLabelsRequest{Labels: names}
	if err := c.do(ctx, http.MethodPut, path, body, nil); err != nil {
		return fmt.Errorf("set labels: %w", err)
	}
	return nil
}

// apiError is returned by do when Forgejo responds with a non-2xx status.
type apiError struct {
	StatusCode int
	Body       string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("forgejo api: status %d: %s", e.StatusCode, e.Body)
}

// do sends an authenticated request to path, encoding reqBody as the JSON
// request body when non-nil and decoding the response into respBody when
// non-nil.
func (c *Client) do(ctx context.Context, method, path string, reqBody, respBody any) error {
	var buf bytes.Buffer
	if reqBody != nil {
		if err := json.NewEncoder(&buf).Encode(reqBody); err != nil {
			return fmt.Errorf("encode request body: %w", err)
		}
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, &buf)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	// Forgejo (and Gitea) require the "token" auth scheme rather than
	// "Bearer" for personal access tokens.
	req.Header.Set("Authorization", "token "+c.token)
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var body bytes.Buffer
		_, _ = body.ReadFrom(resp.Body)
		return &apiError{StatusCode: resp.StatusCode, Body: body.String()}
	}

	if respBody == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(respBody); err != nil {
		return fmt.Errorf("decode response body: %w", err)
	}
	return nil
}
