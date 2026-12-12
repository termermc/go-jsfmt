package diff

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

func TestUnified(t *testing.T) {
	old := "a\nb\nc\nd\ne\nf\ng\nh\ni\nj\nk\nl\nm\nn\n"
	new := "a\nB\nc\nd\ne\nf\ng\nh\ni\nj\nk\nl\nM\nn\nadded\n"
	want := `diff x.orig x
--- x.orig
+++ x
@@ -1,5 +1,5 @@
 a
-b
+B
 c
 d
 e
@@ -10,5 +10,6 @@
 j
 k
 l
-m
+M
 n
+added
`
	if got := string(Unified("x.orig", "x", []byte(old), []byte(new))); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if got := Unified("a", "b", []byte(old), []byte(old)); got != nil {
		t.Errorf("equal texts: %q", got)
	}
}

func TestUnifiedEdges(t *testing.T) {
	for _, tt := range []struct{ old, new, want string }{
		{"", "a\n", "@@ -0,0 +1,1 @@\n+a\n"},
		{"a\n", "", "@@ -1,1 +0,0 @@\n-a\n"},
		{"a", "a\n", "@@ -1,1 +1,1 @@\n-a\n\\ No newline at end of file\n+a\n"},
		{"a\nb\n", "b\na\n", "@@ -1,2 +1,2 @@\n-a\n b\n+a\n"},
	} {
		got := string(Unified("o", "n", []byte(tt.old), []byte(tt.new)))
		got = got[strings.Index(got, "@@"):]
		if got != tt.want {
			t.Errorf("%q to %q:\n got %q\nwant %q", tt.old, tt.new, got, tt.want)
		}
	}
}

// TestUnifiedApplies checks that the diff of random edits turns the old text into the new one.
func TestUnifiedApplies(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for n := range 2000 {
		var old []string
		for range r.IntN(40) {
			old = append(old, strconv.Itoa(r.IntN(8))+"\n")
		}
		new := append([]string(nil), old...)
		for range r.IntN(6) {
			switch i := r.IntN(len(new) + 1); r.IntN(3) {
			case 0:
				new = append(new[:i], append([]string{"new" + strconv.Itoa(r.IntN(4)) + "\n"}, new[i:]...)...)
			case 1:
				if i < len(new) {
					new = append(new[:i], new[i+1:]...)
				}
			case 2:
				if i < len(new) {
					new[i] = "changed\n"
				}
			}
		}
		o, w := strings.Join(old, ""), strings.Join(new, "")
		d := string(Unified("o", "n", []byte(o), []byte(w)))
		if got, err := apply(o, d); err != nil || got != w {
			t.Fatalf("case %d: %q to %q: diff\n%s\napplied: %q, %v", n, o, w, d, got, err)
		}
	}
}

// apply applies a unified diff to old, checking the hunks' context and counts.
func apply(old, d string) (string, error) {
	if d == "" {
		return old, nil
	}
	x := lines([]byte(old))
	var out []string
	i := 0
	ls := strings.SplitAfter(d, "\n")
	for k := 3; k < len(ls) && ls[k] != ""; {
		var sx, nx, sy, ny int
		if _, err := fmt.Sscanf(ls[k], "@@ -%d,%d +%d,%d @@\n", &sx, &nx, &sy, &ny); err != nil {
			return "", fmt.Errorf("line %q: %v", ls[k], err)
		}
		k++
		if nx > 0 {
			sx--
		}
		out = append(out, x[i:sx]...)
		i = sx
		cx, cy := 0, 0
		for k < len(ls) && ls[k] != "" && ls[k][0] != '@' {
			l := ls[k][1:]
			switch ls[k][0] {
			case ' ', '-':
				if i >= len(x) || x[i] != l {
					return "", fmt.Errorf("line %d is %q, not %q", i, x[i:], l)
				}
				i++
				cx++
				if ls[k][0] == ' ' {
					out = append(out, l)
					cy++
				}
			case '+':
				out = append(out, l)
				cy++
			}
			k++
		}
		if cx != nx || cy != ny {
			return "", fmt.Errorf("counts %d,%d, header %d,%d", cx, cy, nx, ny)
		}
	}
	return strings.Join(append(out, x[i:]...), ""), nil
}
