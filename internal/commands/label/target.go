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
}

// resolveTarget auto-detects a Target from CI environment variables, then
// applies any --backend/--repo/--pr flags on top, which take precedence.
func resolveTarget(cmd *cli.Command, getenv func(string) string) (Target, error) {
	target := detectFromGitHubActions(getenv)
	if target.Backend == "" {
		target = detectFromGitLabCI(getenv)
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

	if target.Backend == "" {
		return Target{}, errors.New("could not determine backend: set --backend or run in a supported CI environment")
	}
	if target.Owner == "" || target.Repo == "" {
		return Target{}, errors.New("could not determine repo: set --repo owner/repo or run in a supported CI environment")
	}
	if target.Number == 0 {
		return Target{}, errors.New("could not determine PR number: set --pr or run in a supported CI environment")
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

// detectFromGitLabCI reads the GitLab CI/CD predefined variables set on
// every merge request pipeline to identify the backend/repo/MR without any
// flags.
func detectFromGitLabCI(getenv func(string) string) Target {
	var t Target
	if getenv("GITLAB_CI") != "true" {
		return t
	}
	t.Backend = "gitlab"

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
