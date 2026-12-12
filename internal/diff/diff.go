// Package diff writes the differences between two texts as a unified diff.
//
// Lines are matched with an anchored diff, the approach of the diff of gofmt -d and of patience
// diff: lines that occur once in each text are anchors, the longest run of anchors in the same
// order in both texts is kept, and the matching lines around each kept anchor are extended.
// Small gaps between anchors are then diffed exactly, so that repeated lines such as blank ones
// still match. The result is not always the shortest diff, but its cost is bounded on any input.
package diff

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
)

// context is the number of unchanged lines shown around a change.
const context = 3

// Unified returns the differences between old and new as a unified diff, with oldName and
// newName in its header, or nil if they are equal.
func Unified(oldName, newName string, old, new []byte) []byte {
	if bytes.Equal(old, new) {
		return nil
	}
	x, y := lines(old), lines(new)
	edits := script(x, y)

	var out bytes.Buffer
	fmt.Fprintf(&out, "diff %s %s\n--- %s\n+++ %s\n", oldName, newName, oldName, newName)

	// Each hunk covers a run of changes whose gaps are at most 2*context unchanged lines, with
	// context unchanged lines around it.
	for i := 0; i < len(edits); {
		if edits[i].kind == ' ' {
			i++
			continue
		}
		start := max(i-context, 0)
		end := i
		for {
			for end < len(edits) && edits[end].kind != ' ' {
				end++
			}
			gap := end
			for gap < len(edits) && edits[gap].kind == ' ' {
				gap++
			}
			if gap == len(edits) || gap-end > 2*context {
				end = min(end+context, len(edits))
				break
			}
			end = gap
		}
		writeHunk(&out, edits[start:end])
		i = end
	}
	return out.Bytes()
}

// An edit is one line of a diff: kind is ' ' for a line in both texts, '-' for a line only in
// the old one and '+' for a line only in the new one. x and y are the line's index in the old
// and new texts, or of the next line there for a line not in that text.
type edit struct {
	kind byte
	line string
	x, y int
}

func writeHunk(out *bytes.Buffer, edits []edit) {
	var nx, ny int
	for _, e := range edits {
		if e.kind != '+' {
			nx++
		}
		if e.kind != '-' {
			ny++
		}
	}
	// Line numbers count from 1; a hunk with no lines of a text gives the line before it.
	sx, sy := edits[0].x, edits[0].y
	if nx > 0 {
		sx++
	}
	if ny > 0 {
		sy++
	}
	fmt.Fprintf(out, "@@ -%d,%d +%d,%d @@\n", sx, nx, sy, ny)
	for _, e := range edits {
		out.WriteByte(e.kind)
		out.WriteString(e.line)
		if !strings.HasSuffix(e.line, "\n") {
			out.WriteString("\n\\ No newline at end of file\n")
		}
	}
}

// lines splits text into lines, each with its line ending; the last may have none.
func lines(text []byte) []string {
	var ls []string
	for len(text) > 0 {
		i := bytes.IndexByte(text, '\n') + 1
		if i == 0 {
			i = len(text)
		}
		ls = append(ls, string(text[:i]))
		text = text[i:]
	}
	return ls
}

// script returns the edits that turn x into y.
func script(x, y []string) []edit {
	var edits []edit
	i, j := 0, 0
	add := func(kind byte, line string) {
		edits = append(edits, edit{kind, line, i, j})
		if kind != '+' {
			i++
		}
		if kind != '-' {
			j++
		}
	}
	// Between anchors, the lines that match at the start and at the end of the gap are kept,
	// and the rest is a change.
	for _, a := range append(anchors(x, y), [2]int{len(x), len(y)}) {
		for i < a[0] && j < a[1] && x[i] == y[j] {
			add(' ', x[i])
		}
		ex, ey := a[0], a[1]
		for ex > i && ey > j && x[ex-1] == y[ey-1] {
			ex--
			ey--
		}
		gx, gy := x[i:ex], y[j:ey]
		for _, k := range gapScript(gx, gy) {
			switch k {
			case ' ':
				add(' ', x[i])
			case '-':
				add('-', x[i])
			case '+':
				add('+', y[j])
			}
		}
		for i < a[0] {
			add(' ', x[i])
		}
		if a[0] < len(x) {
			add(' ', x[i])
		}
	}
	return edits
}

// maxGap is the largest product of the lengths of a gap between anchors that is diffed
// exactly; a larger gap is shown as all of its old lines replaced with all of its new lines.
const maxGap = 1 << 16

// gapScript returns the kinds of the edits that turn x into y, which are short: the longest
// common subsequence of their lines is kept, with deletions before insertions in each change.
func gapScript(x, y []string) []byte {
	var kinds []byte
	if len(x) == 0 || len(y) == 0 || len(x)*len(y) > maxGap {
		kinds = append(kinds, bytes.Repeat([]byte{'-'}, len(x))...)
		return append(kinds, bytes.Repeat([]byte{'+'}, len(y))...)
	}
	// lcs[i][j] is the length of the longest common subsequence of x[i:] and y[j:].
	w := len(y) + 1
	lcs := make([]int, (len(x)+1)*w)
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
			} else {
				lcs[i*w+j] = max(lcs[(i+1)*w+j], lcs[i*w+j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(x) || j < len(y) {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			kinds = append(kinds, ' ')
			i++
			j++
		case j == len(y) || i < len(x) && lcs[(i+1)*w+j] >= lcs[i*w+j+1]:
			kinds = append(kinds, '-')
			i++
		default:
			kinds = append(kinds, '+')
			j++
		}
	}
	return kinds
}

// anchors returns the pairs of indexes of lines that occur once in x and once in y, keeping
// the longest sequence of them that is in the same order in both, in that order.
func anchors(x, y []string) [][2]int {
	type count struct{ nx, ny, ix, iy int }
	counts := map[string]*count{}
	for i, l := range x {
		c := counts[l]
		if c == nil {
			c = &count{}
			counts[l] = c
		}
		c.nx++
		c.ix = i
	}
	for i, l := range y {
		if c := counts[l]; c != nil {
			c.ny++
			c.iy = i
		}
	}
	var pairs [][2]int
	for i, l := range x {
		if c := counts[l]; c.nx == 1 && c.ny == 1 {
			pairs = append(pairs, [2]int{i, c.iy})
		}
	}

	// The longest increasing subsequence of the y indexes, by patience sorting: piles[k] is the
	// pair that ends the best sequence of length k+1 found so far, and prev links each pair to
	// the one before it in its sequence.
	var piles []int
	prev := make([]int, len(pairs))
	for p, pair := range pairs {
		k := sort.Search(len(piles), func(k int) bool { return pairs[piles[k]][1] > pair[1] })
		prev[p] = -1
		if k > 0 {
			prev[p] = piles[k-1]
		}
		if k == len(piles) {
			piles = append(piles, p)
		} else {
			piles[k] = p
		}
	}
	if len(piles) == 0 {
		return nil
	}
	seq := make([][2]int, len(piles))
	for k, p := len(piles)-1, piles[len(piles)-1]; k >= 0; k, p = k-1, prev[p] {
		seq[k] = pairs[p]
	}
	return seq
}
