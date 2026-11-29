package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/stone-age-io/stone-cli/internal/ctx"
	"github.com/stone-age-io/stone-cli/internal/pb"
	"golang.org/x/term"
)

var authCmd = &cobra.Command{
	Use:   "auth",
	Short: "Manage PocketBase authentication for the active context",
}

var authLoginCmd = &cobra.Command{
	Use:   "login",
	Short: "Log in to the active context's PocketBase server",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := ctx.Active(flagContext)
		if err != nil {
			return err
		}
		collection, _ := cmd.Flags().GetString("collection")
		email, _ := cmd.Flags().GetString("email")
		password, _ := cmd.Flags().GetString("password")
		passwordStdin, _ := cmd.Flags().GetBool("password-stdin")

		if passwordStdin {
			// The email prompt also reads stdin, so it must come from a flag.
			if password != "" {
				return errors.New("--password and --password-stdin cannot be used together")
			}
			if email == "" {
				return errors.New("--password-stdin needs --email")
			}
			pw, err := readPasswordStdin(os.Stdin)
			if err != nil {
				return err
			}
			password = pw
		}

		if collection == "" {
			if c.Auth.Collection != "" {
				collection = c.Auth.Collection
			} else {
				collection = "users"
			}
		}
		if email == "" {
			if c.Auth.Email != "" {
				fmt.Printf("Email [%s]: ", c.Auth.Email)
			} else {
				fmt.Print("Email: ")
			}
			r := bufio.NewReader(os.Stdin)
			line, _ := r.ReadString('\n')
			email = strings.TrimSpace(line)
			if email == "" {
				email = c.Auth.Email
			}
		}
		if email == "" {
			return errors.New("email is required")
		}
		if password == "" {
			fmt.Print("Password: ")
			pw, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Println()
			if err != nil {
				return fmt.Errorf("read password: %w", err)
			}
			password = string(pw)
		}
		if password == "" {
			return errors.New("password is required")
		}

		client := newPBClient(c)
		if err := client.Health(); err != nil {
			return fmt.Errorf("cannot reach PocketBase at %s: %w", c.URL, err)
		}
		ar, err := client.AuthWithPassword(collection, email, password)
		if err != nil {
			return err
		}

		c.Auth.Collection = collection
		c.Auth.Token = ar.Token
		c.Auth.Email = email
		// Recorded so `context show` and `whoami` can say when the session runs
		// out. Nothing depends on it being present -- the expiry check in
		// pb.Client reads the token's own `exp` claim -- so a context written
		// before this existed behaves identically.
		if exp, err := pb.DecodeJWTExpiry(ar.Token); err == nil && !exp.IsZero() {
			c.Auth.Expires = exp.UTC().Format(time.RFC3339)
		}
		if id, ok := ar.Record["id"].(string); ok {
			c.Auth.UserID = id
		}
		// Best-effort: capture current_organization so it's pre-loaded.
		if cur, ok := ar.Record["current_organization"].(string); ok && cur != "" {
			c.CurrentOrganization = cur
		}
		if err := ctx.Save(c); err != nil {
			return err
		}
		fmt.Printf("logged in as %s (collection=%s)\n", email, collection)
		if c.CurrentOrganization != "" {
			fmt.Printf("current_organization: %s\n", orgLabel(c))
		}
		return nil
	},
}

var authLogoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Clear the auth token from the active context",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := ctx.Active(flagContext)
		if err != nil {
			return err
		}
		c.Auth.Token = ""
		c.Auth.Expires = ""
		if err := ctx.Save(c); err != nil {
			return err
		}
		fmt.Printf("logged out of context %q\n", c.Name)
		return nil
	},
}

var authWhoamiCmd = &cobra.Command{
	Use:   "whoami",
	Short: "Print the current authenticated user",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := ctx.Active(flagContext)
		if err != nil {
			return err
		}
		if c.Auth.Token == "" {
			return errors.New("not logged in. run: stone auth login")
		}
		fmt.Printf("context:              %s\n", c.Name)
		fmt.Printf("url:                  %s\n", c.URL)
		fmt.Printf("collection:           %s\n", c.Auth.Collection)
		fmt.Printf("email:                %s\n", c.Auth.Email)
		fmt.Printf("user_id:              %s\n", c.Auth.UserID)
		fmt.Printf("current_organization: %s\n", orgLabel(c))

		// Read from the token rather than from c.Auth.Expires, so this answers
		// for a context written before the CLI recorded one. It matters more
		// here than anywhere else: an expired session does not announce itself
		// -- PocketBase serves the request as a guest and every list comes back
		// empty -- so "am I still logged in" is exactly the question whoami is
		// asked, and it used to answer from local state that could not tell.
		exp, err := pb.DecodeJWTExpiry(c.Auth.Token)
		switch {
		case err != nil || exp.IsZero():
			fmt.Println("session:              (expiry not readable from the token)")
		case time.Now().After(exp):
			fmt.Printf("session:              EXPIRED %s — run: stone auth login\n", exp.Local().Format(time.RFC1123))
		default:
			fmt.Printf("session:              valid until %s\n", exp.Local().Format(time.RFC1123))
		}
		return nil
	},
}

func init() {
	authLoginCmd.Flags().String("collection", "", "auth collection (default: users)")
	authLoginCmd.Flags().String("email", "", "email/identity (prompted if not set)")
	authLoginCmd.Flags().String("password", "", "password (prompted if not set; visible to ps, prefer --password-stdin in scripts)")
	authLoginCmd.Flags().Bool("password-stdin", false, "read the password from the first line of stdin (needs --email)")

	authCmd.AddCommand(authLoginCmd, authLogoutCmd, authWhoamiCmd)
	rootCmd.AddCommand(authCmd)
}

// readPasswordStdin reads the password from the first line of r, as
// `docker login --password-stdin` does. The line ending is removed; other
// whitespace is part of the password.
func readPasswordStdin(r io.Reader) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read password from stdin: %w", err)
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if line == "" {
		return "", errors.New("--password-stdin: stdin held no password")
	}
	return line, nil
}
