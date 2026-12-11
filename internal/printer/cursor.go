package printer

import (
	"bytes"
	"strings"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// The cursor is mapped as Prettier does (src/main/core.js and get-cursor-node.js): find the
// smallest part of the source around it, a node or the space between two nodes; mark where
// that part is printed; and diff its old and new text, with the cursor in the old one, to place
// the cursor in the new one.

// cursorLocation finds the leaf node that contains the cursor, or else the nodes before and
// after it. Nodes are those comments attach to, as they match the nodes of Prettier's syntax
// tree.
func (p *printer) cursorLocation(cursor int) {
	contains := func(n js.INode) bool {
		loc := n.Location()
		return loc.Start <= cursor && cursor <= loc.End
	}
	containing := []js.INode{p.root}
	n := js.INode(p.root)
	for {
		var next js.INode
		for _, c := range p.commentChildren(n) {
			if contains(c) {
				next = c
				break
			}
		}
		if next == nil {
			break
		}
		containing = append(containing, next)
		n = next
	}
	if len(p.commentChildren(n)) == 0 {
		p.cursorNode = n
		return
	}
	beforeEnd, afterStart := -1, len(p.src)+1
	for len(containing) > 0 && (p.beforeCursor == nil || p.afterCursor == nil) {
		n := containing[len(containing)-1]
		containing = containing[:len(containing)-1]
		foundBefore, foundAfter := p.beforeCursor != nil, p.afterCursor != nil
		for _, c := range p.commentChildren(n) {
			loc := c.Location()
			if !foundBefore && loc.End <= cursor && loc.End > beforeEnd {
				p.beforeCursor, beforeEnd = c, loc.End
			}
			if !foundAfter && loc.Start >= cursor && loc.Start < afterStart {
				p.afterCursor, afterStart = c, loc.Start
			}
		}
	}
}

// markCursor adds cursor marks around the document of n if n is where the cursor is.
func (p *printer) markCursor(n js.INode, d doc.Doc) doc.Doc {
	if p.cursorNode == nil && p.beforeCursor == nil && p.afterCursor == nil {
		return d
	}
	wrap := func(f func(doc.Doc) doc.Doc) doc.Doc {
		if l, ok := d.(doc.Label); ok {
			return doc.Label{Name: l.Name, Contents: f(l.Contents)}
		}
		return f(d)
	}
	switch n {
	case p.cursorNode:
		return wrap(func(d doc.Doc) doc.Doc { return cat(doc.Cursor{}, d, doc.Cursor{}) })
	case p.beforeCursor:
		return wrap(func(d doc.Doc) doc.Doc { return cat(d, doc.Cursor{}) })
	case p.afterCursor:
		return wrap(func(d doc.Doc) doc.Doc { return cat(doc.Cursor{}, d) })
	}
	return d
}

// mapCursor returns where the cursor goes in out, the formatted text. start and end are where
// the marked part is in out, if ok.
func (p *printer) mapCursor(cursor int, out string, start, end int, ok bool) int {
	oldStart, oldText := 0, string(p.src)
	newStart, newText := 0, out
	if ok && (p.cursorNode != nil || p.beforeCursor != nil || p.afterCursor != nil) {
		newStart, newText = start, out[start:end]
		if p.cursorNode != nil {
			loc := p.cursorNode.Location()
			oldStart, oldText = loc.Start, string(p.src[loc.Start:loc.End])
		} else {
			oldEnd := len(p.src)
			if p.beforeCursor != nil {
				oldStart = p.beforeCursor.Location().End
			}
			if p.afterCursor != nil {
				oldEnd = p.afterCursor.Location().Start
			}
			oldText = string(p.src[oldStart:oldEnd])
		}
	}
	rel := cursor - oldStart
	if oldText == newText {
		return newStart + rel
	}
	return newStart + diffCursor(oldText, rel, newText)
}

// diffCursor returns where offset rel of old goes in new: after the characters of new that
// match characters of old before rel in a shortest edit script, and the characters inserted
// before them.
func diffCursor(old string, rel int, new string) int {
	// Line endings may differ; compare the texts with \n only, and map back.
	oldN, rel := normalizeEOL(old, rel)
	newN, newIndex := normalizeEOLIndex(new)
	pos := myersCursor([]byte(oldN), rel, []byte(newN))
	if pos >= len(newIndex) {
		return len(new)
	}
	return newIndex[pos]
}

// normalizeEOL replaces \r\n and \r in s with \n, and moves the offset with them.
func normalizeEOL(s string, offset int) (string, int) {
	if !strings.ContainsRune(s, '\r') {
		return s, offset
	}
	var b strings.Builder
	newOffset := offset
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' {
			if i+1 < len(s) && s[i+1] == '\n' {
				if i+1 < offset { // as Prettier, which counts the \r\n before the cursor
					newOffset--
				}
				continue
			}
			b.WriteByte('\n')
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String(), newOffset
}

// normalizeEOLIndex replaces \r\n and \r in s with \n, and returns for each byte of the result,
// and for its end, the offset in s.
func normalizeEOLIndex(s string) (string, []int) {
	var b bytes.Buffer
	index := make([]int, 0, len(s)+1)
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
			continue // the \n stands for both
		}
		if s[i] == '\r' {
			b.WriteByte('\n')
		} else {
			b.WriteByte(s[i])
		}
		index = append(index, i)
	}
	index = append(index, len(s))
	return b.String(), index
}

