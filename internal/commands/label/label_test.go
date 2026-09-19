package label_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"

	"github.com/brpaz/pr-autolabeler/internal/backend"
	"github.com/brpaz/pr-autolabeler/internal/commands/label"
	"github.com/brpaz/pr-autolabeler/internal/config"
	"github.com/brpaz/pr-autolabeler/internal/rules"
)

// fakeBackend is an in-memory backend.Backend for exercising the label
// command without any network I/O.
type fakeBackend struct {
	facts         rules.PRFacts
	currentLabels []string
	factsErr      error

	prFactsCalls      int
	currentLabelCalls int

	ensuredLabels []backend.Label
	setLabelsCall []string
	setLabelsErr  error
}

func (f *fakeBackend) PRFacts(context.Context, backend.Ref) (rules.PRFacts, error) {
	f.prFactsCalls++
	return f.facts, f.factsErr
}

func (f *fakeBackend) CurrentLabels(context.Context, backend.Ref) ([]string, error) {
	f.currentLabelCalls++
	return f.currentLabels, nil
}

func (f *fakeBackend) EnsureLabel(_ context.Context, _ backend.Ref, l backend.Label) error {
	f.ensuredLabels = append(f.ensuredLabels, l)
	return nil
}

func (f *fakeBackend) SetLabels(_ context.Context, _ backend.Ref, names []string) error {
	f.setLabelsCall = names
	return f.setLabelsErr
}

func writeConfig(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".pr-autolabeler.yml")
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o644))
	return path
}

func newTestCommand(deps label.Deps) *cli.Command {
	return &cli.Command{
		Name:   "pr-autolabeler",
		Flags:  label.Flags(),
		Action: label.NewAction(deps),
	}
}

