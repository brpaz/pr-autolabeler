package label

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"
)

// Target identifies the backend, repo, and PR the tool should act on.
type Target struct {
	Backend string
	Owner   string
	Repo    string
	Number  int
	// BaseURL is the git hosting instance's URL. It is required for
	// self-hosted backends with no fixed default (Forgejo, Gitea) and
	// optional for GitHub and GitLab, where it overrides the API root for
	// GitHub Enterprise Server and self-hosted GitLab.
	BaseURL string
}

// resolveTarget auto-detects a Target from CI environment variables, then
// applies any --backend/--repo/--pr/--base-url flags on top, which take
// precedence.
func resolveTarget(cmd *cli.Command, getenv func(string) string) (Target, error) {
	target := detectFromGitHubActions(getenv)
	if target.Backend == "" {
		target = detectFromGiteaActions(getenv)
	}
	if target.Backend == "" {
		target = detectFromForgejoActions(getenv)
	}
	if target.Backend == "" {
		target = detectFromGitLabCI(getenv)
	}

	if v := cmd.String("backend"); v != "" {
		// A detected base URL belongs to the detected backend only.
		if v != target.Backend {
			target.BaseURL = ""
		}
		target.Backend = v
	}
	if v := cmd.String("repo"); v != "" {
		owner, repo, ok := strings.Cut(v, "/")
		if !ok {
			return Target{}, fmt.Errorf("--repo must be in owner/repo form, got %q", v)
		}
		target.Owner, target.Repo = owner, repo
	}
	if v := cmd.Int("pr"); v != 0 {
		target.Number = int(v)
	}
	if v := cmd.String("base-url"); v != "" {
		target.BaseURL = v
	}

	if target.Backend == "" {
		return Target{}, errors.New("could not determine backend: set --backend or run in a supported CI environment")
	}
	if target.Owner == "" || target.Repo == "" {
		return Target{}, errors.New("could not determine repo: set --repo owner/repo or run in a supported CI environment")
	}
	if target.Number == 0 {
		return Target{}, errors.New("could not determine PR number: set --pr or run in a supported CI environment")
	}
	if (target.Backend == "gitea" || target.Backend == "forgejo") && target.BaseURL == "" {
		return Target{}, fmt.Errorf("could not determine %s instance base URL: set --base-url or run in a supported CI environment", target.Backend)
	}
	return target, nil
}

// detectFromGitHubActions reads the GitHub Actions environment variables
// set on every workflow run, plus the pull_request event payload, to
// identify the backend/repo/PR without any flags.
func detectFromGitHubActions(getenv func(string) string) Target {
	var t Target
	if getenv("GITHUB_ACTIONS") != "true" {
		return t
	}
	// Gitea Actions and Forgejo Actions also set GITHUB_ACTIONS=true (and
	// other GITHUB_* aliases) for GitHub Actions compatibility; their own
	// markers are more specific, so defer to their detectors when present.
	if getenv("GITEA_ACTIONS") == "true" || getenv("FORGEJO_ACTIONS") == "true" {
		return t
	}
	t.Backend = "github"

	// GITHUB_API_URL points at the GitHub Enterprise Server API root on GHES
	// and at https://api.github.com on github.com.
	t.BaseURL = getenv("GITHUB_API_URL")

	if repo := getenv("GITHUB_REPOSITORY"); repo != "" {
		if owner, name, ok := strings.Cut(repo, "/"); ok {
			t.Owner, t.Repo = owner, name
		}
	}

	if n, ok := pullRequestNumberFromEvent(getenv("GITHUB_EVENT_PATH")); ok {
		t.Number = n
	}

	return t
}

// detectFromGiteaActions reads the Gitea Actions environment variables set
// on every workflow run, plus the pull_request event payload (Gitea Actions
// mirrors GitHub Actions' event payload shape), to identify the
// backend/repo/PR/instance URL without any flags. GITEA_ACTIONS is Gitea's
// own marker, distinct from the GITHUB_ACTIONS=true it also sets for
// compatibility.
func detectFromGiteaActions(getenv func(string) string) Target {
	var t Target
	if getenv("GITEA_ACTIONS") != "true" {
		return t
	}
	t.Backend = "gitea"

	if repo := getenv("GITHUB_REPOSITORY"); repo != "" {
		if owner, name, ok := strings.Cut(repo, "/"); ok {
			t.Owner, t.Repo = owner, name
		}
	}

	if n, ok := pullRequestNumberFromEvent(getenv("GITHUB_EVENT_PATH")); ok {
		t.Number = n
	}

	// GITHUB_SERVER_URL is set by Gitea Actions to the Gitea instance's own
	// URL (kept under the GITHUB_ prefix for GitHub Actions compatibility).
	t.BaseURL = getenv("GITHUB_SERVER_URL")

	return t
}

// detectFromForgejoActions reads the Forgejo Actions environment variables
// set on every workflow run, plus the pull_request event payload, to
// identify the backend/repo/PR/base URL without any flags. Forgejo Actions
// aims for GitHub Actions compatibility, including the event payload shape,
// so the same pullRequestNumberFromEvent parsing GitHub uses applies here.
func detectFromForgejoActions(getenv func(string) string) Target {
	var t Target
	if getenv("FORGEJO_ACTIONS") != "true" {
		return t
	}
	t.Backend = "forgejo"

	if repo := getenv("FORGEJO_REPOSITORY"); repo != "" {
		if owner, name, ok := strings.Cut(repo, "/"); ok {
			t.Owner, t.Repo = owner, name
		}
	}

	if n, ok := pullRequestNumberFromEvent(getenv("FORGEJO_EVENT_PATH")); ok {
		t.Number = n
	}

	// FORGEJO_API_URL is the instance's API endpoint, e.g.
	// "https://code.forgejo.org/api/v1" — already in the form the forgejo
	// backend client expects.
	t.BaseURL = getenv("FORGEJO_API_URL")

	return t
}

// detectFromGitLabCI reads the GitLab CI/CD predefined variables set on
// every merge request pipeline to identify the backend/repo/MR without any
// flags.
func detectFromGitLabCI(getenv func(string) string) Target {
	var t Target
	if getenv("GITLAB_CI") != "true" {
		return t
	}
	t.Backend = "gitlab"

	// CI_API_V4_URL is the API root of the instance running the pipeline, so
	// self-hosted GitLab works without extra configuration.
	t.BaseURL = getenv("CI_API_V4_URL")

	repo := getenv("CI_MERGE_REQUEST_PROJECT_PATH")
	if repo == "" {
		repo = getenv("CI_PROJECT_PATH")
	}
	if repo != "" {
		if owner, name, ok := strings.Cut(repo, "/"); ok {
			t.Owner, t.Repo = owner, name
		}
	}

	if n, err := strconv.Atoi(getenv("CI_MERGE_REQUEST_IID")); err == nil {
		t.Number = n
	}

	return t
}

func pullRequestNumberFromEvent(eventPath string) (int, bool) {
	if eventPath == "" {
		return 0, false
	}
	data, err := os.ReadFile(eventPath)
	if err != nil {
		return 0, false
	}

	var event struct {
		PullRequest struct {
			Number int `json:"number"`
		} `json:"pull_request"`
	}
	if err := json.Unmarshal(data, &event); err != nil || event.PullRequest.Number == 0 {
		return 0, false
	}
	return event.PullRequest.Number, true
}
