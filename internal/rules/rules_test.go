package rules_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/pr-autolabeler/internal/rules"
)

func TestPlan(t *testing.T) {
	tests := []struct {
		name          string
		rules         []rules.Rule
		facts         rules.PRFacts
		currentLabels []string
		wantAdd       []string
		wantRemove    []string
	}{
		{
			name: "single path glob match",
			rules: []rules.Rule{
				{Match: rules.Match{Paths: []string{"api/**"}}, Labels: []string{"area:api"}},
			},
			facts:   rules.PRFacts{ChangedPaths: []string{"api/handler.go"}},
			wantAdd: []string{"area:api"},
		},
		{
			name: "title regex match",
			rules: []rules.Rule{
				{Match: rules.Match{Title: `^feat:`}, Labels: []string{"type:feature"}},
			},
			facts:   rules.PRFacts{Title: "feat: add widget"},
			wantAdd: []string{"type:feature"},
		},
		{
			name: "branch regex match",
			rules: []rules.Rule{
				{Match: rules.Match{Branch: `^feature/`}, Labels: []string{"type:feature"}},
			},
			facts:   rules.PRFacts{Branch: "feature/widget"},
			wantAdd: []string{"type:feature"},
		},
		{
			name: "OR across match fields within one rule",
			rules: []rules.Rule{
				{
					Match:  rules.Match{Paths: []string{"docs/**"}, Title: `^docs:`},
					Labels: []string{"area:docs"},
				},
			},
			// Doesn't touch docs/, but title matches - still applies.
			facts:   rules.PRFacts{ChangedPaths: []string{"api/handler.go"}, Title: "docs: fix typo"},
			wantAdd: []string{"area:docs"},
		},
		{
			name: "two rules both matching are additive",
			rules: []rules.Rule{
				{Match: rules.Match{Paths: []string{"api/**"}}, Labels: []string{"area:api"}},
				{Match: rules.Match{Paths: []string{"docs/**"}}, Labels: []string{"area:docs"}},
			},
			facts:   rules.PRFacts{ChangedPaths: []string{"api/handler.go", "docs/readme.md"}},
			wantAdd: []string{"area:api", "area:docs"},
		},
		{
			name: "managed label removed once its rule no longer matches",
			rules: []rules.Rule{
				{Match: rules.Match{Paths: []string{"frontend/**"}}, Labels: []string{"area:frontend"}},
			},
			facts:         rules.PRFacts{ChangedPaths: []string{"api/handler.go"}},
			currentLabels: []string{"area:frontend"},
			wantRemove:    []string{"area:frontend"},
		},
		{
			name: "rename matches against both old and new path",
			rules: []rules.Rule{
				{Match: rules.Match{Paths: []string{"legacy/**"}}, Labels: []string{"area:legacy"}},
			},
			// Caller flattens a rename into both its pre- and post-rename path.
			facts:   rules.PRFacts{ChangedPaths: []string{"legacy/old.go", "new/old.go"}},
			wantAdd: []string{"area:legacy"},
		},
		{
			name: "label outside the managed set is left out of the diff",
			rules: []rules.Rule{
				{Match: rules.Match{Paths: []string{"api/**"}}, Labels: []string{"area:api"}},
			},
			facts:         rules.PRFacts{ChangedPaths: []string{"docs/readme.md"}},
			currentLabels: []string{"priority:high"},
			// "priority:high" is not managed, so it must not appear in ToRemove.
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diff, err := rules.Plan(tt.rules, tt.facts, tt.currentLabels)
			require.NoError(t, err)
			assert.ElementsMatch(t, tt.wantAdd, diff.ToAdd, "ToAdd")
			assert.ElementsMatch(t, tt.wantRemove, diff.ToRemove, "ToRemove")
		})
	}
}

func TestPlan_InvalidRegexpReturnsError(t *testing.T) {
	all := []rules.Rule{
		{Match: rules.Match{Title: `(unclosed`}, Labels: []string{"area:api"}},
	}

	_, err := rules.Plan(all, rules.PRFacts{Title: "anything"}, nil)

	assert.Error(t, err)
}

func TestManagedLabels(t *testing.T) {
	all := []rules.Rule{
		{Labels: []string{"area:api", "type:feature"}},
		{Labels: []string{"area:docs"}},
	}

	managed := rules.ManagedLabels(all)

	assert.Len(t, managed, 3)
	for _, label := range []string{"area:api", "type:feature", "area:docs"} {
		_, ok := managed[label]
		assert.True(t, ok, "expected %s to be managed", label)
	}
}

func TestDiff_Apply(t *testing.T) {
	diff := rules.Diff{ToAdd: []string{"area:api"}, ToRemove: []string{"area:docs"}}

	final := diff.Apply([]string{"area:docs", "priority:high"})

	assert.ElementsMatch(t, []string{"priority:high", "area:api"}, final)
}

func TestDiff_IsEmpty(t *testing.T) {
	assert.True(t, rules.Diff{}.IsEmpty())
	assert.False(t, rules.Diff{ToAdd: []string{"area:api"}}.IsEmpty())
	assert.False(t, rules.Diff{ToRemove: []string{"area:api"}}.IsEmpty())
}

func TestPlan_OutputIsSorted(t *testing.T) {
	all := []rules.Rule{
		{Match: rules.Match{Title: `.`}, Labels: []string{"c", "a", "b"}},
		{Match: rules.Match{Title: `never-matches`}, Labels: []string{"z", "y", "x"}},
	}

	diff, err := rules.Plan(all, rules.PRFacts{Title: "t"}, []string{"z", "x", "y"})

	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b", "c"}, diff.ToAdd)
	assert.Equal(t, []string{"x", "y", "z"}, diff.ToRemove)
}