func TestRun_AppliesEngineDiffToBackend(t *testing.T) {
	configPath := writeConfig(t, `
rules:
  - match:
      paths: ["api/**"]
    labels: ["area:api"]
`)

	be := &fakeBackend{
		facts:         rules.PRFacts{ChangedPaths: []string{"api/handler.go"}},
		currentLabels: []string{"priority:high"},
	}
	deps := label.Deps{
		Getenv:     func(string) string { return "" },
		NewBackend: func(string, string, string) (backend.Backend, error) { return be, nil },
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err := cmd.Run(context.Background(), []string{
		"pr-autolabeler",
		"--config", configPath,
		"--backend", "github",
		"--repo", "acme/widget",
		"--pr", "7",
		"--token", "tok",
	})

	require.NoError(t, err)
	require.Len(t, be.ensuredLabels, 1)
	assert.Equal(t, "area:api", be.ensuredLabels[0].Name)
	assert.ElementsMatch(t, []string{"priority:high", "area:api"}, be.setLabelsCall)
}

func TestRun_NoDiffSkipsSetLabels(t *testing.T) {
	configPath := writeConfig(t, `
rules:
  - match:
      paths: ["api/**"]
    labels: ["area:api"]
`)

	be := &fakeBackend{
		facts:         rules.PRFacts{ChangedPaths: []string{"docs/readme.md"}},
		currentLabels: nil,
	}
	deps := label.Deps{
		Getenv:     func(string) string { return "" },
		NewBackend: func(string, string, string) (backend.Backend, error) { return be, nil },
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err := cmd.Run(context.Background(), []string{
		"pr-autolabeler",
		"--config", configPath,
		"--backend", "github",
		"--repo", "acme/widget",
		"--pr", "7",
		"--token", "tok",
	})

	require.NoError(t, err)
	assert.Nil(t, be.setLabelsCall)
	assert.Empty(t, be.ensuredLabels)
}

func TestRun_FlagsOverrideGitHubActionsAutoDetection(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	be := &fakeBackend{}
	var capturedBackendName, capturedToken string
	deps := label.Deps{
		Getenv: func(key string) string {
			switch key {
			case "GITHUB_ACTIONS":
				return "true"
			case "GITHUB_REPOSITORY":
				return "env-owner/env-repo"
			case "GITHUB_TOKEN":
				return "env-token"
			default:
				return ""
			}
		},
		NewBackend: func(name, token, _ string) (backend.Backend, error) {
			capturedBackendName, capturedToken = name, token
			return be, nil
		},
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err := cmd.Run(context.Background(), []string{
		"pr-autolabeler",
		"--config", configPath,
		"--repo", "flag-owner/flag-repo",
		"--pr", "99",
		"--token", "flag-token",
	})

	require.NoError(t, err)
	assert.Equal(t, "github", capturedBackendName)
	assert.Equal(t, "flag-token", capturedToken, "flag token must override env token")
}

func TestRun_AutoDetectsFromGitHubActionsEnv(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	eventPath := filepath.Join(t.TempDir(), "event.json")
	event, err := json.Marshal(map[string]any{
		"pull_request": map[string]any{"number": 42},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(eventPath, event, 0o644))

	be := &fakeBackend{}
	deps := label.Deps{
		Getenv: func(key string) string {
			switch key {
			case "GITHUB_ACTIONS":
				return "true"
			case "GITHUB_REPOSITORY":
				return "acme/widget"
			case "GITHUB_EVENT_PATH":
				return eventPath
			case "GITHUB_TOKEN":
				return "env-token"
			default:
				return ""
			}
		},
		NewBackend: func(string, string, string) (backend.Backend, error) { return be, nil },
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err = cmd.Run(context.Background(), []string{"pr-autolabeler", "--config", configPath})

	require.NoError(t, err)
}

func TestRun_AutoDetectsFromGiteaActionsEnv(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	eventPath := filepath.Join(t.TempDir(), "event.json")
	event, err := json.Marshal(map[string]any{
		"pull_request": map[string]any{"number": 42},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(eventPath, event, 0o644))

	be := &fakeBackend{}
	var capturedBackendName, capturedBaseURL string
	deps := label.Deps{
		Getenv: func(key string) string {
			switch key {
			case "GITHUB_ACTIONS":
				return "true" // Gitea Actions sets this too, for GitHub compatibility
			case "GITEA_ACTIONS":
				return "true"
			case "GITHUB_REPOSITORY":
				return "acme/widget"
			case "GITHUB_EVENT_PATH":
				return eventPath
			case "GITHUB_SERVER_URL":
				return "https://git.example.com"
			case "GITEA_TOKEN":
				return "env-token"
			default:
				return ""
			}
		},
		NewBackend: func(name, _, baseURL string) (backend.Backend, error) {
			capturedBackendName, capturedBaseURL = name, baseURL
			return be, nil
		},
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err = cmd.Run(context.Background(), []string{"pr-autolabeler", "--config", configPath})

	require.NoError(t, err)
	assert.Equal(t, "gitea", capturedBackendName, "GITEA_ACTIONS must take precedence over the ambiguous GITHUB_ACTIONS")
	assert.Equal(t, "https://git.example.com", capturedBaseURL)
}

func TestRun_MissingBaseURLIsAnErrorForGitea(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	deps := label.Deps{
		Getenv:     func(string) string { return "" },
		NewBackend: func(string, string, string) (backend.Backend, error) { return &fakeBackend{}, nil },
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err := cmd.Run(context.Background(), []string{
		"pr-autolabeler", "--config", configPath,
		"--backend", "gitea", "--repo", "acme/widget", "--pr", "7", "--token", "tok",
	})

	assert.Error(t, err)
}

func TestRun_AutoDetectsFromForgejoActionsEnv(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	eventPath := filepath.Join(t.TempDir(), "event.json")
	event, err := json.Marshal(map[string]any{
		"pull_request": map[string]any{"number": 7},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(eventPath, event, 0o644))

	be := &fakeBackend{}
	var capturedBackendName, capturedBaseURL string
	deps := label.Deps{
		Getenv: func(key string) string {
			switch key {
			// Forgejo Actions also sets GITHUB_* aliases (including
			// GITHUB_ACTIONS=true), so this exercises that Forgejo
			// detection is not shadowed by the GitHub detection path.
			case "GITHUB_ACTIONS":
				return "true"
			case "FORGEJO_ACTIONS":
				return "true"
			case "FORGEJO_REPOSITORY":
				return "acme/widget"
			case "FORGEJO_EVENT_PATH":
				return eventPath
			case "FORGEJO_API_URL":
				return "https://forge.example.com/api/v1"
			case "FORGEJO_TOKEN":
				return "env-token"
			default:
				return ""
			}
		},
		NewBackend: func(name, _, baseURL string) (backend.Backend, error) {
			capturedBackendName, capturedBaseURL = name, baseURL
			return be, nil
		},
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err = cmd.Run(context.Background(), []string{"pr-autolabeler", "--config", configPath})

	require.NoError(t, err)
	assert.Equal(t, "forgejo", capturedBackendName)
	assert.Equal(t, "https://forge.example.com/api/v1", capturedBaseURL)
}

func TestRun_BaseURLFlagOverridesForgejoActionsAutoDetection(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	eventPath := filepath.Join(t.TempDir(), "event.json")
	event, err := json.Marshal(map[string]any{
		"pull_request": map[string]any{"number": 7},
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(eventPath, event, 0o644))

	be := &fakeBackend{}
	var capturedBaseURL string
	deps := label.Deps{
		Getenv: func(key string) string {
			switch key {
			case "FORGEJO_ACTIONS":
				return "true"
			case "FORGEJO_REPOSITORY":
				return "acme/widget"
			case "FORGEJO_EVENT_PATH":
				return eventPath
			case "FORGEJO_API_URL":
				return "https://auto-detected.example.com/api/v1"
			case "FORGEJO_TOKEN":
				return "env-token"
			default:
				return ""
			}
		},
		NewBackend: func(_, _, baseURL string) (backend.Backend, error) {
			capturedBaseURL = baseURL
			return be, nil
		},
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err = cmd.Run(context.Background(), []string{
		"pr-autolabeler", "--config", configPath,
		"--base-url", "https://flag.example.com",
	})

	require.NoError(t, err)
	assert.Equal(t, "https://flag.example.com", capturedBaseURL)
}

func TestRun_ForgejoWithoutBaseURLIsAnError(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	deps := label.Deps{
		Getenv:     func(string) string { return "" },
		NewBackend: func(string, string, string) (backend.Backend, error) { return &fakeBackend{}, nil },
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err := cmd.Run(context.Background(), []string{
		"pr-autolabeler", "--config", configPath,
		"--backend", "forgejo", "--repo", "acme/widget", "--pr", "7", "--token", "tok",
	})

	assert.ErrorContains(t, err, "base URL")
}

func TestRun_MissingTargetIsAnError(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	deps := label.Deps{
		Getenv:     func(string) string { return "" },
		NewBackend: func(string, string, string) (backend.Backend, error) { return &fakeBackend{}, nil },
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err := cmd.Run(context.Background(), []string{"pr-autolabeler", "--config", configPath})

	assert.Error(t, err)
}

func TestRun_MissingTokenIsAnError(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	deps := label.Deps{
		Getenv:     func(string) string { return "" },
		NewBackend: func(string, string, string) (backend.Backend, error) { return &fakeBackend{}, nil },
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err := cmd.Run(context.Background(), []string{
		"pr-autolabeler", "--config", configPath,
		"--backend", "github", "--repo", "acme/widget", "--pr", "7",
	})

	assert.Error(t, err)
}

func TestRun_BackendErrorPropagates(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	be := &fakeBackend{factsErr: assert.AnError}
	deps := label.Deps{
		Getenv:     func(string) string { return "" },
		NewBackend: func(string, string, string) (backend.Backend, error) { return be, nil },
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err := cmd.Run(context.Background(), []string{
		"pr-autolabeler", "--config", configPath,
		"--backend", "github", "--repo", "acme/widget", "--pr", "7", "--token", "tok",
	})

	assert.ErrorIs(t, err, assert.AnError)
}

func TestRun_DraftPRsAreNotSpecialCased(t *testing.T) {
	// PRFacts carries no draft field at all: the engine and this command
	// have no way to branch on draft state even if they wanted to.
	configPath := writeConfig(t, `
rules:
  - match:
      paths: ["api/**"]
    labels: ["area:api"]
`)

	be := &fakeBackend{
		facts:         rules.PRFacts{ChangedPaths: []string{"api/handler.go"}},
		currentLabels: nil,
	}
	deps := label.Deps{
		Getenv:     func(string) string { return "" },
		NewBackend: func(string, string, string) (backend.Backend, error) { return be, nil },
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err := cmd.Run(context.Background(), []string{
		"pr-autolabeler", "--config", configPath,
		"--backend", "github", "--repo", "acme/widget", "--pr", "7", "--token", "tok",
	})

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"area:api"}, be.setLabelsCall)
}

func TestRun_DryRunSkipsMutatingCalls(t *testing.T) {
	configPath := writeConfig(t, `
rules:
  - match:
      paths: ["api/**"]
    labels: ["area:api"]
`)

	be := &fakeBackend{
		facts:         rules.PRFacts{ChangedPaths: []string{"api/handler.go"}},
		currentLabels: []string{"area:docs"},
	}
	deps := label.Deps{
		Getenv:     func(string) string { return "" },
		NewBackend: func(string, string, string) (backend.Backend, error) { return be, nil },
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	cmd := newTestCommand(deps)
	err := cmd.Run(context.Background(), []string{
		"pr-autolabeler", "--config", configPath,
		"--backend", "github", "--repo", "acme/widget", "--pr", "7", "--token", "tok",
		"--dry-run",
	})

	require.NoError(t, err)
	assert.Equal(t, 1, be.prFactsCalls, "dry-run must still fetch PR facts")
	assert.Equal(t, 1, be.currentLabelCalls, "dry-run must still fetch current labels")
	assert.Empty(t, be.ensuredLabels, "dry-run must not create labels")
	assert.Nil(t, be.setLabelsCall, "dry-run must not set labels")
}

func TestRun_DryRunPrintsPlannedDiff(t *testing.T) {
	configPath := writeConfig(t, `
rules:
  - match:
      paths: ["api/**"]
    labels: ["area:api"]
  - match:
      paths: ["docs/**"]
    labels: ["area:docs"]
`)

	be := &fakeBackend{
		facts:         rules.PRFacts{ChangedPaths: []string{"api/handler.go"}},
		currentLabels: []string{"area:docs"},
	}
	var stdout bytes.Buffer
	deps := label.Deps{
		Getenv:     func(string) string { return "" },
		NewBackend: func(string, string, string) (backend.Backend, error) { return be, nil },
		LoadConfig: config.Load,
		Stdout:     &stdout,
	}

	cmd := newTestCommand(deps)
	err := cmd.Run(context.Background(), []string{
		"pr-autolabeler", "--config", configPath,
		"--backend", "github", "--repo", "acme/widget", "--pr", "7", "--token", "tok",
		"--dry-run",
	})

	require.NoError(t, err)
	assert.Contains(t, stdout.String(), "area:api")
	assert.Contains(t, stdout.String(), "area:docs")
}

func TestRun_AutoDetectsFromGitLabCIEnv(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	var capturedBackendName, capturedBaseURL string
	deps := label.Deps{
		Getenv: func(key string) string {
			switch key {
			case "GITLAB_CI":
				return "true"
			case "CI_MERGE_REQUEST_PROJECT_PATH":
				return "group/sub/project"
			case "CI_MERGE_REQUEST_IID":
				return "12"
			case "CI_API_V4_URL":
				return "https://gitlab.example.com/api/v4"
			case "GITLAB_TOKEN":
				return "env-token"
			default:
				return ""
			}
		},
		NewBackend: func(name, _, baseURL string) (backend.Backend, error) {
			capturedBackendName, capturedBaseURL = name, baseURL
			return &fakeBackend{}, nil
		},
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	err := newTestCommand(deps).Run(context.Background(), []string{"pr-autolabeler", "--config", configPath})

	require.NoError(t, err)
	assert.Equal(t, "gitlab", capturedBackendName)
	assert.Equal(t, "https://gitlab.example.com/api/v4", capturedBaseURL)
}

func TestRun_GitHubActionsPassesAPIURLForEnterpriseServer(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	var capturedBaseURL string
	deps := label.Deps{
		Getenv: func(key string) string {
			switch key {
			case "GITHUB_ACTIONS":
				return "true"
			case "GITHUB_REPOSITORY":
				return "acme/widget"
			case "GITHUB_API_URL":
				return "https://ghes.example.com/api/v3"
			case "GITHUB_TOKEN":
				return "env-token"
			default:
				return ""
			}
		},
		NewBackend: func(_, _, baseURL string) (backend.Backend, error) {
			capturedBaseURL = baseURL
			return &fakeBackend{}, nil
		},
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	err := newTestCommand(deps).Run(context.Background(), []string{"pr-autolabeler", "--config", configPath, "--pr", "5"})

	require.NoError(t, err)
	assert.Equal(t, "https://ghes.example.com/api/v3", capturedBaseURL)
}

func TestRun_BackendFlagDiscardsDetectedBaseURL(t *testing.T) {
	configPath := writeConfig(t, "rules: []")

	deps := label.Deps{
		Getenv: func(key string) string {
			switch key {
			case "GITHUB_ACTIONS":
				return "true"
			case "GITHUB_API_URL":
				return "https://api.github.com"
			default:
				return ""
			}
		},
		NewBackend: func(string, string, string) (backend.Backend, error) { return &fakeBackend{}, nil },
		LoadConfig: config.Load,
		Stdout:     &bytes.Buffer{},
	}

	err := newTestCommand(deps).Run(context.Background(), []string{
		"pr-autolabeler", "--config", configPath,
		"--backend", "forgejo", "--repo", "acme/widget", "--pr", "7", "--token", "tok",
	})

	assert.Error(t, err, "the GitHub API URL must not be reused as the Forgejo instance URL")
}
