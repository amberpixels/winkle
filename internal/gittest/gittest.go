// Package gittest builds throwaway git repos for tests, isolated from the user's own git config.
package gittest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Identity is the author every Repo commits as.
const (
	Name  = "Ann Example"
	Email = "ann@example.com"
)

// Repo is a git repo in a temp dir.
type Repo struct {
	t   testing.TB
	Dir string
}

// New creates a repo on branch main with a local identity. It isolates git from the user's global
// and system config for the rest of the test, child processes included, and skips without git.
func New(t testing.TB) *Repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := &Repo{t: t, Dir: t.TempDir()}
	r.Git("init", "-q", "-b", "main")
	r.Git("config", "user.name", Name)
	r.Git("config", "user.email", Email)
	r.Git("config", "commit.gpgsign", "false")
	return r
}

// Git runs git in the repo and returns its combined output, failing the test on an error.
func (r *Repo) Git(args ...string) string {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "git", args...)
	cmd.Dir = r.Dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// Commit writes <msg>.txt and commits everything with msg as the subject.
func (r *Repo) Commit(msg string, extra ...string) {
	r.t.Helper()
	r.Write(msg+".txt", msg)
	r.Git("add", "-A")
	r.Git(append([]string{"commit", "-q", "-m", msg}, extra...)...)
}

// Write creates or overwrites a file in the repo, creating its directories.
func (r *Repo) Write(name, body string) {
	r.t.Helper()
	path := filepath.Join(r.Dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		r.t.Fatal(err)
	}
}
