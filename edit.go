package jsfmt

import (
	"bytes"
	"sort"
)

// edit replaces src[start:end] with text. An edit with start == end is an insertion.
type edit struct {
	start, end int
	text       string
	trailing   bool // an insertion at the cursor goes after it, as for a final line ending
}

// applyEdits applies edits, which must be sorted by start and must not overlap, to src.
// It also maps offset, a position in src, to the same position in the result. An offset inside
// a replaced span moves to the start of its replacement, or to its end if the replacement is
// shorter than the distance. An insertion at offset moves the offset past the inserted text,
// unless the edit is trailing.
// A negative offset is returned unchanged.
func applyEdits(src []byte, edits []edit, offset int) ([]byte, int) {
	if len(edits) == 0 {
		return src, offset
	}
	var out bytes.Buffer
	out.Grow(len(src))
	newOffset := offset
	prev := 0
	for _, e := range edits {
		out.Write(src[prev:e.start])
		if 0 <= offset {
			switch {
			case e.start == e.end && e.start == offset:
				newOffset = out.Len()
				if !e.trailing {
					newOffset += len(e.text)
				}
			case e.start <= offset && offset < e.end:
				newOffset = out.Len() + min(offset-e.start, len(e.text))
			case e.end <= offset:
				newOffset = offset + (out.Len() + len(e.text)) - e.end
			}
		}
		out.WriteString(e.text)
		prev = e.end
	}
	out.Write(src[prev:])
	return out.Bytes(), newOffset
}

// sortEdits sorts edits by start; insertions sort before replacements that start at the same place.
func sortEdits(edits []edit) {
	sort.SliceStable(edits, func(i, j int) bool {
		if edits[i].start != edits[j].start {
			return edits[i].start < edits[j].start
		}
		return edits[i].end < edits[j].end
	})
}
