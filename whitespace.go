package jsfmt

import (
	"sort"

	"pkg.termer.net/jsfmt/internal/js"
)

// printWhitespace formats a range whose statements do not parse on their own, such as yield
// outside a generator, which formatRange cannot print. It leaves code as written and only
// normalizes whitespace between lines:
//   - trailing whitespace is removed
//   - blank lines at the start are removed, and runs of blank lines become one
//   - the file ends with exactly one line ending, unless it is empty
//   - every line ending becomes eol
//
// Template literals and multi-line comments are left as they are, except for their line endings.
// Only lines that overlap rng are changed, apart from line endings. It maps cursor to the result.
func printWhitespace(src []byte, ast *js.AST, eol string, rng *Range, cursor int) ([]byte, int) {
	protected := protectedRanges(ast)
	// inRange reports whether the line from start up to next overlaps rng. An empty range
	// overlaps the line it is in.
	inRange := func(start, next int) bool {
		return rng == nil || start < max(rng.End, rng.Start+1) && rng.Start < next
	}

	var edits []edit
	prevBlank := true                          // whether the previous line was blank; the start of the file counts as blank
	lastStart, lastEnd, lastNext := -1, -1, -1 // the last line that is not blank
	for pos := bomLen(src); pos < len(src); {
		start := pos
		end := start
		for end < len(src) && src[end] != '\n' && src[end] != '\r' {
			end++
		}
		next := end // start of the next line
		if end < len(src) {
			next++
			if src[end] == '\r' && next < len(src) && src[next] == '\n' {
				next++
			}
		}
		pos = next

		trimmed := end
		for start < trimmed && (src[trimmed-1] == ' ' || src[trimmed-1] == '\t' || src[trimmed-1] == '\v' || src[trimmed-1] == '\f') {
			trimmed--
		}
		blank := trimmed == start
		inside := protected.contains(end) // the line break is in a template literal or comment
		changeable := !inside && inRange(start, next)

		if blank && prevBlank && changeable && end < next {
			edits = append(edits, edit{start: start, end: next})
			continue
		}
		if trimmed < end && changeable {
			edits = append(edits, edit{start: trimmed, end: end})
		}
		if end < next && string(src[end:next]) != eol {
			edits = append(edits, edit{start: end, end: next, text: eol})
		}
		prevBlank = blank && !inside
		if !blank || inside {
			lastStart, lastEnd, lastNext = start, end, next
		}
	}

	// End with exactly one line ending after the last line that is not blank.
	if lastStart >= 0 && inRange(lastStart, len(src)) {
		for len(edits) > 0 && lastNext <= edits[len(edits)-1].start {
			edits = edits[:len(edits)-1]
		}
		if lastNext < len(src) {
			edits = append(edits, edit{start: lastNext, end: len(src)})
		}
		if lastEnd == lastNext {
			edits = append(edits, edit{start: len(src), end: len(src), text: eol, trailing: true})
		}
	}
	sortEdits(edits)
	return applyEdits(src, edits, cursor)
}

// ranges is a sorted list of non-overlapping ranges.
type ranges []Range

// contains reports whether pos is strictly inside one of the ranges.
func (r ranges) contains(pos int) bool {
	i := sort.Search(len(r), func(i int) bool { return pos < r[i].End })
	return i < len(r) && r[i].Start < pos
}

// protectedRanges returns the ranges of template literals and multi-line comments, merged.
func protectedRanges(ast *js.AST) ranges {
	var rs []Range
	var walk func(js.INode)
	walk = func(n js.INode) {
		if t, ok := n.(*js.TemplateExpr); ok {
			loc := t.Location()
			rs = append(rs, Range{loc.Start, loc.End})
			return
		}
		for _, c := range js.Children(n) {
			walk(c)
		}
	}
	walk(&ast.BlockStmt)
	for _, c := range ast.Comments {
		for _, b := range c.Value {
			if b == '\n' || b == '\r' {
				rs = append(rs, Range{c.Start, c.End})
				break
			}
		}
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].Start < rs[j].Start })
	var merged ranges
	for _, r := range rs {
		if n := len(merged); n > 0 && r.Start <= merged[n-1].End {
			merged[n-1].End = max(merged[n-1].End, r.End)
		} else {
			merged = append(merged, r)
		}
	}
	return merged
}
