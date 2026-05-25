package cli

import (
	"errors"
	"fmt"
	"os"
)

// Root dispatches the cc-web-mcp CLI entry point.
// Returns nil on clean exit, or an error to print and exit 1.
func Root() error {
	args := os.Args[1:]
	if len(args) == 0 {
		return serveCmd(nil)
	}

	cmd := args[0]
	rest := args[1:]

	switch cmd {
	case "-h", "--help":
		printUsage()
		return nil
	case "serve":
		return serveCmd(rest)
	case "init":
		return initCmd(rest)
	case "doctor":
		return doctorCmd(rest)
	case "config":
		return configCmd(rest)
	case "hook-guard":
		return guardCmd(rest)
	default:
		printUsage()
		return fmt.Errorf("unknown command: %s", cmd)
	}
}

func printUsage() {
	fmt.Fprint(os.Stderr, `Usage: cc-web-mcp [command]

Commands:
  serve        Start the cc-web MCP server over stdio.
  init         Initialize Claude Code integration.
  doctor       Check local cc-web setup.
  config       Show or initialize cc-web configuration.
  hook-guard   Run the Claude Code hook guard.
`)
}

func serveCmd(args []string) error {
	if len(args) > 0 {
		return errors.New("serve does not accept subcommand arguments")
	}
	return runServer()
}

func initCmd(args []string) error {
	return runInstall(args)
}

func doctorCmd(args []string) error {
	return runDoctor(args)
}

func configCmd(args []string) error {
	return runConfig(args)
}

func guardCmd(args []string) error {
	return runGuard(args)
}
