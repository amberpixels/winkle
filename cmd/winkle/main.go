// Command winkle tells Claude what changed since the last turn.
//
//	winkle news [session]        print the Update, if anything changed since the last Look
//	winkle reset [session]       forget what this session was shown, and prune sessions idle for a week
//	winkle config [key [value]]  read the Config, or write one value
//	winkle version               print the version
//
// hooks/hooks.json runs news on every prompt and reset when a session starts, resumes, clears or
// compacts. Claude Code passes the session id and cwd as JSON on stdin. Run by hand, the optional
// session argument stands in for it, and the cwd is the working directory.
//
// news and reset always exit 0, because a failing hook must never block a prompt.
// Glossary: docs/glossary.md.
package main

import (
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/amberpixels/winkle/internal/app"
	"github.com/amberpixels/winkle/internal/config"
	"github.com/amberpixels/winkle/internal/hookio"
)

// version is stamped by just install. A plain go install leaves it empty, and the module version
// Go records takes its place.
var version = ""

func versionString() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return strings.TrimPrefix(bi.Main.Version, "v")
	}
	return "dev"
}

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
		fmt.Println(versionString())
		return 0
	case "config":
		return configCmd(args[1:])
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

// configCmd reads or writes the Config. Only a person runs it, never a hook, so bad input exits 1.
//
//	winkle config                  every key, its value, and whether the file or the default set it
//	winkle config <key>            one value
//	winkle config <key> <value>    write one value (true or false)
func configCmd(args []string) int {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "winkle config: %v\n", err)
		return 1
	}
	dir := app.DefaultEnv(home, os.Getenv("XDG_CONFIG_HOME"), time.Now(), os.Stderr).ConfigDir

	switch len(args) {
	case 0:
		cfg, path, set, err := config.LoadWithSources(dir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "winkle config: %v\n", err)
			return 1
		}
		fmt.Printf("config: %s\n", path)
		width := 0
		for _, k := range config.Keys() {
			width = max(width, len(k))
		}
		for _, k := range config.Keys() {
			v, _ := cfg.Get(k)
			source := "default"
			if set[k] {
				source = "file"
			}
			fmt.Printf("%-*s  %-5t  (%s)\n", width, k, v, source)
		}
		return 0
	case 1:
		cfg, _, _, err := config.LoadWithSources(dir)
		if err != nil {
			fmt.Fprintf(os.Stderr, "winkle config: %v\n", err)
			return 1
		}
		v, err := cfg.Get(args[0])
		if err != nil {
			fmt.Fprintf(os.Stderr, "winkle config: %v\n", err)
			return 1
		}
		fmt.Println(v)
		return 0
	case 2:
		if err := config.SetValue(dir, args[0], args[1]); err != nil {
			fmt.Fprintf(os.Stderr, "winkle config: %v\n", err)
			return 1
		}
		fmt.Printf("%s = %s\n", args[0], args[1])
		return 0
	}
	fmt.Fprintln(os.Stderr, "usage: winkle config [key [true|false]]")
	return 1
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: winkle news [session] | reset [session] | config [key [true|false]] | version")
}
