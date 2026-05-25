package main

import (
	"fmt"
	"os"

	"scope-web-mcp/internal/cli"
)

func main() {
	if err := cli.Root(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
