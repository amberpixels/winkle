// Command winkle tells Claude what changed since the last turn.
//
//	winkle news [session]    print the Update, if anything changed since the last Look
//	winkle reset [session]   forget what this session was shown, and prune sessions idle for a week
//	winkle version           print the version
//
// hooks/hooks.json runs news on every prompt and reset when a session starts, resumes, clears or
// compacts. Claude Code passes the session id and cwd as JSON on stdin. Run by hand, the optional
// session argument stands in for it, and the cwd is the working directory.
//
// news and reset always exit 0, because a failing hook must never block a prompt.
// Glossary: README.md.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/amberpixels/winkle/internal/app"
	"github.com/amberpixels/winkle/internal/hookio"
)

var version = "dev"

func main() {
	code := 0
	func() {
		// An unrecovered panic exits 2, which Claude Code treats as "block this prompt".
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "winkle: panic: %v\n", r)
			}
		}()
		code = run(os.Args[1:])
	}()
	os.Exit(code)
}

// run runs one verb and returns the exit code.
func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 1
	}
	var reset bool
	switch args[0] {
	case "version", "--version":
		fmt.Println(version)
		return 0
	case "news", "prompt":
	case "reset", "start", "session-start":
		reset = true
	default:
		usage()
		// A newer hooks.json may name a verb this binary lacks. Piped, that is the hook, so exit 0;
		// typed in a terminal, it is a typo worth a failing exit.
		if isTerminal(os.Stdin) {
			return 1
		}
		return 0
	}
	// prompt, start and session-start are the earlier names. Sessions that loaded an older
	// hooks.json keep calling them until /reload-plugins, so they stay as hidden aliases for now.

	in := readInput(args[1:])
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "winkle: %v\n", err)
		return 0
	}
	env := app.DefaultEnv(home, os.Getenv("XDG_CONFIG_HOME"), now(), os.Stderr)

	if reset {
		app.Reset(in, env)
		return 0
	}
	fmt.Print(app.News(in, env))
	return 0
}

// readInput reads the hook payload from stdin. Run by hand from a terminal there is no payload,
// so stdin is skipped rather than waited on. A session id given as an argument fills in a missing
// one, which lets a manual run keep state, and the cwd falls back to the working directory.
func readInput(args []string) hookio.Input {
	var in hookio.Input
	if !isTerminal(os.Stdin) {
		var err error
		if in, err = hookio.Read(os.Stdin); err != nil {
			fmt.Fprintf(os.Stderr, "winkle: %v\n", err)
		}
	}
	if in.SessionID == "" && len(args) > 0 {
		in.SessionID = args[0]
	}
	if in.Cwd == "" {
		in.Cwd, _ = os.Getwd()
	}
	return in
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// now reads WINKLE_NOW (RFC 3339) when set. It exists for tests, which need a fixed clock.
func now() time.Time {
	if v := os.Getenv("WINKLE_NOW"); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			return t
		}
		fmt.Fprintf(os.Stderr, "winkle: WINKLE_NOW=%q is not RFC 3339; using the clock\n", v)
	}
	return time.Now()
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: winkle news [session] | reset [session] | version")
}
