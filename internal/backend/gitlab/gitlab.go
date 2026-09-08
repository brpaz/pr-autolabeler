// Package gitlab implements backend.Backend against the GitLab REST API v4
// directly (no shelling out to glab), per ADR-0001.
package gitlab

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/brpaz/pr-autolabeler/internal/backend"
	"github.com/brpaz/pr-autolabeler/internal/rules"
)

const defaultBaseURL = "https://gitlab.com/api/v4"

const perPage = 100

// Client implements backend.Backend against the GitLab REST API v4.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL overrides the API base URL, for pointing at a test server or a
// self-hosted GitLab instance's API root (e.g. https://gitlab.example.com/api/v4).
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

type mergeRequestResponse struct {
	Title        string   `json:"title"`
	SourceBranch string   `json:"source_branch"`
	Draft        bool     `json:"draft"`
	Labels       []string `json:"labels"`
}

// diffEntry is one file entry from the "list merge request diffs" endpoint.
// old_path and new_path differ only for a renamed file; otherwise they're
// the same path.
type diffEntry struct {
	OldPath string `json:"old_path"`
	NewPath string `json:"new_path"`
}

type projectLabel struct {
	Name string `json:"name"`
}

type createLabelRequest struct {
	Name        string `json:"name"`
	Color       string `json:"color,omitempty"`
	Description string `json:"description,omitempty"`
}

type updateLabelsRequest struct {
	Labels string `json:"labels"`
}

// PRFacts implements backend.Backend.
func (c *Client) PRFacts(ctx context.Context, ref backend.Ref) (rules.PRFacts, error) {
	mr, err := c.mergeRequest(ctx, ref)
	if err != nil {
		return rules.PRFacts{}, fmt.Errorf("fetch merge request: %w", err)
	}

	changedPaths, err := c.changedPaths(ctx, ref)
	if err != nil {
		return rules.PRFacts{}, err
	}

	return rules.PRFacts{
		ChangedPaths: changedPaths,
		Title:        mr.Title,
		Branch:       mr.SourceBranch,
	}, nil
}

func (c *Client) mergeRequest(ctx context.Context, ref backend.Ref) (mergeRequestResponse, error) {
	var mr mergeRequestResponse
	path := fmt.Sprintf("/projects/%s/merge_requests/%d", projectPath(ref), ref.Number)
	if err := c.do(ctx, http.MethodGet, path, nil, &mr); err != nil {
		return mergeRequestResponse{}, err
	}
	return mr, nil
}

// changedPaths fetches every changed file across all pages of the merge
// request's diffs, contributing both sides of a renamed file's path.
//
// This uses GET .../diffs rather than the older GET .../changes endpoint,
// which GitLab deprecated in 15.7 in favor of the paginated diffs list;
// both return the same old_path/new_path shape per file.
func (c *Client) changedPaths(ctx context.Context, ref backend.Ref) ([]string, error) {
	var paths []string
	for page := 1; ; page++ {
		var diffs []diffEntry
		path := fmt.Sprintf("/projects/%s/merge_requests/%d/diffs?per_page=%d&page=%d",
			projectPath(ref), ref.Number, perPage, page)
		if err := c.do(ctx, http.MethodGet, path, nil, &diffs); err != nil {
			return nil, fmt.Errorf("fetch merge request diffs: %w", err)
		}
		for _, d := range diffs {
			paths = append(paths, d.NewPath)
			if d.OldPath != "" && d.OldPath != d.NewPath {
				paths = append(paths, d.OldPath)
			}
		}
		if len(diffs) < perPage {
			break
		}
	}
	return paths, nil
}

// CurrentLabels implements backend.Backend.
func (c *Client) CurrentLabels(ctx context.Context, ref backend.Ref) ([]string, error) {
	mr, err := c.mergeRequest(ctx, ref)
	if err != nil {
		return nil, fmt.Errorf("fetch current labels: %w", err)
	}
	return mr.Labels, nil
}

// EnsureLabel implements backend.Backend.
func (c *Client) EnsureLabel(ctx context.Context, ref backend.Ref, label backend.Label) error {
	exists, err := c.labelExists(ctx, ref, label.Name)
	if err != nil {
		return fmt.Errorf("check label %q: %w", label.Name, err)
	}
	if exists {
		return nil
	}

	createPath := fmt.Sprintf("/projects/%s/labels", projectPath(ref))
	body := createLabelRequest{
		Name:        label.Name,
		Color:       gitlabColor(label.Color),
		Description: label.Description,
	}
	if err := c.do(ctx, http.MethodPost, createPath, body, nil); err != nil {
		return fmt.Errorf("create label %q: %w", label.Name, err)
	}
	return nil
}

// labelExists paginates through the project's labels looking for an exact
// name match. Listing all pages (rather than relying on the API's "search"
// filter, whose match semantics aren't exact-match-only) keeps this
// unambiguous.
func (c *Client) labelExists(ctx context.Context, ref backend.Ref, name string) (bool, error) {
	for page := 1; ; page++ {
		var labels []projectLabel
		path := fmt.Sprintf("/projects/%s/labels?per_page=%d&page=%d", projectPath(ref), perPage, page)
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

// SetLabels implements backend.Backend. GitLab's merge request update
// endpoint replaces the full label set with a comma-separated string in one
// call; an empty names slice joins to "", which unassigns all labels.
func (c *Client) SetLabels(ctx context.Context, ref backend.Ref, names []string) error {
	path := fmt.Sprintf("/projects/%s/merge_requests/%d", projectPath(ref), ref.Number)
	body := updateLabelsRequest{Labels: strings.Join(names, ",")}
	if err := c.do(ctx, http.MethodPut, path, body, nil); err != nil {
		return fmt.Errorf("set labels: %w", err)
	}
	return nil
}

// projectPath builds GitLab's URL-encoded "namespace/project" :id path
// parameter from a Ref.
func projectPath(ref backend.Ref) string {
	return url.PathEscape(ref.Owner + "/" + ref.Repo)
}

// gitlabColor adapts a config color (plain hex, e.g. "1d76db", matching
// GitHub's format) to GitLab's required "#rrggbb" form. An empty color is
// left empty, letting GitLab choose a default.
func gitlabColor(color string) string {
	if color == "" || strings.HasPrefix(color, "#") {
		return color
	}
	return "#" + color
}

// apiError is returned by do when GitLab responds with a non-2xx status.
type apiError struct {
	StatusCode int
	Body       string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("gitlab api: status %d: %s", e.StatusCode, e.Body)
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
	req.Header.Set("PRIVATE-TOKEN", c.token)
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