// maxCursorEdits bounds the work of the diff; past it, the cursor is placed by counting the
// characters other than whitespace before it.
const maxCursorEdits = 2000

// myersCursor computes a shortest edit script from a to b with Myers' algorithm, and returns
// where offset rel of a goes in b. As in Prettier, which diffs a with a cursor character
// inserted at rel, deletions come before insertions in each changed stretch, so the cursor goes
// after the last kept character before it.
func myersCursor(a []byte, rel int, b []byte) int {
	n, m := len(a), len(b)
	maxD := min(n+m, maxCursorEdits)
	offset := maxD + 1
	v := make([]int, 2*maxD+3)
	var trace [][]int
	found := false
	for d := 0; d <= maxD && !found; d++ {
		trace = append(trace, append([]int(nil), v...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || k != d && v[offset+k-1] < v[offset+k+1] {
				x = v[offset+k+1] // an insertion
			} else {
				x = v[offset+k-1] + 1 // a deletion
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				found = true
				break
			}
		}
	}
	if !found {
		return countNonSpace(a, rel, b)
	}

	// Walk back through the script, collecting the kept characters as (x, y) pairs.
	type pair struct{ x, y int }
	var kept []pair
	x, y := n, m
	for d := len(trace) - 1; d >= 0; d-- {
		vd := trace[d]
		k := x - y
		var prevK int
		if k == -d || k != d && vd[offset+k-1] < vd[offset+k+1] {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := vd[offset+prevK]
		prevY := prevX - prevK
		for x > prevX && y > prevY {
			x--
			y--
			kept = append(kept, pair{x, y})
		}
		if d > 0 {
			if x == prevX {
				y--
			} else {
				x--
			}
		}
	}
	// kept is in reverse order: find the last kept character before rel.
	for _, k := range kept {
		if k.x < rel {
			return k.y + 1
		}
	}
	return 0
}

// countNonSpace places offset rel of a in b after as many characters other than whitespace as
// precede it in a.
func countNonSpace(a []byte, rel int, b []byte) int {
	count := 0
	for _, c := range a[:min(rel, len(a))] {
		if !isSpaceByte(c) {
			count++
		}
	}
	for i, c := range b {
		if count == 0 {
			return i
		}
		if !isSpaceByte(c) {
			count--
		}
	}
	return len(b)
}

func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}
