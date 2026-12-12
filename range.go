package jsfmt

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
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
	out, newCursor, err := spliceRange(src, start, end, opts, eol, cursor, func(text []byte, cursor, alignment int) ([]byte, int, error) {
		// The parser writes a NUL past the end of its input when there is room: give it a copy.
		text = slices.Clip(slices.Clone(text))
		rast, err := js.Parse(parse.NewInputBytes(text), js.Options{})
		if err != nil {
			return nil, -1, errNotAlone
		}
		return printProgram(text, rast, opts, "\n", cursor, alignment)
	})
	if errors.Is(err, errNotAlone) {
		// The statements do not parse on their own, as yield outside a generator: only
		// normalize the whitespace of the range.
		out, cursor := printWhitespace(src, ast, eol, &rng, cursor)
		return out, cursor, nil
	}
	if err != nil {
		return nil, -1, err
	}

	// The text around the range was not checked with it: check the whole program.
	check := slices.Clip(slices.Clone(out))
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

// errNotAlone is the error of a range whose text does not parse on its own.
var errNotAlone = errors.New("the range does not parse on its own")

// formatJSONRange formats the innermost value of a JSON document that holds both ends of rng,
// as formatRange does statements.
func formatJSONRange(src []byte, lang Language, opts Options, eol string, rng Range, cursor int) ([]byte, int, error) {
	bom := bomLen(src)
	d, err := parseJSON(src[bom:], lang)
	if err != nil {
		return formatJSON(src, lang, opts, eol, cursor, 0) // which reports the error
	}
	if d.ast == nil {
		return formatJSON(src, lang, opts, eol, cursor, 0) // only comments
	}
	shift := jsonShift - bom // from offsets in src to offsets in d.wrapped
	start, end, whole, ok := printer.SourceRangeJSON(d.wrapped, d.ast, max(rng.Start+shift, jsonShift), max(rng.End+shift, jsonShift))
	if whole {
		return formatJSON(src, lang, opts, eol, cursor, 0)
	}
	if !ok {
		start, end = shift, shift
	}
	start, end = start-shift, end-shift
	out, newCursor, err := spliceRange(src, start, end, opts, eol, cursor, func(text []byte, cursor, alignment int) ([]byte, int, error) {
		return formatJSON(text, lang, opts, "\n", cursor, alignment)
	})
	if err != nil {
		return nil, -1, err
	}
	// The text around the range was not checked with it: check the whole document.
	if err := sameJSON(src[bom:], out[bom:], false); err != nil {
		return nil, -1, fmt.Errorf("internal error: formatting the range changed the document: %w", err)
	}
	return out, newCursor, nil
}

// spliceRange formats src[start:end] with format, indented as the line it starts on, and puts
// it back in place, as Prettier's formatRange. Line endings change in the whole text. cursor is
// mapped if it is in the range, and moved with the text after it.
func spliceRange(src []byte, start, end int, opts Options, eol string, cursor int,
	format func(text []byte, cursor, alignment int) ([]byte, int, error)) ([]byte, int, error) {
	var formatted []byte
	newCursor := -1
	if start < end {
		rangeCursor := -1
		if cursor > start && cursor <= end {
			rangeCursor = cursor - start
		}
		out, c, err := format(src[start:end], rangeCursor, alignmentSize(src, start, opts.TabWidth))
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
