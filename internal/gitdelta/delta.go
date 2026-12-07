package gitdelta

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// gitTimeout stays under the hook's 5s timeout, so a hung git still lets the Time part print.
	gitTimeout = 3 * time.Second

	lastCommits   = 3  // commits shown in a Full update and after a non-fast-forward move
	maxNewCommits = 10 // new commits listed on a fast-forward before "... and N more"
)

// Runner runs git in a directory and returns its stdout.
type Runner interface {
	Run(dir string, args ...string) (string, error)
}

// ExecRunner runs the real git binary.
// It shells out rather than using go-git, because real git is faster on status and is the truth.
type ExecRunner struct{}

// Run runs `git --no-optional-locks <args>` in dir, killed after gitTimeout.
func (ExecRunner) Run(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	//nolint:gosec // the args are git subcommands this package builds; shas come from git itself
	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-optional-locks"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

// Snapshot is a repo's HEAD and status lines as of the last Look, stored under its Repo key.
type Snapshot struct {
	Head   string   `json:"head"`
	Branch string   `json:"branch,omitempty"` // empty when detached, and in files from before it was kept
	Status []string `json:"status"`
}

// ErrNotRepo means the directory is outside any git repo, so the part prints nothing.
var ErrNotRepo = errors.New("not a git repository")

// Repo reads one repo's state through a Runner.
type Repo struct {
	Run Runner
	Dir string

	identity *identity
}

// Read runs one `git status` and returns the repo's key and its current snapshot.
// The key is the repo's top level, found by walking up to `.git`, so it costs no extra process.
func (r *Repo) Read() (string, Snapshot, error) {
	out, err := r.Run.Run(r.Dir, "status", "--porcelain=v2", "--branch")
	if err != nil {
		if isNotRepo(err) {
			return "", Snapshot{}, ErrNotRepo
		}
		// A timeout, a missing git or a broken index must reach stderr, not pass as "not a repo".
		return "", Snapshot{}, err
	}
	st := ParseStatus(out)
	key := topLevel(r.Dir)
	if key == "" {
		// GIT_DIR or similar points outside the tree: ask git itself.
		top, err := r.Run.Run(r.Dir, "rev-parse", "--show-toplevel")
		if err != nil {
			return "", Snapshot{}, err
		}
		key = strings.TrimSpace(top)
	}
	return key, Snapshot{Head: st.Head, Branch: st.Branch, Status: st.Lines()}, nil
}

// isNotRepo reports whether git refused because the directory is outside any repo (exit 128).
func isNotRepo(err error) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 128 &&
		strings.Contains(string(exit.Stderr), "not a git repository")
}

