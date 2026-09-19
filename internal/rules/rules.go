// Package rules is the backend-agnostic decision engine: it matches Rules
// against a PR's facts and produces the label diff needed to keep that PR's
// Managed Labels in sync with the config.
package rules

import (
	"fmt"
	"regexp"
	"slices"

	"github.com/bmatcuk/doublestar/v4"
)

// Match describes the conditions under which a Rule applies. Any populated
// field is sufficient on its own (fields are OR'd together); an empty field
// is ignored.
type Match struct {
	// Paths are glob patterns (doublestar syntax, e.g. "api/**") matched
	// against a PR's changed file paths. Any changed path matching any
	// glob satisfies this field (OR).
	Paths []string
	// Title is a regexp matched against the PR title.
	Title string
	// Branch is a regexp matched against the PR's branch name.
	Branch string
}

// Rule maps a Match condition to the labels it applies when satisfied.
type Rule struct {
	Match  Match
	Labels []string
}

// PRFacts is everything about a PR the engine needs to evaluate Rules
// against. ChangedPaths must already include both the old and new path for
// any renamed file.
type PRFacts struct {
	ChangedPaths []string
	Title        string
	Branch       string
}

// Diff is the set of changes needed to bring a PR's Managed Labels in line
// with the Rules that match it.
type Diff struct {
	ToAdd    []string
	ToRemove []string
}

// IsEmpty reports whether the diff has nothing to add or remove.
func (d Diff) IsEmpty() bool {
	return len(d.ToAdd) == 0 && len(d.ToRemove) == 0
}

// Apply returns the full label set a PR should have once the diff is
// applied to its current labels: current, minus ToRemove, plus ToAdd.
func (d Diff) Apply(current []string) []string {
	remove := make(map[string]struct{}, len(d.ToRemove))
	for _, label := range d.ToRemove {
		remove[label] = struct{}{}
	}

	final := make([]string, 0, len(current)+len(d.ToAdd))
	seen := make(map[string]struct{}, cap(final))
	for _, label := range current {
		if _, dropped := remove[label]; dropped {
			continue
		}
		if _, dup := seen[label]; dup {
			continue
		}
		seen[label] = struct{}{}
		final = append(final, label)
	}
	for _, label := range d.ToAdd {
		if _, dup := seen[label]; dup {
			continue
		}
		seen[label] = struct{}{}
		final = append(final, label)
	}
	return final
}

// ManagedLabels returns the set of every label name referenced by any Rule.
// The tool only ever adds or removes labels in this set.
func ManagedLabels(all []Rule) map[string]struct{} {
	managed := make(map[string]struct{})
	for _, rule := range all {
		for _, label := range rule.Labels {
			managed[label] = struct{}{}
		}
	}
	return managed
}

// Matches reports whether m is satisfied by facts. An error is returned only
// when a configured regexp fails to compile.
func (m Match) Matches(facts PRFacts) (bool, error) {
	if pathMatches(m.Paths, facts.ChangedPaths) {
		return true, nil
	}

	if m.Title != "" {
		ok, err := regexpMatches(m.Title, facts.Title)
		if err != nil {
			return false, fmt.Errorf("match.title: %w", err)
		}
		if ok {
			return true, nil
		}
	}

	if m.Branch != "" {
		ok, err := regexpMatches(m.Branch, facts.Branch)
		if err != nil {
			return false, fmt.Errorf("match.branch: %w", err)
		}
		if ok {
			return true, nil
		}
	}

	return false, nil
}

func pathMatches(globs []string, changedPaths []string) bool {
	for _, glob := range globs {
		for _, path := range changedPaths {
			if ok, _ := doublestar.Match(glob, path); ok {
				return true
			}
		}
	}
	return false
}

func regexpMatches(pattern, value string) (bool, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false, err
	}
	return re.MatchString(value), nil
}

// Plan evaluates every Rule against facts and diffs the resulting desired
// label set against currentLabels. Only labels in the Managed Label set
// (derived from all) are ever added or removed; any other current label is
// left untouched.
func Plan(all []Rule, facts PRFacts, currentLabels []string) (Diff, error) {
	managed := ManagedLabels(all)

	desired := make(map[string]struct{})
	for _, rule := range all {
		ok, err := rule.Match.Matches(facts)
		if err != nil {
			return Diff{}, err
		}
		if !ok {
			continue
		}
		for _, label := range rule.Labels {
			desired[label] = struct{}{}
		}
	}

	current := make(map[string]struct{}, len(currentLabels))
	for _, label := range currentLabels {
		current[label] = struct{}{}
	}

	var diff Diff
	for label := range desired {
		if _, ok := current[label]; !ok {
			diff.ToAdd = append(diff.ToAdd, label)
		}
	}
	for label := range managed {
		_, isDesired := desired[label]
		_, isCurrent := current[label]
		if isCurrent && !isDesired {
			diff.ToRemove = append(diff.ToRemove, label)
		}
	}

	// Map iteration order is random; sort so output and backend calls are stable.
	slices.Sort(diff.ToAdd)
	slices.Sort(diff.ToRemove)

	return diff, nil
}
