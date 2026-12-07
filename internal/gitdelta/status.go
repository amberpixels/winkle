// Package gitdelta reports what changed in a git repo since the last Look:
// new commits, a moved HEAD, and working tree or ahead/behind changes.
package gitdelta

import (
	"fmt"
	"strings"
)

// maxStatusLines caps the status block, header included, so a large dirty tree stays readable.
const maxStatusLines = 12

// Status is what one `git status --porcelain=v2 --branch` says.
type Status struct {
	Head     string // full sha; empty before the first commit
	Branch   string // empty when detached
	Upstream string
	Ahead    int
	Behind   int
	HasAB    bool
	Entries  []string // short-format lines: "XY path", "?? path", "R  old -> new"
}

// ParseStatus reads porcelain v2 output with branch headers.
func ParseStatus(out string) Status {
	var st Status
	for line := range strings.SplitSeq(out, "\n") {
		if line == "" {
			continue
		}
		switch {
		case strings.HasPrefix(line, "# branch.oid "):
			if oid := strings.TrimPrefix(line, "# branch.oid "); oid != "(initial)" {
				st.Head = oid
			}
		case strings.HasPrefix(line, "# branch.head "):
			if head := strings.TrimPrefix(line, "# branch.head "); head != "(detached)" {
				st.Branch = head
			}
		case strings.HasPrefix(line, "# branch.upstream "):
			st.Upstream = strings.TrimPrefix(line, "# branch.upstream ")
		case strings.HasPrefix(line, "# branch.ab "):
			ab := strings.TrimPrefix(line, "# branch.ab ")
			if _, err := fmt.Sscanf(ab, "+%d -%d", &st.Ahead, &st.Behind); err == nil {
				st.HasAB = true
			}
		case strings.HasPrefix(line, "# "):
			// Other headers, such as branch.stash, change nothing Claude acts on.
		default:
			if e, ok := parseEntry(line); ok {
				st.Entries = append(st.Entries, e)
			}
		}
	}
	return st
}

// parseEntry turns one v2 entry line into the short-format line `git status -s` would print.
func parseEntry(line string) (string, bool) {
	switch line[0] {
	case '?':
		return "?? " + strings.TrimPrefix(line, "? "), true
	case '1':
		// 1 XY sub mH mI mW hH hI path
		f := strings.SplitN(line, " ", 9)
		if len(f) < 9 {
			return "", false
		}
		return submodule(xy(f[1]), f[2]) + " " + f[8], true
	case '2':
		// 2 XY sub mH mI mW hH hI Xscore path<TAB>origPath
		f := strings.SplitN(line, " ", 10)
		if len(f) < 10 {
			return "", false
		}
		path, orig, _ := strings.Cut(f[9], "\t")
		return xy(f[1]) + " " + orig + " -> " + path, true
	case 'u':
		// u XY sub m1 m2 m3 mW h1 h2 h3 path
		f := strings.SplitN(line, " ", 11)
		if len(f) < 11 {
			return "", false
		}
		return xy(f[1]) + " " + f[10], true
	}
	return "", false
}

func xy(code string) string {
	return strings.ReplaceAll(code, ".", " ")
}

// submodule refines a submodule's working-tree code the way `git status -s` does: `M` for a new
// commit, `m` for modified content, `?` for untracked content only. sub is the entry's
// `S<c><m><u>` field, or `N...` for anything that is not a submodule.
func submodule(code, sub string) string {
	if len(sub) != 4 || sub[0] != 'S' || len(code) != 2 || code[1] != 'M' || sub[1] == 'C' {
		return code
	}
	switch {
	case sub[2] == 'M':
		return code[:1] + "m"
	case sub[3] == 'U':
		return code[:1] + "?"
	}
	return code
}

// Header is the `## ...` line of `git status -sb`.
func (st Status) Header() string {
	var b strings.Builder
	b.WriteString("## ")
	switch {
	case st.Branch == "":
		b.WriteString("HEAD (no branch)")
	case st.Head == "":
		b.WriteString("No commits yet on " + st.Branch)
	default:
		b.WriteString(st.Branch)
	}
	if st.Branch != "" && st.Upstream != "" {
		b.WriteString("..." + st.Upstream)
		var ab []string
		if st.Ahead > 0 {
			ab = append(ab, fmt.Sprintf("ahead %d", st.Ahead))
		}
		if st.Behind > 0 {
			ab = append(ab, fmt.Sprintf("behind %d", st.Behind))
		}
		switch {
		case len(ab) > 0:
			b.WriteString(" [" + strings.Join(ab, ", ") + "]")
		case !st.HasAB:
			b.WriteString(" [gone]")
		}
	}
	return b.String()
}

// Lines is the status block: the header, then the entries, at most maxStatusLines in all.
// A cut block ends with "... and N more", so it tells Claude it is cut, and an entry added or
// removed past the cap still changes the block.
func (st Status) Lines() []string {
	lines := append([]string{st.Header()}, st.Entries...)
	if len(lines) <= maxStatusLines {
		return lines
	}
	kept := maxStatusLines - 2 // the header and the "more" line take two
	lines = append(lines[:1+kept:1+kept], fmt.Sprintf("... and %d more", len(st.Entries)-kept))
	return lines
}
