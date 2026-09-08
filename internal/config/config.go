// Package config loads the tool's YAML config file into the domain types
// the rules engine operates on.
package config

import (
	"errors"
	"fmt"
	"io"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/brpaz/pr-autolabeler/internal/rules"
)

// LabelSpec optionally customizes a Managed Label's color/description when
// the tool creates it on a backend that doesn't already have it.
type LabelSpec struct {
	Color       string
	Description string
}

// Config is the parsed contents of the tool's config file: the Rules the
// engine evaluates, and optional display metadata for labels it may create.
type Config struct {
	Rules  []rules.Rule
	Labels map[string]LabelSpec
}

// fileConfig and friends mirror the on-disk YAML schema. They're kept
// separate from the domain types (rules.Rule, rules.Match) so the engine
// itself carries no YAML tags.
type fileConfig struct {
	Rules  []fileRule           `yaml:"rules"`
	Labels map[string]fileLabel `yaml:"labels"`
}

type fileRule struct {
	Match  fileMatch `yaml:"match"`
	Labels []string  `yaml:"labels"`
}

type fileMatch struct {
	Paths  []string `yaml:"paths"`
	Title  string   `yaml:"title"`
	Branch string   `yaml:"branch"`
}

type fileLabel struct {
	Color       string `yaml:"color"`
	Description string `yaml:"description"`
}

// Load reads and parses the config file at path. An unknown field or
// malformed YAML is reported as an error naming the file.
func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)

	var parsed fileConfig
	if err := dec.Decode(&parsed); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("parse config %s: %w", path, err)
	}

	cfg := Config{
		Labels: make(map[string]LabelSpec, len(parsed.Labels)),
	}
	for name, spec := range parsed.Labels {
		cfg.Labels[name] = LabelSpec(spec)
	}
	for _, r := range parsed.Rules {
		cfg.Rules = append(cfg.Rules, rules.Rule{
			Match: rules.Match{
				Paths:  r.Match.Paths,
				Title:  r.Match.Title,
				Branch: r.Match.Branch,
			},
			Labels: r.Labels,
		})
	}

	return cfg, nil
}
