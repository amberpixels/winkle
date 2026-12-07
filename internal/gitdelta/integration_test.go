package gitdelta

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/amberpixels/winkle/internal/gittest"
)

// look reads the repo in dir, prints the delta against prev and returns the new Snapshot.
func look(t *testing.T, dir string, prev *Snapshot) ([]string, Snapshot) {
	t.Helper()
	r := &Repo{Run: ExecRunner{}, Dir: dir}
	_, cur, err := r.Read()
	if err != nil {
		t.Fatal(err)
	}
	lines, err := r.Delta(prev, cur)
	if err != nil {
		t.Fatal(err)
	}
	return lines, cur
}

// stripSHAs drops the leading short sha of commit lines, so the expectations stay stable.
func stripSHAs(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		if sha, rest, ok := strings.Cut(l, " ["); ok && !strings.Contains(sha, " ") {
			l = "[" + rest
		}
		out[i] = l
	}
	return out
}

func TestRealRepo(t *testing.T) {
	g := gittest.New(t)
	g.Commit("one")
	g.Commit("two", "--author", "Bot <bot@ci.example>")

	// First Look: a Full update.
	lines, snap := look(t, g.Dir, nil)
	want := []string{
		"Git snapshot at prompt time (local, not fetched):",
		"## main",
		"Last commits:",
		"[other] two",
		"[ours ] one",
	}
	if got := stripSHAs(lines); !slices.Equal(got, want) {
		t.Fatalf("first\n got: %q\nwant: %q", got, want)
	}

	// Nothing changed: nothing printed.
	if lines, _ := look(t, g.Dir, &snap); lines != nil {
		t.Fatalf("unchanged printed %q", lines)
	}

	// Status only.
	g.Write("dirty.txt", "x")
	lines, snap = look(t, g.Dir, &snap)
	want = []string{
		"Git changed since the last snapshot (local, not fetched):",
		"Working tree:",
		"## main",
		"?? dirty.txt",
	}
	if !slices.Equal(lines, want) {
		t.Fatalf("status only\n got: %q\nwant: %q", lines, want)
	}

	// Fast-forward with 12 new commits.
	for i := range 12 {
		g.Commit("ff" + string(rune('a'+i)))
	}
	lines, snap = look(t, g.Dir, &snap)
	got := stripSHAs(lines)
	if got[1] != "New commits (12):" || got[2] != "[ours ] ffl" || !slices.Contains(got, "... and 2 more") {
		t.Fatalf("fast-forward: %q", got)
	}

	// Non-fast-forward: reset back two commits.
	old := snap.Head
	g.Git("reset", "-q", "--hard", "HEAD~2")
	lines, _ = look(t, g.Dir, &snap)
	if !strings.HasPrefix(lines[1], "HEAD moved from "+old[:7]+" (not a fast-forward)") {
		t.Fatalf("non-fast-forward: %q", lines)
	}
}

// A switch to a branch that is ahead of the old HEAD says it switched, rather than presenting the
// branch's existing commits as new work.
func TestBranchSwitchIsNamed(t *testing.T) {
	g := gittest.New(t)
	g.Commit("base")
	g.Git("switch", "-q", "-c", "feat")
	g.Commit("feat-one")
	g.Commit("feat-two")
	g.Git("switch", "-q", "main")

	_, snap := look(t, g.Dir, nil)
	g.Git("switch", "-q", "feat")
	lines, _ := look(t, g.Dir, &snap)
	if len(lines) < 2 || lines[1] != "Switched from main to feat." {
		t.Fatalf("branch switch: %q", lines)
	}
}

func TestOutsideRepo(t *testing.T) {
	r := &Repo{Run: ExecRunner{}, Dir: t.TempDir()}
	if _, _, err := r.Read(); !errors.Is(err, ErrNotRepo) {
		t.Fatalf("err = %v, want ErrNotRepo", err)
	}
}

func TestKeyIsTopLevel(t *testing.T) {
	g := gittest.New(t)
	sub := filepath.Join(g.Dir, "a", "b")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	top, _, err := (&Repo{Run: ExecRunner{}, Dir: g.Dir}).Read()
	if err != nil {
		t.Fatal(err)
	}
	key, _, err := (&Repo{Run: ExecRunner{}, Dir: sub}).Read()
	if err != nil {
		t.Fatal(err)
	}
	if key != top {
		t.Fatalf("subdir key = %q, want the top level %q", key, top)
	}
}

// A repo reached through a symlink has the same Repo key as through its real path, so a session
// that sees both paths keeps one Snapshot.
func TestKeyIgnoresSymlinks(t *testing.T) {
	g := gittest.New(t)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(g.Dir, link); err != nil {
		t.Fatal(err)
	}
	direct, _, err := (&Repo{Run: ExecRunner{}, Dir: g.Dir}).Read()
	if err != nil {
		t.Fatal(err)
	}
	viaLink, _, err := (&Repo{Run: ExecRunner{}, Dir: link}).Read()
	if err != nil {
		t.Fatal(err)
	}
	if viaLink != direct {
		t.Fatalf("key through the symlink = %q, through the real path = %q", viaLink, direct)
	}
}
