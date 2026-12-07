// Package config reads winkle's Config: which parts of the Update are on.
// The defaults are the parts that need no personal data, git and plain time. The Schedule is
// opt-in, because it describes the user's week.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"go.yaml.in/yaml/v3"
)

// File is the Config's name in winkle's config dir.
const File = "config.yaml"

// Config says which parts of the Update are on.
type Config struct {
	// Git turns on the Git part.
	Git bool `yaml:"git"`
	// Time turns on the Time part: the date, time and zone on the first Look, and Gaps.
	Time bool `yaml:"time"`
	// Schedule reads schedule.yaml into the Time part: Periods, Day tags, Departures, the Blocks a
	// Gap spanned, Vacations, and the Schedule's timezone. It does nothing while Time is off.
	Schedule bool `yaml:"schedule"`
}

// Default is the Config without a file: git and plain time, no Schedule.
func Default() Config {
	return Config{Git: true, Time: true}
}

// Parse reads a Config from YAML over the defaults, so a key left out keeps its default.
// An unknown key is an error, so a typo never passes silently.
func Parse(data []byte) (Config, error) {
	cfg := Default()
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return Default(), fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}

// Load reads dir/config.yaml. A missing file gives the defaults and no error. A broken file
// gives the defaults and the error, so a typo never turns a part on.
func Load(dir string) (Config, error) {
	path := filepath.Join(dir, File)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Default(), fmt.Errorf("read config: %w", err)
	}
	cfg, err := Parse(data)
	if err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}
