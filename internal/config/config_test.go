package config

import (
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
