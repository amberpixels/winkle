// Package app runs winkle's two commands over the Git part, the Time part and the Session files.
// Glossary: docs/glossary.md.
package app

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/amberpixels/winkle/internal/config"
	"github.com/amberpixels/winkle/internal/gitdelta"
	"github.com/amberpixels/winkle/internal/hookio"
	"github.com/amberpixels/winkle/internal/schedule"
	"github.com/amberpixels/winkle/internal/state"
	"github.com/amberpixels/winkle/internal/timeline"
)

// StateMaxAge is how long a Session file outlives its last Look before Prune deletes it.
const StateMaxAge = 7 * 24 * time.Hour

// Env is everything the hook reads from outside the payload.
type Env struct {
	Now       time.Time
	StateDir  string // ~/.claude/winkle/state
	ConfigDir string // ~/.config/winkle
	Git       gitdelta.Runner
	Stderr    io.Writer
}

// session is one Session file.
type session struct {
	Time timeline.State               `json:"time"`
	Git  map[string]gitdelta.Snapshot `json:"git,omitempty"`
}

// News runs a Look: it returns the Update, or "" when nothing changed since the Session's last Look.
// Without a usable session id it keeps no state, so every Look prints a Full update.
func News(in hookio.Input, env Env) string {
	store := state.Store{Dir: env.StateDir}
	persist := hookio.ValidSessionID(in.SessionID)

	var sess session
	if persist {
		if err := store.Load(in.SessionID, &sess); err != nil {
			env.logf("%v; starting fresh", err)
			sess = session{}
		}
	}
	if sess.Git == nil {
		sess.Git = map[string]gitdelta.Snapshot{}
	}

	cfg, err := config.Load(env.ConfigDir)
	if err != nil {
		env.logf("%v; using the defaults", err)
	}

	// Each part runs on its own, so a failure in one never suppresses the other.
	var gitLines, timeLines []string
	if cfg.Git {
		gitLines = guard(env, "git", func() []string { return gitPart(in.Cwd, env, sess.Git) })
	}
	if cfg.Time {
		timeLines = guard(env, "time", func() []string { return timePart(env, cfg.Schedule, &sess.Time) })
	}

	if persist {
		if err := store.Save(in.SessionID, sess); err != nil {
			env.logf("%v", err)
		}
	}

	parts := slices.Concat(gitLines, timeLines)
	if len(parts) == 0 {
		return ""
	}
	return "Environment update:\n" + strings.Join(parts, "\n") + "\n"
}

// Reset forgets what the Session was shown, so its next Look prints a Full update, then Prunes.
// The hook runs it when a session starts, resumes, clears or compacts, because the earlier prints
// may have been summarized away.
func Reset(in hookio.Input, env Env) {
	store := state.Store{Dir: env.StateDir}
	if hookio.ValidSessionID(in.SessionID) {
		if err := store.Drop(in.SessionID); err != nil {
			env.logf("%v", err)
		}
	}
	// Prune compares real file times, so it takes the real clock, never a test clock in env.Now.
	if err := store.Prune(time.Now(), StateMaxAge); err != nil {
		env.logf("%v", err)
	}
}

func gitPart(cwd string, env Env, snaps map[string]gitdelta.Snapshot) []string {
	if cwd == "" {
		return nil
	}
	repo := &gitdelta.Repo{Run: env.Git, Dir: cwd}
	key, cur, err := repo.Read()
	if errors.Is(err, gitdelta.ErrNotRepo) {
		return nil
	}
	if err != nil {
		env.logf("git: %v", err)
		return nil
	}
	var prev *gitdelta.Snapshot
	if p, ok := snaps[key]; ok {
		prev = &p
	}
	lines, err := repo.Delta(prev, cur)
	if err != nil {
		env.logf("git: %v", err)
		return nil
	}
	snaps[key] = cur
	return lines
}

// timePart builds the Time part. With useSchedule off it never reads schedule.yaml, so the line
// carries the date, time, zone and Gaps only, in the system zone.
func timePart(env Env, useSchedule bool, st *timeline.State) []string {
	var sched *schedule.Schedule
	var err error
	if useSchedule {
		sched, err = schedule.Load(env.ConfigDir, env.Now)
	}
	switch {
	case !useSchedule:
	case errors.Is(err, schedule.ErrNoSchedule):
		sched = nil
	case err != nil:
		// A broken Schedule would state a wrong Period, so the Time part stays silent. The Look
		// still counts, or fixing the file would report a Gap that never happened.
		env.logf("schedule: %v", err)
		st.LastLook = env.Now
		return nil
	}
	line, next := timeline.Line(env.Now, *st, sched)
	*st = next
	if line == "" {
		return nil
	}
	return []string{line}
}

// guard runs one part and turns a panic into a logged error, so the other part still prints.
func guard(env Env, name string, part func() []string) []string {
	var lines []string
	func() {
		defer func() {
			if r := recover(); r != nil {
				env.logf("%s part: panic: %v", name, r)
				lines = nil
			}
		}()
		lines = part()
	}()
	return lines
}

func (env Env) logf(format string, args ...any) {
	if env.Stderr != nil {
		fmt.Fprintf(env.Stderr, "winkle: "+format+"\n", args...)
	}
}

// DefaultEnv builds the Env from the user's home and XDG_CONFIG_HOME.
func DefaultEnv(home, xdgConfig string, now time.Time, stderr io.Writer) Env {
	configDir := filepath.Join(home, ".config", "winkle")
	if xdgConfig != "" {
		configDir = filepath.Join(xdgConfig, "winkle")
	}
	return Env{
		Now:       now,
		StateDir:  filepath.Join(home, ".claude", "winkle", "state"),
		ConfigDir: configDir,
		Git:       gitdelta.ExecRunner{},
		Stderr:    stderr,
	}
}
