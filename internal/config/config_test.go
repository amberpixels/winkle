package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		want Config
	}{
		{"empty file is the defaults", "", Default()},
		{"schedule on", "schedule: true\n", Config{Git: true, Time: true, Schedule: true}},
		{"git off keeps time", "git: false\n", Config{Git: false, Time: true}},
		{"everything off", "git: false\ntime: false\nschedule: false\n", Config{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse([]byte(tt.yaml))
			if err != nil || got != tt.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestDefaultLeavesScheduleOff(t *testing.T) {
	if d := Default(); !d.Git || !d.Time || d.Schedule {
		t.Fatalf("Default() = %+v, want git and time on, schedule off", d)
	}
}

func TestLoad(t *testing.T) {
	t.Run("missing file is the defaults", func(t *testing.T) {
		cfg, err := Load(t.TempDir())
		if err != nil || cfg != Default() {
			t.Fatalf("got %+v, %v", cfg, err)
		}
	})
	t.Run("a typo is an error and keeps the defaults", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, File), []byte("shedule: true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(dir)
		if err == nil || !strings.Contains(err.Error(), "shedule") || cfg != Default() {
			t.Fatalf("got %+v, %v; want the defaults and an error naming the key", cfg, err)
		}
	})
}

// The shipped example must parse, and must leave the defaults as they are.
func TestExampleIsTheDefaults(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "config.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := Parse(data)
	if err != nil || cfg != Default() {
		t.Fatalf("config.example.yaml: %+v, %v; want the defaults", cfg, err)
	}
}

func TestKeysMatchTheStruct(t *testing.T) {
	if got := strings.Join(Keys(), ","); got != "git,time,schedule" {
		t.Fatalf("Keys() = %s", got)
	}
}

func TestGetSet(t *testing.T) {
	cfg := Default()
	if err := cfg.Set("schedule", true); err != nil {
		t.Fatal(err)
	}
	if v, err := cfg.Get("schedule"); err != nil || !v {
		t.Fatalf("Get(schedule) = %v, %v", v, err)
	}
	if _, err := cfg.Get(
		"shedule",
	); !errors.Is(err, ErrUnknownKey) ||
		!strings.Contains(err.Error(), "git, time, schedule") {
		t.Fatalf("unknown key: %v", err)
	}
}

func TestLoadWithSources(t *testing.T) {
	dir := t.TempDir()
	cfg, path, set, err := LoadWithSources(dir)
	if err != nil || cfg != Default() || len(set) != 0 || path != filepath.Join(dir, File) {
		t.Fatalf("missing file: %+v %q %v %v", cfg, path, set, err)
	}
	writeFile(t, dir, "schedule: true\n")
	cfg, _, set, err = LoadWithSources(dir)
	if err != nil || !cfg.Schedule || !set["schedule"] || set["git"] {
		t.Fatalf("file keys: %+v %v %v", cfg, set, err)
	}
	writeFile(t, dir, "shedule: true\n")
	if _, _, _, err := LoadWithSources(dir); err == nil {
		t.Fatal("a broken file must be an error here, not the defaults")
	}
}

func TestSetValue(t *testing.T) {
	t.Run("creates the file and its dir", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "winkle")
		if err := SetValue(dir, "schedule", "true"); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, dir); got != "schedule: true\n" {
			t.Fatalf("file = %q", got)
		}
	})
	t.Run("replaces a present key and appends an absent one", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "git: true # keep me\n")
		if err := SetValue(dir, "git", "false"); err != nil {
			t.Fatal(err)
		}
		if err := SetValue(dir, "schedule", "true"); err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, dir); got != "git: false # keep me\nschedule: true\n" {
			t.Fatalf("file = %q", got)
		}
	})
	t.Run("a flow-style file stays valid", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "{git: false}\n")
		if err := SetValue(dir, "time", "false"); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(dir)
		if err != nil || cfg.Git || cfg.Time {
			t.Fatalf("after set: %+v, %v (file %q)", cfg, err, readFile(t, dir))
		}
	})
	t.Run("a comments-only file keeps its comments", func(t *testing.T) {
		dir := t.TempDir()
		writeFile(t, dir, "# my winkle config\n")
		if err := SetValue(dir, "git", "false"); err != nil {
			t.Fatal(err)
		}
		if got := readFile(
			t,
			dir,
		); !strings.Contains(got, "# my winkle config") ||
			!strings.Contains(got, "git: false") {
			t.Fatalf("file = %q", got)
		}
	})
	t.Run("the example keeps every comment and changes one value", func(t *testing.T) {
		example, err := os.ReadFile(filepath.Join("..", "..", "config.example.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		writeFile(t, dir, string(example))
		if err := SetValue(dir, "schedule", "true"); err != nil {
			t.Fatal(err)
		}
		got := readFile(t, dir)
		for line := range strings.SplitSeq(string(example), "\n") {
			if strings.HasPrefix(line, "#") && !strings.Contains(got, line) {
				t.Errorf("lost comment %q", line)
			}
		}
		cfg, err := Load(dir)
		if err != nil || cfg != (Config{Git: true, Time: true, Schedule: true}) {
			t.Fatalf("after set: %+v, %v", cfg, err)
		}
	})
	t.Run("rejects bad input and writes nothing", func(t *testing.T) {
		dir := t.TempDir()
		if err := SetValue(dir, "schedule", "maybe"); err == nil || !strings.Contains(err.Error(), "true or false") {
			t.Fatalf("bad value: %v", err)
		}
		if err := SetValue(dir, "shedule", "true"); !errors.Is(err, ErrUnknownKey) {
			t.Fatalf("bad key: %v", err)
		}
		if _, err := os.Stat(filepath.Join(dir, File)); !os.IsNotExist(err) {
			t.Fatalf("a rejected set wrote the file: %v", err)
		}
	})
}

func writeFile(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, File), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, File))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
