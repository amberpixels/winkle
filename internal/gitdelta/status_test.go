package gitdelta

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestParseStatus(t *testing.T) {
	tests := []struct {
		name string
		out  string
		head string
		want []string
	}{
		{
			name: "tracking branch, ahead and behind, all entry kinds",
			out: strings.Join([]string{
				"# branch.oid 1234567890abcdef1234567890abcdef12345678",
				"# branch.head main",
				"# branch.upstream origin/main",
				"# branch.ab +2 -1",
				"# stash 3",
				"1 .M N... 100644 100644 100644 aaa bbb cmd/main.go",
				"1 A. N... 000000 100644 100644 000 ccc new file.go",
				"2 R. N... 100644 100644 100644 ddd ddd R100 new.go\told.go",
				"u UU N... 100644 100644 100644 100644 e f g conflict.go",
				"? untracked.txt",
			}, "\n"),
			head: "1234567890abcdef1234567890abcdef12345678",
			want: []string{
				"## main...origin/main [ahead 2, behind 1]",
				" M cmd/main.go",
				"A  new file.go",
				"R  old.go -> new.go",
				"UU conflict.go",
				"?? untracked.txt",
			},
		},
		{
			name: "in sync with upstream",
			out:  "# branch.oid abc\n# branch.head main\n# branch.upstream origin/main\n# branch.ab +0 -0\n",
			head: "abc",
			want: []string{"## main...origin/main"},
		},
		{
			name: "upstream gone",
			out:  "# branch.oid abc\n# branch.head feat\n# branch.upstream origin/feat\n",
			head: "abc",
			want: []string{"## feat...origin/feat [gone]"},
		},
		{
			name: "no upstream",
			out:  "# branch.oid abc\n# branch.head feat\n",
			head: "abc",
			want: []string{"## feat"},
		},
		{
			name: "detached",
			out:  "# branch.oid abc\n# branch.head (detached)\n",
			head: "abc",
			want: []string{"## HEAD (no branch)"},
		},
		{
			name: "no commits yet",
			out:  "# branch.oid (initial)\n# branch.head main\n? tasks/\n",
			head: "",
			want: []string{"## No commits yet on main", "?? tasks/"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := ParseStatus(tt.out)
			if st.Head != tt.head {
				t.Errorf("head = %q, want %q", st.Head, tt.head)
			}
			if got := st.Lines(); !slices.Equal(got, tt.want) {
				t.Errorf("lines\n got: %q\nwant: %q", got, tt.want)
			}
		})
	}
}

func untracked(n int) string {
	var b strings.Builder
	b.WriteString("# branch.oid abc\n# branch.head main\n")
	for i := range n {
		fmt.Fprintf(&b, "? f%02d\n", i)
	}
	return b.String()
}

// A cut block says how much it left out, so a change past the cap still changes the block.
func TestStatusLinesCapped(t *testing.T) {
	lines := ParseStatus(untracked(20)).Lines()
	if len(lines) != maxStatusLines {
		t.Fatalf("lines = %d, want %d", len(lines), maxStatusLines)
	}
	if last := lines[len(lines)-1]; last != "... and 10 more" {
		t.Fatalf("last line = %q, want %q", last, "... and 10 more")
	}
	if slices.Equal(ParseStatus(untracked(21)).Lines(), lines) {
		t.Fatal("a 21st entry past the cap left the block unchanged")
	}
	if got := ParseStatus(untracked(11)).Lines(); len(got) != maxStatusLines || got[11] != "?? f10" {
		t.Fatalf("a block that fits is not cut: %q", got)
	}
}

// Submodule entries keep the lowercase codes `git status -s` prints for their content.
func TestSubmoduleEntries(t *testing.T) {
	out := strings.Join([]string{
		"# branch.oid abc",
		"# branch.head main",
		"1 .M SC.. 160000 160000 160000 a b moved",
		"1 .M S.M. 160000 160000 160000 a b edited",
		"1 .M S..U 160000 160000 160000 a b untracked",
	}, "\n")
	want := []string{"## main", " M moved", " m edited", " ? untracked"}
	if got := ParseStatus(out).Lines(); !slices.Equal(got, want) {
		t.Fatalf("lines\n got: %q\nwant: %q", got, want)
	}
}
