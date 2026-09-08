// Package backend defines the Backend interface implemented once per git
// hosting platform (ADR-0001) plus the shared types its implementations
// translate to and from. A Backend has no knowledge of Rules or matching —
// that logic lives entirely in the rules package.
package backend

import (
	"context"

	"github.com/brpaz/pr-autolabeler/internal/rules"
)

// Ref identifies a single PR on a specific repo.
type Ref struct {
	Owner  string
	Repo   string
	Number int
}

// Label is a label that should exist on the backend, with optional display
// metadata used only when the tool needs to create it.
type Label struct {
	Name        string
	Color       string
	Description string
}

// Backend is implemented once per git hosting platform.
type Backend interface {
	// PRFacts fetches the PR's changed files (a rename contributes both its
	// old and new path), title, branch name, and draft state.
	PRFacts(ctx context.Context, ref Ref) (rules.PRFacts, error)

	// CurrentLabels lists the names of labels currently applied to the PR.
	CurrentLabels(ctx context.Context, ref Ref) ([]string, error)

	// EnsureLabel creates label at the repo level if it doesn't already
	// exist. An empty Color leaves the choice to the backend's default.
	EnsureLabel(ctx context.Context, ref Ref, label Label) error

	// SetLabels replaces the PR's full label set with names.
	SetLabels(ctx context.Context, ref Ref, names []string) error
}
