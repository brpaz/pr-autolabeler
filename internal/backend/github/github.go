// Package github implements backend.Backend against the GitHub REST API
// directly (no shelling out to gh), per ADR-0001.
package github

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/brpaz/pr-autolabeler/internal/backend"
	"github.com/brpaz/pr-autolabeler/internal/rules"
)

const defaultBaseURL = "https://api.github.com"

const perPage = 100

// Client implements backend.Backend against the GitHub REST API.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL overrides the API base URL, for pointing at a test server.
func WithBaseURL(u string) Option {
	return func(c *Client) { c.baseURL = u }
}

// WithHTTPClient overrides the underlying *http.Client.
func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) { c.http = h }
}

// New returns a Client authenticated with token.
func New(token string, opts ...Option) *Client {
	c := &Client{
		baseURL: defaultBaseURL,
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

type pullRequestFile struct {
	Filename         string `json:"filename"`
	PreviousFilename string `json:"previous_filename"`
}

type issueLabel struct {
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
// both the old and new path for a renamed file.
func (c *Client) changedPaths(ctx context.Context, ref backend.Ref) ([]string, error) {
	var paths []string
	for page := 1; ; page++ {
		var files []pullRequestFile
		path := fmt.Sprintf("/repos/%s/%s/pulls/%d/files?per_page=%d&page=%d",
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
	var labels []issueLabel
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

// EnsureLabel implements backend.Backend.
func (c *Client) EnsureLabel(ctx context.Context, ref backend.Ref, label backend.Label) error {
	getPath := fmt.Sprintf("/repos/%s/%s/labels/%s", ref.Owner, ref.Repo, url.PathEscape(label.Name))
	err := c.do(ctx, http.MethodGet, getPath, nil, nil)
	if err == nil {
		return nil // already exists
	}
	var apiErr *apiError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusNotFound {
		return fmt.Errorf("check label %q: %w", label.Name, err)
	}

	createPath := fmt.Sprintf("/repos/%s/%s/labels", ref.Owner, ref.Repo)
	body := createLabelRequest{
		Name:        label.Name,
		Color:       label.Color,
		Description: label.Description,
	}
	if err := c.do(ctx, http.MethodPost, createPath, body, nil); err != nil {
		return fmt.Errorf("create label %q: %w", label.Name, err)
	}
	return nil
}

// SetLabels implements backend.Backend. GitHub's issues labels endpoint
// replaces the full label set in one call.
func (c *Client) SetLabels(ctx context.Context, ref backend.Ref, names []string) error {
	path := fmt.Sprintf("/repos/%s/%s/issues/%d/labels", ref.Owner, ref.Repo, ref.Number)
	body := setLabelsRequest{Labels: names}
	if err := c.do(ctx, http.MethodPut, path, body, nil); err != nil {
		return fmt.Errorf("set labels: %w", err)
	}
	return nil
}

// apiError is returned by do when GitHub responds with a non-2xx status.
type apiError struct {
	StatusCode int
	Body       string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("github api: status %d: %s", e.StatusCode, e.Body)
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
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+c.token)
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
