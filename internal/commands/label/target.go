package label

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/urfave/cli/v3"
)

// Target identifies the backend, repo, and PR the tool should act on.
type Target struct {
	Backend string
	Owner   string
	Repo    string
	Number  int
	// BaseURL is the git hosting instance's API base URL. It is only
	// meaningful (and required) for self-hosted backends with no fixed
	// default, such as Forgejo and Gitea.
	BaseURL string
}

// resolveTarget auto-detects a Target from CI environment variables, then
// applies any --backend/--repo/--pr/--base-url flags on top, which take
// precedence.
func resolveTarget(cmd *cli.Command, getenv func(string) string) (Target, error) {
	// Forgejo Actions also sets the GITHUB_* variables for GitHub Actions
	// compatibility (including GITHUB_ACTIONS itself), so the more specific
	// Forgejo detection must run first and only fall back to GitHub's.
	target := detectFromForgejoActions(getenv)
	if target.Backend == "" {
		target = detectFromGitHubActions(getenv)
	}

	if v := cmd.String("backend"); v != "" {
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
	if target.Backend == "forgejo" && target.BaseURL == "" {
		return Target{}, errors.New("could not determine forgejo instance base URL: set --base-url or run in Forgejo Actions")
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
	t.Backend = "github"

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
