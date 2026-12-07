package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
)

func main() { os.Exit(run(os.Args[1:], os.Stderr)) }

func run(args []string, stderr io.Writer) int {
	switch {
	case len(args) == 0 || (len(args) == 1 && args[0] == "serve"):
		if err := serve(); err != nil {
			slog.Error("server failed", "error", err)
			return 1
		}
	case len(args) == 2 && args[0] == "migrate" && (args[1] == "up" || args[1] == "status"):
		if err := migrate(args[1]); err != nil {
			_, _ = fmt.Fprintf(stderr, "migrate: %v\n", err)
			return 1
		}
	default:
		_, _ = fmt.Fprintln(stderr, "usage: budget-tracker [serve | migrate <up|status>]")
		return 2
	}
	return 0
}
