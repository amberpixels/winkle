package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/amberpixels/winkle/internal/gittest"
)

// The scenarios live in internal/app. This smoke test covers only what main.go owns: reading
// stdin, the session argument, the verbs and their aliases, and the exit codes.

var bin string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "winkle-bin")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	bin = filepath.Join(dir, "winkle")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build: %v\n%s", err, out)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type result struct {
	stdout, stderr string
	code           int
}

// exe runs the binary in repo with stdin from payload, or from /dev/null when payload is empty.
func exe(t *testing.T, home, repo, payload string, args ...string) result {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = repo
	if payload != "" {
		cmd.Stdin = strings.NewReader(payload)
	} else {
		null, err := os.Open(os.DevNull)
		if err != nil {
			t.Fatal(err)
		}
		defer null.Close()
		cmd.Stdin = null
	}
	cmd.Env = append(os.Environ(),
		"HOME="+home,
		"XDG_CONFIG_HOME="+filepath.Join(home, ".config"),
		"WINKLE_NOW=2026-12-07T10:00:00Z",
	)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	r := result{stdout: out.String(), stderr: errOut.String()}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		r.code = exit.ExitCode()
	case err != nil:
		t.Fatal(err)
	}
	return r
}

func TestSmoke(t *testing.T) {
	repo := gittest.New(t)
	repo.Commit("init")
	home := t.TempDir()
	payload := `{"session_id":"s1","cwd":"` + repo.Dir + `"}`

	t.Run("a piped payload prints once, then nothing", func(t *testing.T) {
		first := exe(t, home, repo.Dir, payload, "news")
		if first.code != 0 || !strings.Contains(first.stdout, "Environment update:\n") {
			t.Fatalf("first Look: %+v", first)
		}
		if second := exe(t, home, repo.Dir, payload, "news"); second.stdout != "" || second.code != 0 {
			t.Fatalf("second Look: %+v", second)
		}
	})

	t.Run("a hand run takes the session argument and the working directory", func(t *testing.T) {
		first := exe(t, home, repo.Dir, "", "news", "hand")
		if !strings.Contains(first.stdout, "[ours ] init") {
			t.Fatalf("first hand Look: %+v", first)
		}
		if second := exe(t, home, repo.Dir, "", "news", "hand"); second.stdout != "" {
			t.Fatalf("second hand Look printed: %q", second.stdout)
		}
		exe(t, home, repo.Dir, "", "reset", "hand")
		if third := exe(t, home, repo.Dir, "", "news", "hand"); third.stdout != first.stdout {
			t.Fatalf("after reset\n got: %q\nwant: %q", third.stdout, first.stdout)
		}
	})

	// Sessions that loaded an older hooks.json keep calling the earlier verbs until they reload.
	t.Run("the earlier verbs still work", func(t *testing.T) {
		for _, verb := range []string{"prompt", "start", "session-start"} {
			r := exe(t, home, repo.Dir, `{"session_id":"alias"}`, verb)
			if r.code != 0 || strings.Contains(r.stderr, "usage") {
				t.Errorf("%s: %+v", verb, r)
			}
		}
	})

	t.Run("an unknown verb from a hook exits 0", func(t *testing.T) {
		if r := exe(t, home, repo.Dir, `{}`, "frobnicate"); r.code != 0 || !strings.Contains(r.stderr, "usage") {
			t.Fatalf("unknown verb: %+v", r)
		}
	})
}

func TestConfigVerb(t *testing.T) {
	home := t.TempDir()
	dir := t.TempDir()

	list := exe(t, home, dir, "", "config")
	if list.code != 0 ||
		!strings.Contains(list.stdout, "config: "+filepath.Join(home, ".config", "winkle", "config.yaml")) ||
		!strings.Contains(list.stdout, "schedule  false  (default)") {
		t.Fatalf("list: %+v", list)
	}
	if get := exe(t, home, dir, "", "config", "schedule"); get.stdout != "false\n" {
		t.Fatalf("get: %+v", get)
	}
	if set := exe(t, home, dir, "", "config", "schedule", "true"); set.code != 0 || set.stdout != "schedule = true\n" {
		t.Fatalf("set: %+v", set)
	}
	if get := exe(t, home, dir, "", "config", "schedule"); get.stdout != "true\n" {
		t.Fatalf("get after set: %+v", get)
	}
	if list := exe(t, home, dir, "", "config"); !strings.Contains(list.stdout, "schedule  true   (file)") {
		t.Fatalf("list after set: %q", list.stdout)
	}
	for _, args := range [][]string{{"config", "shedule"}, {"config", "git", "maybe"}, {"config", "a", "b", "c"}} {
		if r := exe(t, home, dir, `{}`, args...); r.code != 1 || r.stderr == "" {
			t.Errorf("%v: want exit 1 with a message, got %+v", args, r)
		}
	}
}
