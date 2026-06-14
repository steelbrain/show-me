package main

import (
	"fmt"
	"os"

	"github.com/steelbrain/show-me/internal/cli"
)

func main() {
	if err := cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, cli.NewTerminal(os.Stdout)); err != nil {
		fmt.Fprintf(os.Stderr, "show-me: %v\n", err)
		os.Exit(1)
	}
}
