package jsfmt

import (
	"bytes"
	"regexp"
	"strings"
)

// docblock is the first comment of a file, if it is a block comment preceded only by whitespace,
// a byte order mark and a shebang line. Pragmas such as @format live in it.
type docblock struct {
	prefix     int // end of the byte order mark and shebang line
	start, end int // range of the comment; start == end if there is no docblock
	text       string
}

var pragmaPattern = regexp.MustCompile(`(?:^|[\s*])(@[a-z]+)(?:$|[\s*])`)

// has reports whether the docblock contains the pragma, such as "@format".
func (d docblock) has(pragma string) bool {
	for _, m := range pragmaPattern.FindAllStringSubmatch(d.text, -1) {
		if m[1] == pragma {
			return true
		}
	}
	return false
}

// findDocblock finds the docblock of src.
func findDocblock(src []byte) docblock {
	var d docblock
	d.prefix = bomLen(src)
	if bytes.HasPrefix(src[d.prefix:], []byte("#!")) {
		i := d.prefix
		for i < len(src) && src[i] != '\n' && src[i] != '\r' {
			i++
		}
		if i+1 < len(src) && src[i] == '\r' && src[i+1] == '\n' {
			i++
		}
		if i < len(src) {
			i++
		}
		d.prefix = i
	}
	i := d.prefix
	for i < len(src) && isSpace(src[i]) {
		i++
	}
	d.start, d.end = i, i
	if bytes.HasPrefix(src[i:], []byte("/*")) {
		if j := bytes.Index(src[i+2:], []byte("*/")); j >= 0 {
			d.end = i + 2 + j + 2
			d.text = string(src[d.start:d.end])
		}
	}
	return d
}

// insertPragma adds @format to the docblock of src, or inserts a docblock with @format if there is
// none, followed by a blank line. It maps cursor to the result.
func insertPragma(src []byte, eol string, cursor int) ([]byte, int) {
	d := findDocblock(src)
	if d.start == d.end {
		text := "/** @format */" + eol
		if d.prefix < len(src) {
			text += eol
		}
		return applyEdits(src, []edit{{start: d.prefix, end: d.prefix, text: text}}, cursor)
	}

	// Rebuild the docblock with one line per line of content, then a blank line and @format.
	inner := strings.TrimPrefix(d.text[2:len(d.text)-2], "*")
	inner = strings.ReplaceAll(strings.ReplaceAll(inner, "\r\n", "\n"), "\r", "\n")
	var lines []string
	for _, line := range strings.Split(inner, "\n") {
		line = strings.TrimSpace(line)
		line = strings.TrimSpace(strings.TrimPrefix(line, "*"))
		lines = append(lines, line)
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	var b strings.Builder
	b.WriteString("/**" + eol)
	for _, line := range lines {
		if line == "" {
			b.WriteString(" *" + eol)
		} else {
			b.WriteString(" * " + line + eol)
		}
	}
	if len(lines) > 0 {
		b.WriteString(" *" + eol)
	}
	b.WriteString(" * @format" + eol + " */")
	edits := []edit{{start: d.start, end: d.end, text: b.String()}}

	// Separate the docblock from what follows by a blank line.
	k := d.end
	for k < len(src) && isSpace(src[k]) {
		k++
	}
	if k < len(src) && strings.Count(string(src[d.end:k]), eol) < 2 {
		edits = append(edits, edit{start: d.end, end: k, text: eol + eol})
	}
	return applyEdits(src, edits, cursor)
}

func bomLen(src []byte) int {
	if bytes.HasPrefix(src, []byte("\xef\xbb\xbf")) {
		return 3
	}
	return 0
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}
