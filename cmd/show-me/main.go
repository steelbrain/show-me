package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/steelbrain/show-me/internal/cli"
)

func main() {
	os.Exit(run())
}

func run() int {
	restore := cli.EnableEscapeSequences(os.Stdout)
	defer restore()

	err := cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, cli.NewTerminal(os.Stdout))
	switch {
	case err == nil:
		return 0
	case errors.Is(err, cli.ErrInterrupted):
		return 130 // What shells report for a command stopped by Ctrl-C.
	default:
		fmt.Fprintf(os.Stderr, "show-me: %s\n", cli.ErrorText(err))
		return 1
	}
}
