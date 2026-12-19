package cmd

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// runStone runs the real command tree, as Execute does, and returns the error
// Execute would turn into the exit status.
func runStone(t *testing.T, args ...string) (string, error) {
	t.Helper()
	refuseUnknownSubcommands(rootCmd)
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs(args)
	t.Cleanup(func() {
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		rootCmd.SetArgs(nil)
	})
	err := rootCmd.Execute()
	return out.String(), err
}

// An unknown word under a group was help and exit 0, so `stone js bucket info
// twin` (bucket lives under kv) looked like success to a script. The platform's
// demo/env/up.sh skipped creating the twin bucket because of it.
func TestUnknownSubcommandUnderAGroupIsAnError(t *testing.T) {
	_, err := runStone(t, "js", "bucket", "info", "twin")
	if err == nil {
		t.Fatal("stone js bucket info twin: want an error, got exit 0")
	}
	if !strings.Contains(err.Error(), `unknown command "bucket" for "stone js"`) {
		t.Errorf("error does not name the unknown word and its group: %v", err)
	}
}

func TestUnknownSubcommandSuggestsTheNearOne(t *testing.T) {
	_, err := runStone(t, "js", "strem", "ls")
	if err == nil || !strings.Contains(err.Error(), "stream") {
		t.Errorf("want an error suggesting stream, got %v", err)
	}
}

// A bare group is a request for help, and stays exit 0.
func TestBareGroupPrintsHelp(t *testing.T) {
	out, err := runStone(t, "kv", "bucket")
	if err != nil {
		t.Fatalf("stone kv bucket: want help and exit 0, got %v", err)
	}
	if !strings.Contains(out, "Available Commands") {
		t.Errorf("stone kv bucket printed no help:\n%s", out)
	}
}

// Every group below the root refuses an unknown word, wherever it was added.
func TestEveryGroupRefusesUnknownWords(t *testing.T) {
	refuseUnknownSubcommands(rootCmd)
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			walk(sub)
		}
		if c.HasParent() && c.HasSubCommands() && c.RunE == nil && c.Run == nil {
			t.Errorf("%s groups commands but has no RunE, so it exits 0 on an unknown word", c.CommandPath())
		}
	}
	walk(rootCmd)
}
