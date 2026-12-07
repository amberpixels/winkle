package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/amberpixels/winkle/internal/gitdelta"
	"github.com/amberpixels/winkle/internal/gittest"
	"github.com/amberpixels/winkle/internal/hookio"
	"github.com/amberpixels/winkle/internal/state"
)

const weekly = "timezone: UTC\nwork: {days: Mon-Fri, hours: \"09:00-17:00\"}\n"

// monday is 2026-12-07, a Monday, at hh:mm UTC.
func monday(hh, mm int) time.Time {
	return time.Date(2026, 12, 7, hh, mm, 0, 0, time.UTC)
}

type world struct {
	t      *testing.T
	repo   *gittest.Repo
	env    Env
	stderr *strings.Builder
}

// newWorld builds an Env over temp dirs, a real repo with one commit, the weekly schedule, and a
// Config that turns the Schedule on, as most scenarios here exercise it.
func newWorld(t *testing.T) *world {
	t.Helper()
	repo := gittest.New(t)
	repo.Commit("init")
	root := t.TempDir()
	stderr := &strings.Builder{}
	w := &world{t: t, repo: repo, stderr: stderr, env: Env{
		StateDir:  filepath.Join(root, "state"),
		ConfigDir: filepath.Join(root, "config"),
		Git:       gitdelta.ExecRunner{},
		Stderr:    stderr,
	}}
	w.schedule(weekly)
	w.config("schedule: true\n")
	return w
}

func (w *world) config(body string) {
	w.t.Helper()
	w.writeConfig("config.yaml", body)
}

func (w *world) schedule(body string) {
	w.t.Helper()
	w.writeConfig("schedule.yaml", body)
}

func (w *world) writeConfig(name, body string) {
	w.t.Helper()
	if err := os.MkdirAll(w.env.ConfigDir, 0o700); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.env.ConfigDir, name), []byte(body), 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) news(session string, at time.Time) string {
	w.t.Helper()
	w.env.Now = at
	return News(hookio.Input{SessionID: session, Cwd: w.repo.Dir}, w.env)
}

func TestNewsPrintsOnceThenResetPrintsAgain(t *testing.T) {
	w := newWorld(t)
	first := w.news("s1", monday(12, 0))
	for _, want := range []string{
		"Environment update:\n",
		"Git snapshot at prompt time (local, not fetched):\n## main\nLast commits:\n",
		"[ours ] init\n",
		"Time: Mon 2026-12-07 12:00 UTC, work hours\n",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("first Look misses %q:\n%s", want, first)
		}
	}
	if second := w.news("s1", monday(12, 0)); second != "" {
		t.Fatalf("second Look printed:\n%s", second)
	}
	Reset(hookio.Input{SessionID: "s1"}, w.env)
	if third := w.news("s1", monday(12, 0)); third != first {
		t.Fatalf("after Reset\n got: %s\nwant: %s", third, first)
	}
	if w.stderr.Len() != 0 {
		t.Fatalf("stderr: %s", w.stderr)
	}
}

func TestNoSessionPrintsEveryTime(t *testing.T) {
	w := newWorld(t)
	a, b := w.news("", monday(12, 0)), w.news("", monday(12, 0))
	if a == "" || a != b {
		t.Fatalf("want the same Full update twice, got %q and %q", a, b)
	}
}

func TestBrokenScheduleKeepsGit(t *testing.T) {
	w := newWorld(t)
	w.schedule("work: [")
	out := w.news("s1", monday(12, 0))
	if !strings.Contains(out, "Git snapshot") || strings.Contains(out, "Time:") {
		t.Fatalf("want the Git part alone, got:\n%s", out)
	}
	if !strings.Contains(w.stderr.String(), "schedule") {
		t.Fatalf("stderr should name the schedule error: %q", w.stderr)
	}
}

