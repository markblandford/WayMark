// Command waymark is the WayMark server and its recovery CLI.
//
//	waymark serve                 run the web server
//	waymark user <subcommand>     manage users directly in the database
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

const usage = `Usage:
  waymark serve                    run the web server
  waymark user list                list users
  waymark user add <email>         add a user
  waymark user enable <email>      re-enable a disabled user
  waymark user grant-admin <email> make a user an admin

Settings are read from environment variables; see docs/deploy.md.
`

func main() {
	// signal.NotifyContext cancels ctx on Ctrl-C or SIGTERM (docker stop),
	// which lets the server shut down gracefully.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

// run is main without the process-global parts (os.Args, os.Exit, the real
// environment), so tests can call it directly and check the exit code.
func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "serve":
		return runServe(ctx, args[1:], getenv, stdout, stderr)
	case "user":
		return runUser(ctx, args[1:], getenv, stdout, stderr)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "-h" || a == "--help" || a == "help" {
			return true
		}
	}
	return false
}
