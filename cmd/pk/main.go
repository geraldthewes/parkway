package main

import (
	"os"

	"github.com/geraldthewes/parkway/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Environ(), os.Stdout, os.Stderr))
}
