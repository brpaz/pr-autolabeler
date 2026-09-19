// Package label wires the decision engine and a Backend together into the
// CLI's default action: label the current PR according to the config.
package label

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/brpaz/pr-autolabeler/internal/backend"
	"github.com/brpaz/pr-autolabeler/internal/backend/forgejo"
	"github.com/brpaz/pr-autolabeler/internal/backend/gitea"
	"github.com/brpaz/pr-autolabeler/internal/backend/github"
	"github.com/brpaz/pr-autolabeler/internal/backend/gitlab"
	"github.com/brpaz/pr-autolabeler/internal/config"
	"github.com/brpaz/pr-autolabeler/internal/rules"
)

// Deps are the label command's external dependencies, overridable in tests.
//
// NewBackend takes baseURL in addition to backendName/token because
// self-hosted backends (Gitea, Forgejo) have no fixed API host to default
// to; backends that don't need it (GitHub) simply ignore the argument.
type Deps struct {
	Getenv func(string) string
	// NewBackend builds the Backend for backendName. baseURL is required by
	// self-hosted backends with no fixed default (Forgejo, Gitea) and, when
	// non-empty, overrides the default API root for GitHub and GitLab.
	NewBackend func(backendName, token, baseURL string) (backend.Backend, error)
	LoadConfig func(path string) (config.Config, error)
	Stdout     io.Writer
}

// DefaultDeps wires Deps to the real environment, backends, and filesystem.
func DefaultDeps() Deps {
	return Deps{
		Getenv:     os.Getenv,
		NewBackend: newBackend,
		LoadConfig: config.Load,
		Stdout:     os.Stdout,
	}
}

func newBackend(backendName, token, baseURL string) (backend.Backend, error) {
	switch backendName {
	case "github":
		if baseURL != "" {
			return github.New(token, github.WithBaseURL(strings.TrimRight(baseURL, "/"))), nil
		}
		return github.New(token), nil
	case "gitlab":
		if baseURL != "" {
			return gitlab.New(token, gitlab.WithBaseURL(strings.TrimRight(baseURL, "/"))), nil
		}
		return gitlab.New(token), nil
	case "gitea":
		if baseURL == "" {
			return nil, errors.New("gitea backend requires --base-url or a detectable Gitea Actions environment")
		}
		return gitea.New(token, baseURL), nil
	case "forgejo":
		// resolveTarget already rejects a forgejo target with no base URL,
		// so baseURL is guaranteed non-empty here.
		return forgejo.New(baseURL, token), nil
	default:
		return nil, fmt.Errorf("unsupported backend %q", backendName)
	}
}

// Flags are the CLI flags the label command reads.
func Flags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:  "config",
			Usage: "path to the labeling rules config file",
			Value: ".pr-autolabeler.yml",
		},
		&cli.StringFlag{
			Name:  "backend",
			Usage: "git hosting backend: github, gitlab, forgejo, or gitea (auto-detected from CI when omitted)",
		},
		&cli.StringFlag{
			Name:  "repo",
			Usage: "repository in owner/repo form (auto-detected from CI when omitted)",
		},
		&cli.IntFlag{
			Name:  "pr",
			Usage: "pull/merge request number (auto-detected from CI when omitted)",
		},
		&cli.StringFlag{
			Name:  "base-url",
			Usage: "instance URL: required for Forgejo/Gitea (e.g. https://forge.example.com) unless auto-detected from CI; for GitHub Enterprise Server and self-hosted GitLab, the API root",
		},
		&cli.StringFlag{
			Name:  "token",
			Usage: "backend auth token (defaults to the backend-specific token env var)",
		},
		&cli.BoolFlag{
			Name:  "dry-run",
			Usage: "print the planned label changes without calling the backend to apply them",
		},
	}
}

// NewAction returns the cli.ActionFunc that runs the labeling flow with deps.
func NewAction(deps Deps) cli.ActionFunc {
	return func(ctx context.Context, cmd *cli.Command) error {
		return run(ctx, cmd, deps)
	}
}

func run(ctx context.Context, cmd *cli.Command, deps Deps) error {
	target, err := resolveTarget(cmd, deps.Getenv)
	if err != nil {
		return err
	}

	token, err := resolveToken(target.Backend, deps.Getenv, cmd.String("token"))
	if err != nil {
		return err
	}

	be, err := deps.NewBackend(target.Backend, token, target.BaseURL)
	if err != nil {
		return err
	}

	cfg, err := deps.LoadConfig(cmd.String("config"))
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ref := backend.Ref{Owner: target.Owner, Repo: target.Repo, Number: target.Number}

	facts, err := be.PRFacts(ctx, ref)
	if err != nil {
		return fmt.Errorf("fetch PR facts: %w", err)
	}

	current, err := be.CurrentLabels(ctx, ref)
	if err != nil {
		return fmt.Errorf("fetch current labels: %w", err)
	}

	diff, err := rules.Plan(cfg.Rules, facts, current)
	if err != nil {
		return fmt.Errorf("evaluate rules: %w", err)
	}

	if diff.IsEmpty() {
		fmt.Fprintln(deps.Stdout, "no label changes needed")
		return nil
	}

	if cmd.Bool("dry-run") {
		fmt.Fprintf(deps.Stdout, "dry run: would add %v, would remove %v\n", diff.ToAdd, diff.ToRemove)
		return nil
	}

	for _, name := range diff.ToAdd {
		spec := cfg.Labels[name]
		l := backend.Label{Name: name, Color: spec.Color, Description: spec.Description}
		if err := be.EnsureLabel(ctx, ref, l); err != nil {
			return fmt.Errorf("ensure label %q: %w", name, err)
		}
	}

	if err := be.SetLabels(ctx, ref, diff.Apply(current)); err != nil {
		return fmt.Errorf("set labels: %w", err)
	}

	fmt.Fprintf(deps.Stdout, "added: %v, removed: %v\n", diff.ToAdd, diff.ToRemove)
	return nil
}
