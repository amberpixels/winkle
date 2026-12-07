// Package hookio decodes the JSON payload Claude Code sends a command hook on stdin.
package hookio

import (
	"encoding/json"
	"fmt"
	"io"
)

// Input is the part of the hook payload winkle reads.
// The verb (news or reset) already says which event called winkle, so the event fields are not read.
type Input struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
}

// Read decodes the payload. An empty stdin gives a zero Input, so a hand-run binary still works.
func Read(r io.Reader) (Input, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return Input{}, fmt.Errorf("read hook input: %w", err)
	}
	var in Input
	if len(data) == 0 {
		return in, nil
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return Input{}, fmt.Errorf("decode hook input: %w", err)
	}
	return in, nil
}

// ValidSessionID reports whether id is safe to use as a file name.
// The id names the Session file, so anything that could escape the state directory is refused.
func ValidSessionID(id string) bool {
	if id == "" || id == "." || id == ".." || len(id) > 128 {
		return false
	}
	for _, r := range id {
		ok := r == '-' || r == '_' || r == '.' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !ok {
			return false
		}
	}
	return true
}