// Looks made while the schedule is broken still count, so fixing it reports no Gap that never happened.
func TestBrokenScheduleStillAdvancesLastLook(t *testing.T) {
	w := newWorld(t)
	w.news("s1", monday(10, 0))
	w.schedule("wrok: {}")
	for m := 10; m <= 120; m += 10 {
		w.news("s1", monday(10, 0).Add(time.Duration(m)*time.Minute))
	}
	w.schedule(weekly)
	if out := w.news("s1", monday(12, 5)); strings.Contains(out, "since your last message") {
		t.Fatalf("a 5-minute pause reported a Gap:\n%s", out)
	}
}

// failingStatus makes `git status` fail the way a timeout or a missing git does.
type failingStatus struct{}

func (failingStatus) Run(string, ...string) (string, error) {
	return "", errors.New("signal: killed")
}

func TestGitFailureIsLogged(t *testing.T) {
	w := newWorld(t)
	w.env.Git = failingStatus{}
	w.news("s1", monday(12, 0))
	if !strings.Contains(w.stderr.String(), "git:") {
		t.Fatalf("a failing git status left no trace on stderr: %q", w.stderr)
	}
}

// Prune compares real file times, so a test clock in the future never deletes live Session files.
func TestResetIgnoresTheTestClockForPrune(t *testing.T) {
	w := newWorld(t)
	store := state.Store{Dir: w.env.StateDir}
	if err := store.Save("other", map[string]string{}); err != nil {
		t.Fatal(err)
	}
	w.env.Now = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	Reset(hookio.Input{SessionID: "me"}, w.env)
	if _, err := os.Stat(filepath.Join(w.env.StateDir, "other.json")); err != nil {
		t.Fatalf("a live Session file was pruned: %v", err)
	}
}

// With no config.yaml, schedule.yaml is never read: the Time part is the date, time and zone only.
func TestDefaultConfigIgnoresTheSchedule(t *testing.T) {
	w := newWorld(t)
	if err := os.Remove(filepath.Join(w.env.ConfigDir, "config.yaml")); err != nil {
		t.Fatal(err)
	}
	now := monday(12, 0)
	out := w.news("s1", now)
	want := "Time: " + now.In(time.Local).Format("Mon 2006-01-02 15:04 MST") + "\n"
	if !strings.Contains(out, "Git snapshot") || !strings.HasSuffix(out, want) {
		t.Fatalf("want the Git part and a plain Time line %q, got:\n%s", want, out)
	}
	if strings.Contains(out, "work hours") {
		t.Fatalf("a Period printed with the Schedule off:\n%s", out)
	}
}

func TestConfigTurnsPartsOff(t *testing.T) {
	t.Run("git off", func(t *testing.T) {
		w := newWorld(t)
		w.config("git: false\n")
		if out := w.news("s1", monday(12, 0)); strings.Contains(out, "Git") || !strings.Contains(out, "Time:") {
			t.Fatalf("want the Time part alone, got:\n%s", out)
		}
	})
	t.Run("time off", func(t *testing.T) {
		w := newWorld(t)
		w.config("time: false\nschedule: true\n")
		if out := w.news("s1", monday(12, 0)); strings.Contains(out, "Time:") || !strings.Contains(out, "Git") {
			t.Fatalf("want the Git part alone, got:\n%s", out)
		}
	})
	t.Run("both off prints nothing", func(t *testing.T) {
		w := newWorld(t)
		w.config("git: false\ntime: false\n")
		if out := w.news("s1", monday(12, 0)); out != "" {
			t.Fatalf("want nothing, got:\n%s", out)
		}
	})
	t.Run("a broken config falls back to the defaults", func(t *testing.T) {
		w := newWorld(t)
		w.config("shedule: true\n")
		out := w.news("s1", monday(12, 0))
		if !strings.Contains(out, "Git") || strings.Contains(out, "work hours") {
			t.Fatalf("want the defaults (git, plain time), got:\n%s", out)
		}
		if !strings.Contains(w.stderr.String(), "shedule") {
			t.Fatalf("stderr should name the bad key: %q", w.stderr)
		}
	})
}
