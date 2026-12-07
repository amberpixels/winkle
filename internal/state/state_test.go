package state

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type sample struct {
	N int `json:"n"`
}

func TestRoundTripDropPrune(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "state")}

	var v sample
	if err := s.Load("sess", &v); err != nil || v.N != 0 {
		t.Fatalf("missing file: %v, %+v", err, v)
	}
	if err := s.Save("sess", sample{N: 7}); err != nil {
		t.Fatal(err)
	}
	if err := s.Load("sess", &v); err != nil || v.N != 7 {
		t.Fatalf("round trip: %v, %+v", err, v)
	}

	if err := s.Drop("sess"); err != nil {
		t.Fatal(err)
	}
	if err := s.Drop("sess"); err != nil {
		t.Fatalf("second drop: %v", err)
	}
	v = sample{}
	if err := s.Load("sess", &v); err != nil || v.N != 0 {
		t.Fatalf("after drop: %v, %+v", err, v)
	}

	now := time.Now()
	for _, id := range []string{"old", "fresh"} {
		if err := s.Save(id, sample{}); err != nil {
			t.Fatal(err)
		}
	}
	old := now.Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(s.Dir, "old.json"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := s.Prune(now, 7*24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "old.json")); !os.IsNotExist(err) {
		t.Errorf("old session not pruned: %v", err)
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "fresh.json")); err != nil {
		t.Errorf("fresh session pruned: %v", err)
	}
}

func TestPruneMissingDir(t *testing.T) {
	if err := (Store{Dir: filepath.Join(t.TempDir(), "none")}).Prune(time.Now(), time.Hour); err != nil {
		t.Fatal(err)
	}
}

func TestCorruptFile(t *testing.T) {
	s := Store{Dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(s.Dir, "bad.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var v sample
	if err := s.Load("bad", &v); err == nil {
		t.Fatal("want an error for a corrupt file")
	}
}
