package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/markblandford/waymark/internal/config"
	"github.com/markblandford/waymark/internal/db"
	"github.com/markblandford/waymark/internal/users"
)

// runUser implements the recovery CLI. It works directly on the database file,
// so it needs neither the server nor Cloudflare Access.
func runUser(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 || wantsHelp(args) {
		fmt.Fprint(stdout, usage)
		return 0
	}
	cmd, rest := args[0], args[1:]

	needsEmail := cmd == "add" || cmd == "enable" || cmd == "grant-admin"
	switch {
	case cmd == "list" && len(rest) == 0:
	case needsEmail && len(rest) == 1:
	case cmd == "list" || needsEmail:
		fmt.Fprintf(stderr, "wrong number of arguments for 'user %s'\n\n%s", cmd, usage)
		return 2
	default:
		fmt.Fprintf(stderr, "unknown user command %q\n\n%s", cmd, usage)
		return 2
	}

	cfg := config.LoadUser(getenv)
	d, err := db.Open(ctx, cfg.DBPath)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	defer d.Close()
	store := users.NewStore(d)

	if err := userCommand(ctx, store, cmd, rest, stdout); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func userCommand(ctx context.Context, store *users.Store, cmd string, args []string, stdout io.Writer) error {
	switch cmd {
	case "list":
		all, err := store.List(ctx)
		if err != nil {
			return err
		}
		// tabwriter aligns columns separated by \t.
		w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "EMAIL\tADMIN\tSTATUS")
		for _, u := range all {
			status := "enabled"
			if u.Disabled {
				status = "disabled"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\n", u.Email, yesNo(u.IsAdmin), status)
		}
		return w.Flush()

	case "add":
		u, err := store.Create(ctx, args[0])
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "added %s\n", u.Email)
		fmt.Fprintln(stdout, "remember to also allow this email in the Cloudflare Access policy")
		return nil
	}

	// enable and grant-admin act on an existing user.
	u, err := store.ByEmail(ctx, args[0])
	if errors.Is(err, users.ErrNotFound) {
		return fmt.Errorf("no user with email %s", args[0])
	}
	if err != nil {
		return err
	}
	switch cmd {
	case "enable":
		if err := store.Enable(ctx, u.ID); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "enabled %s\n", u.Email)
	case "grant-admin":
		if err := store.SetAdmin(ctx, u.ID, true); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s is now an admin\n", u.Email)
	}
	return nil
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}
