package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/brpaz/pr-autolabeler/internal/config"
)

func writeConfig(t *testing.T, contents string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, ".pr-autolabeler.yml")
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o644))
	return path
}

func TestLoad_ParsesRulesAndLabels(t *testing.T) {
	path := writeConfig(t, `
rules:
  - match:
      paths:
        - "api/**"
      title: "^feat:"
      branch: "^feature/"
    labels:
      - "area:api"
      - "type:feature"
labels:
  "area:api":
    color: "1d76db"
    description: "Changes to the API"
`)

	cfg, err := config.Load(path)

	require.NoError(t, err)
	require.Len(t, cfg.Rules, 1)
	rule := cfg.Rules[0]
	assert.Equal(t, []string{"api/**"}, rule.Match.Paths)
	assert.Equal(t, "^feat:", rule.Match.Title)
	assert.Equal(t, "^feature/", rule.Match.Branch)
	assert.ElementsMatch(t, []string{"area:api", "type:feature"}, rule.Labels)

	require.Contains(t, cfg.Labels, "area:api")
	assert.Equal(t, "1d76db", cfg.Labels["area:api"].Color)
	assert.Equal(t, "Changes to the API", cfg.Labels["area:api"].Description)
}

func TestLoad_EmptyFileYieldsNoRules(t *testing.T) {
	path := writeConfig(t, "")

	cfg, err := config.Load(path)

	require.NoError(t, err)
	assert.Empty(t, cfg.Rules)
}

func TestLoad_MalformedYAMLIsAnError(t *testing.T) {
	path := writeConfig(t, "rules: [this is not valid yaml")

	_, err := config.Load(path)

	assert.Error(t, err)
}

func TestLoad_UnknownFieldIsAnError(t *testing.T) {
	path := writeConfig(t, `
rules:
  - match:
      paths:
        - "api/**"
    labels:
      - "area:api"
    typo_field: true
`)

	_, err := config.Load(path)

	assert.Error(t, err)
}

func TestLoad_MissingFileIsAnError(t *testing.T) {
	_, err := config.Load(filepath.Join(t.TempDir(), "does-not-exist.yml"))

	assert.Error(t, err)
}
