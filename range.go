package jsfmt

import (
	"bytes"
	"errors"
	"fmt"
	"unicode"
	"unicode/utf8"

	"pkg.termer.net/jsfmt/internal/js"
	"pkg.termer.net/jsfmt/internal/parse"
	"pkg.termer.net/jsfmt/internal/printer"
)

// formatRange formats the statements that rng touches, as Prettier's formatRange
// (src/main/core.js): their text is formatted on its own, indented as the line it starts on,
// and put back in place. Line endings change in the whole file. cursor is mapped if it is in
// the statements, and moved with the text after them.
func formatRange(src []byte, ast *js.AST, opts Options, eol string, rng Range, cursor int) ([]byte, int, error) {
	start, end, ok := printer.SourceRange(src, ast, rng.Start, rng.End)
	if !ok {
		start, end = 0, 0
	}

	var formatted []byte
	newCursor := -1
	if start < end {
		// The parser writes a NUL past the end of its input when there is room: give it a copy.
		text := make([]byte, end-start, end-start+1)
		copy(text, src[start:end])
		rast, err := js.Parse(parse.NewInputBytes(text), js.Options{})
		if err != nil {
			// The statements do not parse on their own, as yield outside a generator: only
			// normalize the whitespace of the range.
			out, cursor := printWhitespace(src, ast, eol, &rng, cursor)
			return out, cursor, nil
		}
		rangeCursor := -1
		if cursor > start && cursor <= end {
			rangeCursor = cursor - start
		}
		out, c, err := printProgram(text, rast, opts, "\n", rangeCursor, alignmentSize(src, start, opts.TabWidth))
		if err != nil {
			return nil, -1, err
		}
		// The output starts with a newline and indentation when aligned, and ends with a newline.
		trimmed := bytes.TrimLeftFunc(out, isJSSpace)
		lead := len(out) - len(trimmed)
		formatted = bytes.TrimRightFunc(trimmed, isJSSpace)
		if c >= 0 {
			newCursor = start + min(max(c-lead, 0), len(formatted))
		}
	}
	switch {
	case cursor > end:
		newCursor = cursor + len(formatted) - (end - start)
	case newCursor < 0:
		newCursor = cursor // before the range, or none
	}

	var b bytes.Buffer
	b.Grow(len(src) + len(formatted) - (end - start))
	b.Write(src[:start])
	b.Write(formatted)
	b.Write(src[end:])
	out, newCursor := convertLineEndings(b.Bytes(), eol, newCursor)

	// The text around the range was not checked with it: check the whole program.
	check := make([]byte, len(out), len(out)+1)
	copy(check, out)
	ast2, err := js.Parse(parse.NewInputBytes(check), js.Options{})
	if err != nil {
		var perr *parse.Error
		if errors.As(err, &perr) {
			err = errors.New(perr.Message)
		}
		return nil, -1, fmt.Errorf("internal error: the formatted program does not parse: %w", err)
	}
	if ok, diff := sameProgram(ast, ast2); !ok {
		return nil, -1, fmt.Errorf("internal error: formatting the range changed the program: %s", diff)
	}
	return out, newCursor, nil
}

// alignmentSize returns the width of the whitespace from the start of the line of offset to
// offset, with tabs to the next multiple of tabWidth.
func alignmentSize(src []byte, offset, tabWidth int) int {
	lineStart := bytes.LastIndexAny(src[:offset], "\n\r") + 1
	size := 0
	for _, r := range string(src[lineStart:offset]) {
		switch {
		case r == '\t':
			size += tabWidth - size%tabWidth
		case isJSSpace(r):
			size++
		default:
			return size
		}
	}
	return size
}

// isJSSpace reports whether r matches \s in a JavaScript regular expression.
func isJSSpace(r rune) bool {
	return unicode.IsSpace(r) || r == 0xFEFF
}

// convertLineEndings replaces each line ending in b with eol, and moves cursor with the text.
func convertLineEndings(b []byte, eol string, cursor int) ([]byte, int) {
	out := make([]byte, 0, len(b))
	newCursor := cursor
	for i := 0; i < len(b); {
		if i == cursor {
			newCursor = len(out)
		}
		switch {
		case b[i] == '\r' && i+1 < len(b) && b[i+1] == '\n':
			out = append(out, eol...)
			if i+1 == cursor {
				newCursor = len(out)
			}
			i += 2
		case b[i] == '\r' || b[i] == '\n':
			out = append(out, eol...)
			i++
		default:
			_, n := utf8.DecodeRune(b[i:])
			out = append(out, b[i:i+n]...)
			i += n
		}
	}
	if cursor >= len(b) {
		newCursor = len(out) + cursor - len(b)
	}
	return out, newCursor
}