// topLevel walks up from dir to the first `.git`. It resolves symlinks first, so a repo reached
// through a link has the same key as through its real path.
func topLevel(dir string) string {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// Delta returns the lines to print for the move from prev to cur.
// A nil prev means the first Look in this repo, which prints a Full update.
// No change returns no lines.
func (r *Repo) Delta(prev *Snapshot, cur Snapshot) ([]string, error) {
	if prev == nil {
		lines := []string{"Git snapshot at prompt time (local, not fetched):"}
		lines = append(lines, cur.Status...)
		if cur.Head != "" {
			commits, err := r.commits(fmt.Sprintf("-%d", lastCommits), cur.Head)
			if err != nil {
				return nil, err
			}
			lines = append(lines, "Last commits:")
			lines = append(lines, commits...)
		}
		return lines, nil
	}

	headMoved := cur.Head != prev.Head
	statusChanged := !slices.Equal(cur.Status, prev.Status)
	if !headMoved && !statusChanged {
		return nil, nil
	}

	lines := []string{"Git changed since the last snapshot (local, not fetched):"}
	// An empty old branch is a detached HEAD or a file from before branches were kept, not a switch.
	if prev.Branch != "" && cur.Branch != "" && prev.Branch != cur.Branch {
		lines = append(lines, fmt.Sprintf("Switched from %s to %s.", prev.Branch, cur.Branch))
	}
	if headMoved {
		moved, err := r.headMove(prev.Head, cur.Head)
		if err != nil {
			return nil, err
		}
		lines = append(lines, moved...)
	}
	if statusChanged {
		lines = append(lines, "Working tree:")
		lines = append(lines, cur.Status...)
	}
	return lines, nil
}

func (r *Repo) headMove(oldHead, newHead string) ([]string, error) {
	if newHead == "" {
		return []string{fmt.Sprintf("HEAD moved from %s to an unborn branch", short(oldHead))}, nil
	}
	rangeArg := newHead
	if oldHead != "" {
		if _, err := r.Run.Run(r.Dir, "merge-base", "--is-ancestor", oldHead, newHead); err != nil {
			commits, err := r.commits(fmt.Sprintf("-%d", lastCommits), newHead)
			if err != nil {
				return nil, err
			}
			lines := []string{fmt.Sprintf("HEAD moved from %s (not a fast-forward). Last commits:", short(oldHead))}
			return append(lines, commits...), nil
		}
		rangeArg = oldHead + ".." + newHead
	}
	countOut, err := r.Run.Run(r.Dir, "rev-list", "--count", rangeArg)
	if err != nil {
		return nil, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(countOut))
	if err != nil {
		return nil, fmt.Errorf("parse commit count %q: %w", countOut, err)
	}
	if oldHead == "" && n > lastCommits {
		// HEAD was unborn (a new repo or an orphan branch), so its whole history is not new work.
		commits, err := r.commits(fmt.Sprintf("-%d", lastCommits), newHead)
		if err != nil {
			return nil, err
		}
		lines := []string{fmt.Sprintf("HEAD is now at %s. Last commits:", short(newHead))}
		return append(lines, commits...), nil
	}
	commits, err := r.commits(fmt.Sprintf("-%d", maxNewCommits), rangeArg)
	if err != nil {
		return nil, err
	}
	lines := []string{fmt.Sprintf("New commits (%d):", n)}
	lines = append(lines, commits...)
	if n > maxNewCommits {
		lines = append(lines, fmt.Sprintf("... and %d more", n-maxNewCommits))
	}
	return lines, nil
}

// commits formats `git log` lines as "<sha> [ours ] <subject>" or "<sha> [other] <subject>".
func (r *Repo) commits(args ...string) ([]string, error) {
	out, err := r.Run.Run(r.Dir, append([]string{"log", "--format=%h%x1f%ae%x1f%an%x1f%s"}, args...)...)
	if err != nil {
		return nil, err
	}
	id := r.whoami()
	var lines []string
	for line := range strings.SplitSeq(strings.TrimRight(out, "\n"), "\n") {
		f := strings.SplitN(line, "\x1f", 4)
		if len(f) < 4 {
			continue
		}
		mark := "other"
		if id.matches(f[1], f[2]) {
			mark = "ours "
		}
		lines = append(lines, f[0]+" ["+mark+"] "+f[3])
	}
	return lines, nil
}

type identity struct {
	email, name string
}

// matches reports whether a commit's author is this repo's git identity:
// the email case-insensitively, or the name exactly.
func (id identity) matches(email, name string) bool {
	return (email != "" && id.email != "" && strings.EqualFold(email, id.email)) ||
		(name != "" && id.name != "" && name == id.name)
}

// whoami reads user.email and user.name once, and only when commit lines are printed.
func (r *Repo) whoami() identity {
	if r.identity != nil {
		return *r.identity
	}
	var id identity
	// Exit 1 means neither key is set, so an error leaves the identity empty.
	out, _ := r.Run.Run(r.Dir, "config", "--get-regexp", `^user\.(name|email)$`)
	for line := range strings.SplitSeq(out, "\n") {
		key, val, _ := strings.Cut(line, " ")
		switch key {
		case "user.email":
			id.email = val
		case "user.name":
			id.name = val
		}
	}
	r.identity = &id
	return id
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
