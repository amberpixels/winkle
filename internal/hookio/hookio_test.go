package hookio

import (
	"strings"
	"testing"
)

func TestRead(t *testing.T) {
	in, err := Read(
		strings.NewReader(`{"session_id":"abc","cwd":"/tmp","hook_event_name":"UserPromptSubmit","prompt":"hi"}`),
	)
	if err != nil || in.SessionID != "abc" || in.Cwd != "/tmp" {
		t.Fatalf("got %+v, %v", in, err)
	}
	if in, err := Read(strings.NewReader("")); err != nil || in != (Input{}) {
		t.Fatalf("empty stdin: %+v, %v", in, err)
	}
	if _, err := Read(strings.NewReader("{")); err == nil {
		t.Fatal("want an error for bad JSON")
	}
}

func TestValidSessionID(t *testing.T) {
	for id, want := range map[string]bool{
		"9848e740-46cd-4c7f-bcfd-7cff7c28f2c7": true,
		"":                                     false,
		"..":                                   false,
		"../etc":                               false,
		"a/b":                                  false,
		strings.Repeat("a", 200):               false,
	} {
		if got := ValidSessionID(id); got != want {
			t.Errorf("ValidSessionID(%q) = %v, want %v", id, got, want)
		}
	}
}
