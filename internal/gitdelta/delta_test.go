package gitdelta

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

// fakeRunner answers git commands from a table keyed by the joined args.
type fakeRunner struct {
	answers map[string]string
	fail    map[string]bool
	calls   []string
}

func (f *fakeRunner) Run(_ string, args ...string) (string, error) {
	key := strings.Join(args, " ")
	f.calls = append(f.calls, key)
	if f.fail[key] {
		return "", errors.New("exit status 1")
	}
	out, ok := f.answers[key]
	if !ok {
		return "", fmt.Errorf("unexpected git %s", key)
	}
	return out, nil
}

const logFmt = "log --format=%h%x1f%ae%x1f%an%x1f%s"

func logLine(sha, email, name, subject string) string {
	return strings.Join([]string{sha, email, name, subject}, "\x1f") + "\n"
}

func TestDelta(t *testing.T) {
	identity := "user.name Ann Example\nuser.email ann@example.com\n"
	status := []string{"## main", " M a.go"}
	clean := []string{"## main"}

	tests := []struct {
		name    string
		prev    *Snapshot
		cur     Snapshot
		answers map[string]string
		fail    map[string]bool
		want    []string
	}{
		{
			name: "first Look: status and the last 3 commits, ours and other",
			cur:  Snapshot{Head: "c3", Status: status},
			answers: map[string]string{
				logFmt + " -3 c3": logLine("c3", "ANN@example.com", "someone", "third") +
					logLine("c2", "bot@ci", "Ann Example", "second") +
					logLine("c1", "bot@ci", "ci bot", "first"),
			},
			want: []string{
				"Git snapshot at prompt time (local, not fetched):",
				"## main", " M a.go",
				"Last commits:",
				"c3 [ours ] third",
				"c2 [ours ] second",
				"c1 [other] first",
			},
		},
		{
			name: "first Look before any commit",
			cur:  Snapshot{Status: []string{"## No commits yet on main"}},
			want: []string{"Git snapshot at prompt time (local, not fetched):", "## No commits yet on main"},
		},
		{
			name: "nothing changed",
			prev: &Snapshot{Head: "c3", Status: status},
			cur:  Snapshot{Head: "c3", Status: status},
			want: nil,
		},
		{
			name: "status only",
			prev: &Snapshot{Head: "c3", Status: status},
			cur:  Snapshot{Head: "c3", Status: clean},
			want: []string{"Git changed since the last snapshot (local, not fetched):", "Working tree:", "## main"},
		},
		{
			name: "fast-forward with more than 10 commits",
			prev: &Snapshot{Head: "a", Status: clean},
			cur:  Snapshot{Head: "b", Status: clean},
			answers: map[string]string{
				"merge-base --is-ancestor a b": "",
				"rev-list --count a..b":        "12\n",
				logFmt + " -10 a..b":           logLine("b", "x@y", "X", "newest"),
			},
			want: []string{
				"Git changed since the last snapshot (local, not fetched):",
				"New commits (12):",
				"b [other] newest",
				"... and 2 more",
			},
		},
		{
			name: "first commit in a new repo",
			prev: &Snapshot{Head: "", Status: []string{"## No commits yet on main"}},
			cur:  Snapshot{Head: "c1", Status: clean},
			answers: map[string]string{
				"rev-list --count c1": "1\n",
				logFmt + " -10 c1":    logLine("c1", "ann@example.com", "", "init"),
			},
			want: []string{
				"Git changed since the last snapshot (local, not fetched):",
				"New commits (1):",
				"c1 [ours ] init",
				"Working tree:",
				"## main",
			},
		},
		{
			name: "from an unborn HEAD to a long history",
			prev: &Snapshot{Head: "", Status: []string{"## No commits yet on main"}},
			cur:  Snapshot{Head: "c50", Status: clean},
			answers: map[string]string{
				"rev-list --count c50": "50\n",
				logFmt + " -3 c50":     logLine("c50", "x@y", "X", "latest"),
			},
			want: []string{
				"Git changed since the last snapshot (local, not fetched):",
				"HEAD is now at c50. Last commits:",
				"c50 [other] latest",
				"Working tree:",
				"## main",
			},
		},
		{
			name: "non-fast-forward",
			prev: &Snapshot{Head: "aaaaaaaaaa", Status: clean},
			cur:  Snapshot{Head: "b", Status: clean},
			fail: map[string]bool{"merge-base --is-ancestor aaaaaaaaaa b": true},
			answers: map[string]string{
				logFmt + " -3 b": logLine("b", "x@y", "X", "other branch"),
			},
			want: []string{
				"Git changed since the last snapshot (local, not fetched):",
				"HEAD moved from aaaaaaa (not a fast-forward). Last commits:",
				"b [other] other branch",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answers := map[string]string{`config --get-regexp ^user\.(name|email)$`: identity}
			maps.Copy(answers, tt.answers)
			r := &Repo{Run: &fakeRunner{answers: answers, fail: tt.fail}}
			got, err := r.Delta(tt.prev, tt.cur)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("lines\n got: %q\nwant: %q", got, tt.want)
			}
		})
	}
}

// Identity is read only when commit lines print, and then once.
func TestIdentityReadLazily(t *testing.T) {
	f := &fakeRunner{answers: map[string]string{}}
	r := &Repo{Run: f}
	if _, err := r.Delta(
		&Snapshot{Head: "a", Status: []string{"x"}},
		Snapshot{Head: "a", Status: []string{"y"}},
	); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("status-only delta ran git: %q", f.calls)
	}
}
