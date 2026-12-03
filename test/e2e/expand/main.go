// Command expand reads a Caddyfile from the path given as the first argument
// and writes the const-expanded result to stdout. An optional second argument
// sets the base directory used to resolve relative file imports. It is the e2e
// driver for pkg/constants.
package main

import (
	"fmt"
	"os"

	"github.com/frinknet/caddy-constants/pkg/constants"
)

func main() {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		fmt.Fprintln(os.Stderr, "usage: expand <Caddyfile> [baseDir]")
		os.Exit(2)
	}
	body, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	baseDir := ""
	if len(os.Args) == 3 {
		baseDir = os.Args[2]
	}
	out, err := constants.ExpandIn(body, baseDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Stdout.Write(out)
}
