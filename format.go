package jsfmt

import (
	"bytes"
	"errors"
	"fmt"

	"pkg.termer.net/jsfmt/internal/js"
	"pkg.termer.net/jsfmt/internal/parse"
)

// Request is a source text to format, with its options.
type Request struct {
	Source  []byte  // the source text; not modified
	Options Options // formatting options; see DefaultOptions

	// Language is the language of Source; if "", it is JavaScript. LanguageOf finds it from a
	// file name.
	Language Language

	// Range, if not nil, limits formatting to the part of Source that it covers.
	Range *Range

	// Cursor is a byte offset into Source, such as an editor's cursor position. Result.Cursor is
	// the same position in the output. A negative Cursor means none.
	Cursor int
}

// Range is a span of bytes in a source text, from Start up to but not including End.
type Range struct {
	Start, End int
}

// Result is the result of formatting a source text.
type Result struct {
	Output  []byte // the formatted source; equal to the input if Skipped is not SkipNone
	Changed bool   // whether Output differs from the input
	Cursor  int    // Request.Cursor mapped to Output, or -1
	Skipped Skip   // why the source was left as is, if it was
}

// Skip is why a source text was not formatted.
type Skip int

const (
	SkipNone          Skip = iota // formatted
	SkipRequirePragma             // RequirePragma is set and the source has no @format pragma
	SkipIgnorePragma              // CheckIgnorePragma is set and the source has an @noformat pragma
)

func (s Skip) String() string {
	switch s {
	case SkipNone:
		return "none"
	case SkipRequirePragma:
		return "no @format pragma"
	case SkipIgnorePragma:
		return "@noformat pragma"
	}
	return fmt.Sprintf("Skip(%d)", int(s))
}

// SyntaxError is a syntax error in the source, or a value that its JSON language does not allow.
type SyntaxError struct {
	Message string
	Offset  int    // byte offset in the source
	Line    int    // 1-based line
	Column  int    // 1-based column, in characters
	Context string // the source line, with a marker under the column
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Message)
}

// Format formats src with opts. It is safe to call from multiple goroutines.
func Format(src []byte, opts Options) ([]byte, error) {
	res, err := FormatRequest(Request{Source: src, Options: opts, Cursor: -1})
	if err != nil {
		return nil, err
	}
	return res.Output, nil
}

// FormatRequest formats req.Source. It is safe to call from multiple goroutines.
// A syntax error in the source is returned as a *SyntaxError.
func FormatRequest(req Request) (Result, error) {
	opts := req.Options
	if err := opts.Validate(); err != nil {
		return Result{}, fmt.Errorf("invalid options: %w", err)
	}
	if req.Range != nil && (req.Range.Start < 0 || req.Range.End < req.Range.Start || len(req.Source) < req.Range.End) {
		return Result{}, fmt.Errorf("invalid range [%d, %d) for a source of %d bytes", req.Range.Start, req.Range.End, len(req.Source))
	}
	cursor := req.Cursor
	if len(req.Source) < cursor {
		return Result{}, fmt.Errorf("cursor %d is past the end of a source of %d bytes", cursor, len(req.Source))
	}
	if cursor < 0 {
		cursor = -1
	}
	unchanged := Result{Output: req.Source, Cursor: cursor}
	lang := req.Language
	switch {
	case lang == "":
		lang = JavaScript
	case lang != JavaScript && !lang.IsJSON():
		return Result{}, fmt.Errorf("unknown language %q", lang)
	}

	// The parser writes a NUL past the end of its input when there is room, so give it a copy.
	src := make([]byte, len(req.Source), len(req.Source)+1)
	copy(src, req.Source)

	// As in Prettier, a range that covers the whole source formats it all, and an empty range
	// leaves it unchanged.
	rng := req.Range
	if rng != nil && rng.Start <= bomLen(src) && rng.End >= len(src) {
		rng = nil
	}
	if rng != nil && rng.Start == rng.End && len(src) > 0 {
		return unchanged, nil
	}
	eol := lineEnding(src, opts.EndOfLine)

	// Pragmas do not apply to JSON, which has no place for them.
	if lang.IsJSON() {
		if len(bytes.TrimSpace(src)) == 0 {
			return Result{Output: []byte{}, Changed: len(src) > 0, Cursor: min(cursor, 0)}, nil
		}
		var out []byte
		var err error
		if rng == nil {
			out, cursor, err = formatJSON(src, lang, opts, eol, cursor, 0)
		} else {
			out, cursor, err = formatJSONRange(src, lang, opts, eol, *rng, cursor)
		}
		if err != nil {
			return Result{}, err
		}
		return Result{Output: out, Changed: !bytes.Equal(out, req.Source), Cursor: cursor}, nil
	}

	ast, err := js.Parse(parse.NewInputBytes(src), js.Options{})
	if err != nil {
		var perr *parse.Error
		if errors.As(err, &perr) {
			return Result{}, &SyntaxError{Message: perr.Message, Offset: perr.Offset, Line: perr.Line, Column: perr.Column, Context: perr.Context}
		}
		return Result{}, err
	}

	doc := findDocblock(src)
	if opts.CheckIgnorePragma && doc.has("@noformat") {
		unchanged.Skipped = SkipIgnorePragma
		return unchanged, nil
	}
	if opts.RequirePragma && !doc.has("@format") {
		unchanged.Skipped = SkipRequirePragma
		return unchanged, nil
	}

	var out []byte
	if rng == nil {
		out, cursor, err = printProgram(src, ast, opts, eol, cursor, 0)
	} else {
		out, cursor, err = formatRange(src, ast, opts, eol, *rng, cursor)
	}
	if err != nil {
		return Result{}, err
	}
	// A pragma is not inserted when formatting a range.
	if rng == nil && opts.InsertPragma && !doc.has("@format") {
		out, cursor = insertPragma(out, eol, cursor)
	}
	return Result{Output: out, Changed: !bytes.Equal(out, req.Source), Cursor: cursor}, nil
}

// lineEnding returns the line ending to write.
func lineEnding(src []byte, eol EndOfLine) string {
	switch eol {
	case EndOfLineCRLF:
		return "\r\n"
	case EndOfLineCR:
		return "\r"
	case EndOfLineAuto:
		if i := bytes.IndexAny(src, "\r\n"); i >= 0 {
			if src[i] == '\n' {
				return "\n"
			} else if i+1 < len(src) && src[i+1] == '\n' {
				return "\r\n"
			}
			return "\r"
		}
	}
	return "\n"
}
