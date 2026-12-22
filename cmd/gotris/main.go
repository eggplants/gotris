// Command gotris is a falling-block puzzle game for the terminal, a Go port
// of rbtris, which is a Ruby port of shtris.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/eggplants/gotris/internal/gotris"
)

// version is set by GoReleaser via -ldflags "-X main.version=...".
var version = ""

func getVersion() string {
	v := version
	if v == "" {
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
			v = info.Main.Version
		}
	}
	if v == "" {
		return "dev"
	}
	// GoReleaser gives 1.2.3 and `go install` v1.2.3: print the former.
	return strings.TrimPrefix(v, "v")
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run returns the exit status: 0, 1 on a usage error, 130 when Ctrl-C
// aborted the game, or 128 + N when signal N ended it. It restores the
// terminal itself, as os.Exit skips deferred calls.
func run(args []string, stdout, stderr io.Writer) int {
	ver := getVersion()
	opts, err := gotris.ParseArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", gotris.Prog, err)
		io.WriteString(stderr, gotris.Usage(ver))
		return 1
	}
	switch {
	case opts.PrintUsage:
		io.WriteString(stdout, gotris.Usage(ver))
		return 0
	case opts.PrintVersion:
		fmt.Fprintln(stdout, ver)
		return 0
	}

	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) {
		fmt.Fprintf(stderr, "%s: needs an interactive terminal\n", gotris.Prog)
		return 1
	}

	input := gotris.NewInput()
	t := newTerminal(os.Stdin, os.Stdout, input)
	if opts.Debug {
		t.Log("=== Debug mode enabled ===")
	}
	game := gotris.NewGame(opts, t)

	if err := t.enter(); err != nil {
		t.leave("Abort")
		fmt.Fprintf(stderr, "%s: %v\n", gotris.Prog, err)
		return 1
	}
	func() {
		// Deferred, so that a panic leaves the terminal usable too.
		defer func() {
			if t.interrupted {
				t.leave("Abort")
			} else {
				t.leave("Quit")
			}
		}()
		play(game, t, input)
		if game.GameOver() && !t.interrupted {
			t.waitEnter()
		}
	}()
	if sig, ok := t.signal.(syscall.Signal); ok {
		return 128 + int(sig)
	}
	if t.interrupted {
		return 130
	}
	return 0
}

// play is the controller loop: wait for a key or the next timer, then act.
func play(game *gotris.Game, t *terminal, input *gotris.Input) {
	game.Start()
	for game.Running() && !t.interrupted {
		timeout := time.Second
		if deadline, ok := game.NextDeadline(); ok {
			timeout = time.Duration((deadline - t.Now()) * float64(time.Second))
			timeout = min(max(timeout, 0), time.Second)
		}

		keys, err := t.waitInput(timeout)
		if errors.Is(err, io.EOF) {
			// stdin closed: end the game, even if it is paused.
			game.Command(gotris.Quit)
			if game.Running() {
				return
			}
		}
		for _, c := range keys {
			cmd := input.Feed(c, game.Capture())
			if cmd == gotris.Abort {
				t.interrupted = true
			} else if cmd != gotris.NoCommand && game.Running() {
				game.Command(cmd)
			}
		}
		game.RunTimers(t.Now())
		game.FlushScreen()
	}
}
