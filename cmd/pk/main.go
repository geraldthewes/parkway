package main

import (
	"os"

	"github.com/geraldthewes/parkway/internal/cli"
)

func main() {
	os.Exit(cli.RunIO(os.Args[1:], os.Environ(), os.Stdin, os.Stdout, os.Stderr))
}
