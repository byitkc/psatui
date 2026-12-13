// Command psatui is a terminal UI for ConnectWise PSA.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/byitkc/psatui/internal/app"
	"github.com/byitkc/psatui/internal/browser"
	"github.com/byitkc/psatui/internal/config"
	"github.com/byitkc/psatui/internal/paths"
	"github.com/byitkc/psatui/internal/state"
	"github.com/byitkc/psatui/internal/tui"
)

const usage = `Usage: psatui [-t|--ticket NUMBER | -b|--board NAME] [command]

With no command, starts the terminal UI.

Options:
  -t, --ticket NUMBER   Start the terminal UI on this ticket
  -b, --board NAME      Start on this board; a partial or fuzzy name opens
                        the only match, or lists the matches to choose from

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

// startFlags are the options that choose the TUI's first screen.
type startFlags struct {
	ticket int
	board  string
}

// parseStartFlags parses -t/--ticket and -b/--board ("-t N", "-t=N", ...).
// isFlag is false when args are not start flags (e.g. a command).
func parseStartFlags(args []string) (f startFlags, isFlag bool, err error) {
	if len(args) == 0 || !strings.HasPrefix(args[0], "-") {
		return f, false, nil
	}
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		switch name {
		case "-t", "--ticket", "-b", "--board":
		default:
			if i == 0 {
				return f, false, nil
			}
			return f, true, fmt.Errorf("unexpected argument %q", args[i])
		}
		if !hasValue {
			if i+1 >= len(args) {
				return f, true, errors.New(name + " needs a value")
			}
			i++
			value = args[i]
		}
		if name == "-t" || name == "--ticket" {
			id, err := strconv.Atoi(strings.TrimPrefix(value, "#"))
			if err != nil || id <= 0 {
				return f, true, fmt.Errorf("invalid ticket number %q", value)
			}
			f.ticket = id
		} else {
			if strings.TrimSpace(value) == "" {
				return f, true, errors.New(name + " needs a board name")
			}
			f.board = value
		}
	}
	if f.ticket > 0 && f.board != "" {
		return f, true, errors.New("use either --ticket or --board, not both")
	}
	return f, true, nil
}

func run(args []string, stdout, stderr io.Writer) int {
	if f, isFlag, err := parseStartFlags(args); isFlag {
		if err != nil {
			fmt.Fprintln(stderr, "psatui:", err)
			fmt.Fprint(stderr, usage)
			return 2
		}
		return runTUI(stderr, f)
	}
	switch {
	case len(args) == 0:
		return runTUI(stderr, startFlags{})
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

// openLog opens psatui.log in the state directory. PSATUI_DEBUG=1 enables
// per-request debug records.
func openLog() (*slog.Logger, io.Closer, error) {
	path, err := paths.StateFile("psatui.log")
	if err != nil {
		return nil, nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("open log: %w", err)
	}
	level := slog.LevelInfo
	if os.Getenv("PSATUI_DEBUG") != "" {
		level = slog.LevelDebug
	}
	return slog.New(slog.NewTextHandler(f, &slog.HandlerOptions{Level: level})), f, nil
}

// runTUI starts the terminal UI, opening the ticket or board in start after
// connecting.
func runTUI(stderr io.Writer, start startFlags) int {
	log, logFile, err := openLog()
	if err != nil {
		fmt.Fprintln(stderr, "psatui:", err)
		return 1
	}
	defer logFile.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	prefs, err := state.PrefsFile{}.Load()
	if err != nil {
		log.Warn("preferences unavailable, using defaults", slog.Any("error", err))
	}

	d := tui.Deps{
		Ctx:        ctx,
		Filters:    state.Filters{},
		OpenURL:    browser.Open,
		Prefs:      prefs,
		PrefsStore: state.PrefsFile{},
		OpenTicket: start.ticket,
		OpenBoard:  start.board,
		Connect: func(ctx context.Context, cfg config.Config, privateKey string) (tui.Service, error) {
			s, err := app.Connect(ctx, cfg, privateKey, log)
			if err != nil {
				return nil, err
			}
			return s, nil
		},
		SaveCredentials: func(cfg config.Config, privateKey string) error {
			path, err := config.Path()
			if err != nil {
				return err
			}
			if err := config.Save(path, cfg); err != nil {
				return err
			}
			return cfg.SetPrivateKey(privateKey)
		},
	}

	path, err := config.Path()
	if err != nil {
		fmt.Fprintln(stderr, "psatui:", err)
		return 1
	}
	cfg, err := config.Load(path)
	switch {
	case errors.Is(err, config.ErrNotFound):
		d.NeedsSetup = true
	case err != nil:
		d.NeedsSetup = true
		d.SetupError = err.Error()
	default:
		key, err := cfg.PrivateKey()
		switch {
		case errors.Is(err, config.ErrNoPrivateKey):
			d.NeedsSetup = true
		case err != nil:
			d.NeedsSetup = true
			d.SetupError = err.Error()
		default:
			d.PrivateKey = key
		}
	}
	d.Config = cfg

	if _, err := tea.NewProgram(tui.New(d), tea.WithContext(ctx)).Run(); err != nil {
		log.Error("tui exited", slog.Any("error", err))
		fmt.Fprintln(stderr, "psatui:", err)
		return 1
	}
	return 0
}
