// Package gitea implements backend.Backend against the Gitea REST API
// (/api/v1) directly (no shelling out to tea), per ADR-0001.
package gitea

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

// filesPerPage is the page size used when paginating a pull request's
// changed files.
const filesPerPage = 50

// Client implements backend.Backend against a Gitea instance's REST API.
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

// New returns a Client authenticated with token against the Gitea instance
// at instanceURL (e.g. "https://git.example.com"). Unlike GitHub, Gitea has
// no default: every instance is self-hosted, so the caller must always
// supply one (from --base-url or an auto-detected CI environment variable).
func New(token, instanceURL string, opts ...Option) *Client {
	c := &Client{
		baseURL: strings.TrimRight(instanceURL, "/") + "/api/v1",
		token:   token,
		http:    http.DefaultClient,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

var _ backend.Backend = (*Client)(nil)

type pullRequestResponse struct {
	Title string `json:"title"`
	Draft bool   `json:"draft"`
	Head  struct {
		Ref string `json:"ref"`
	} `json:"head"`
}

// changedFile mirrors Gitea's ChangedFile shape. A rename carries the new
// path in Filename and the old path in PreviousFilename.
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

type setLabelsRequest struct {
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
// both the old and new path for a renamed file. Gitea's ChangedFile carries
// PreviousFilename for renames, the same shape GitHub uses.
func (c *Client) changedPaths(ctx context.Context, ref backend.Ref) ([]string, error) {
	var paths []string
	for page := 1; ; page++ {
		var files []changedFile
		path := fmt.Sprintf("/repos/%s/%s/pulls/%d/files?limit=%d&page=%d",
			ref.Owner, ref.Repo, ref.Number, filesPerPage, page)
		if err := c.do(ctx, http.MethodGet, path, nil, &files); err != nil {
			return nil, fmt.Errorf("fetch pull request files: %w", err)
		}
		for _, f := range files {
			paths = append(paths, f.Filename)
			if f.PreviousFilename != "" {
				paths = append(paths, f.PreviousFilename)
			}
		}
		if len(files) < filesPerPage {
			break
		}
	}
	return paths, nil
}

// CurrentLabels implements backend.Backend. Gitea PRs share their issue's
// labels endpoint.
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

// EnsureLabel implements backend.Backend. Gitea has no get-label-by-name
// endpoint (only by numeric id), so existence is checked by listing the
// repo's labels rather than probing a single-label path.
func (c *Client) EnsureLabel(ctx context.Context, ref backend.Ref, l backend.Label) error {
	listPath := fmt.Sprintf("/repos/%s/%s/labels", ref.Owner, ref.Repo)
	var existing []label
	if err := c.do(ctx, http.MethodGet, listPath, nil, &existing); err != nil {
		return fmt.Errorf("list labels: %w", err)
	}
	for _, e := range existing {
		if e.Name == l.Name {
			return nil // already exists
		}
	}

	color := l.Color
	if color != "" && !strings.HasPrefix(color, "#") {
		color = "#" + color // Gitea requires a leading '#', unlike GitHub
	}
	body := createLabelRequest{
		Name:        l.Name,
		Color:       color,
		Description: l.Description,
	}
	if err := c.do(ctx, http.MethodPost, listPath, body, nil); err != nil {
		return fmt.Errorf("create label %q: %w", l.Name, err)
	}
	return nil
}

// SetLabels implements backend.Backend. Gitea's issue labels endpoint
// replaces the full label set in one call and accepts label names.
func (c *Client) SetLabels(ctx context.Context, ref backend.Ref, names []string) error {
	path := fmt.Sprintf("/repos/%s/%s/issues/%d/labels", ref.Owner, ref.Repo, ref.Number)
	body := setLabelsRequest{Labels: names}
	if err := c.do(ctx, http.MethodPut, path, body, nil); err != nil {
		return fmt.Errorf("set labels: %w", err)
	}
	return nil
}

// apiError is returned by do when Gitea responds with a non-2xx status.
type apiError struct {
	StatusCode int
	Body       string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("gitea api: status %d: %s", e.StatusCode, e.Body)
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
	// Gitea expects the literal word "token" before a personal access
	// token, distinct from GitHub's "Bearer" scheme.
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
