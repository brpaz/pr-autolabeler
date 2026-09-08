package root

import (
	"context"

	"github.com/urfave/cli/v3"
)

const (
	Name  = "pr-autolabeler"
	usage = "CLI tool that automatically labels pull/merge requests based on config rules, across GitHub, GitLab, Forgejo, and Gitea."
)

// options holds the configuration for the root command.
type options struct {
	version  string
	commands []*cli.Command
	flags    []cli.Flag
	action   cli.ActionFunc
}

// Option is a functional option for configuring the root command.
type Option func(*options)

// WithVersion sets the version string shown by --version.
func WithVersion(v string) Option {
	return func(o *options) { o.version = v }
}

// WithCommand appends a single sub-command to the root command.
// Call it multiple times to register multiple sub-commands.
func WithCommand(cmd *cli.Command) Option {
	return func(o *options) { o.commands = append(o.commands, cmd) }
}

// WithFlags appends flags to the root command.
func WithFlags(flags ...cli.Flag) Option {
	return func(o *options) { o.flags = append(o.flags, flags...) }
}

// WithAction sets the root command's default action, run when no
// sub-command is given.
func WithAction(action func(context.Context, *cli.Command) error) Option {
	return func(o *options) { o.action = action }
}

// New returns the root *cli.Command with the supplied options applied.
func New(opts ...Option) *cli.Command {
	o := &options{
		version: "0.0.0-dev",
	}
	for _, opt := range opts {
		opt(o)
	}

	return &cli.Command{
		Name:                  Name,
		Version:               o.version,
		Usage:                 usage,
		EnableShellCompletion: true,
		Commands:              o.commands,
		Flags:                 o.flags,
		Action:                o.action,
	}
}
