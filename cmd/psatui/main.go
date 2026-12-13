// Command psatui is a terminal UI for ConnectWise PSA.
package main

import (
	"fmt"
	"io"
	"os"

	"github.com/byitkc/psatui/internal/paths"
)

const usage = `Usage: psatui <command>

Commands:
  cache clear   Delete cached PSA setup data (boards, statuses, members, ...)
  version       Print the version
  help          Show this help
`

// version is set at release time by GoReleaser via -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 2 && args[0] == "cache" && args[1] == "clear":
		if err := paths.ClearCache(); err != nil {
			fmt.Fprintln(stderr, "psatui:", err)
			return 1
		}
		fmt.Fprintln(stdout, "Cleared cache:", paths.CacheDir())
		return 0
	case len(args) == 1 && (args[0] == "version" || args[0] == "--version"):
		fmt.Fprintln(stdout, "psatui", version)
		return 0
	case len(args) == 1 && (args[0] == "help" || args[0] == "-h" || args[0] == "--help"):
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
}
