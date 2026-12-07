// Package state keeps one JSON file per Claude Code session, so a hook can print only what changed.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Store holds the Session files under Dir, one `<session id>.json` each.
type Store struct {
	Dir string
}

// Load decodes the session's file into v. A missing file leaves v as it is and is not an error.
func (s Store) Load(sessionID string, v any) error {
	data, err := os.ReadFile(s.path(sessionID))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read state: %w", err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("decode state %s: %w", s.path(sessionID), err)
	}
	return nil
}

// Save writes v to the session's file through a temp file and a rename,
// so two prompts in quick succession never leave a torn file.
func (s Store) Save(sessionID string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode state: %w", err)
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	tmp, err := os.CreateTemp(s.Dir, sessionID+".*.tmp")
	if err != nil {
		return fmt.Errorf("create temp state: %w", err)
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("write temp state: %w", errors.Join(werr, cerr))
	}
	if err := os.Rename(tmp.Name(), s.path(sessionID)); err != nil {
		_ = os.Remove(tmp.Name())
		return fmt.Errorf("replace state: %w", err)
	}
	return nil
}

// Drop removes the Session file, so the next Look prints a Full update.
func (s Store) Drop(sessionID string) error {
	err := os.Remove(s.path(sessionID))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("drop state: %w", err)
	}
	return nil
}

// Prune removes the files of sessions untouched for longer than maxAge, temp files included.
func (s Store) Prune(now time.Time, maxAge time.Duration) error {
	entries, err := os.ReadDir(s.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("list state dir: %w", err)
	}
	var errs []error
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || (!strings.HasSuffix(name, ".json") && !strings.HasSuffix(name, ".tmp")) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) > maxAge {
			if err := os.Remove(filepath.Join(s.Dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

func (s Store) path(sessionID string) string {
	return filepath.Join(s.Dir, sessionID+".json")
}
