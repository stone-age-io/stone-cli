package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/stone-age-io/stone-cli/internal/ctx"
	"github.com/stone-age-io/stone-cli/internal/pb"
)

var (
	// version is set via -ldflags at build time.
	version = "dev"

	// Persistent flags available on every command.
	flagContext     string
	flagOutput      string
	flagDebug       bool
	flagNATSContext string
)

var rootCmd = &cobra.Command{
	Use:           "stone",
	Short:         "Opinionated CLI for the Stone Age IoT Platform",
	Long:          "stone is a command-line client for the Stone Age IoT Platform.\nIt manages tenant resources, syncs declarative workspaces, and talks NATS\nusing the platform's auth.",
	Version:       version,
	SilenceUsage:  true,
	SilenceErrors: true,
	// A script that asks for -o jsno must fail, not get a table and exit 0.
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return validateOutput(resolveOutput())
	},
}

// validateOutput refuses an output format that no printer knows. The value
// comes from -o or from the global config's output key.
func validateOutput(format string) error {
	switch format {
	case "", "table", "json", "yaml":
		return nil
	}
	return fmt.Errorf("unknown output format %q: use table, json or yaml", format)
}

// Execute runs the root command and exits with an appropriate status code.
func Execute() {
	refuseUnknownSubcommands(rootCmd)
	if err := rootCmd.Execute(); err != nil {
		var exit exitError
		if errors.As(err, &exit) {
			os.Exit(exit.Code)
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(&flagContext, "context", "", "context name to use (overrides active context)")
	rootCmd.PersistentFlags().StringVarP(&flagOutput, "output", "o", "", "output format: table | json | yaml")
	rootCmd.PersistentFlags().BoolVar(&flagDebug, "debug", false, "log HTTP requests and responses to stderr")
	rootCmd.PersistentFlags().StringVar(&flagNATSContext, "nats-context", "", "nats-cli context to connect with (overrides the stone context's nats_context)")

	// Subcommands are wired up in their own init() funcs by importing them
	// indirectly via this package; see individual command files.
}

// refuseUnknownSubcommands gives every command that only groups others a RunE,
// so a word that names no subcommand is an error. Cobra checks that only on
// the root. Below it, a command with no Run prints its help and returns nil
// before it looks at its arguments, so `stone js bucket info twin` (bucket is
// under kv) printed js's help and exited 0, and a script took it for success.
//
// A bare group (`stone js`) still prints its help and exits 0: that is a
// request for help, not a mistake.
func refuseUnknownSubcommands(c *cobra.Command) {
	for _, sub := range c.Commands() {
		refuseUnknownSubcommands(sub)
	}
	if !c.HasParent() || !c.HasSubCommands() || c.Runnable() {
		return
	}
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		msg := fmt.Sprintf("unknown command %q for %q", args[0], cmd.CommandPath())
		// Cobra's own default, which only its unexported findSuggestions sets.
		if cmd.SuggestionsMinimumDistance <= 0 {
			cmd.SuggestionsMinimumDistance = 2
		}
		if s := cmd.SuggestionsFor(args[0]); len(s) > 0 {
			msg += "\n\nDid you mean this?\n\t" + strings.Join(s, "\n\t")
		}
		return fmt.Errorf("%s\nRun '%s --help' for its commands", msg, cmd.CommandPath())
	}
}

// newPBClient is the canonical way commands construct a PocketBase client.
// It applies the persistent --debug flag so every HTTP call is logged when
// the user asks for it.
func newPBClient(c ctx.Context) *pb.Client {
	cl := pb.New(c)
	cl.Debug = flagDebug
	return cl
}

// exitError ends the process with Code and prints nothing more: the command
// has already said what it had to. It is for an exit status that is an
// answer rather than a failure, like --exit-code's 2 for "changes pending".
type exitError struct{ Code int }

func (e exitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

// errChangesPending is what a --dry-run with --exit-code returns when apply
// would send something: 2, as `git diff --exit-code` and `terraform plan
// -detailed-exitcode` use it, so 1 still means an error.
var errChangesPending = exitError{Code: 2}
