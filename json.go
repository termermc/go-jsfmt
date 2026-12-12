package jsfmt

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"pkg.termer.net/jsfmt/internal/js"
	"pkg.termer.net/jsfmt/internal/json5"
	"pkg.termer.net/jsfmt/internal/parse"
	"pkg.termer.net/jsfmt/internal/printer"
)

// A JSON document is parsed as a parenthesized expression, so that an object is not read as a
// block; the newline ends a line comment at its end. Offsets in the parsed text are shifted by
// the opening parenthesis.
const jsonShift = 1

// jsonDoc is a parsed JSON document.
type jsonDoc struct {
	src     []byte  // the document, without a byte order mark
	wrapped []byte  // "(" + src + "\n)"
	ast     *js.AST // of wrapped; nil if the document has no value, only comments
}

// parseJSON parses a JSON document in language lang, and checks that it only uses what lang
// allows. Errors are *SyntaxError.
func parseJSON(src []byte, lang Language) (*jsonDoc, error) {
	d := &jsonDoc{src: src}
	d.wrapped = make([]byte, 0, len(src)+4)
	d.wrapped = append(append(append(d.wrapped, '('), src...), "\n)"...)
	check := slices.Clip(slices.Clone(d.wrapped)) // the parser writes past the end if there is room
	ast, err := js.Parse(parse.NewInputBytes(check), js.Options{})
	if err != nil || !isWrappedValue(ast, len(d.wrapped)) {
		// A document of comments only is allowed in JSONC.
		if empty, comments := onlyComments(src); empty {
			if lang == JSONC {
				return d, nil
			}
			if comments {
				return nil, syntaxError(src, 0, "no value, only comments")
			}
			return nil, syntaxError(src, 0, "empty document")
		}
		var perr *parse.Error
		if errors.As(err, &perr) {
			return nil, syntaxError(src, perr.Offset-jsonShift, perr.Message)
		}
		return nil, syntaxError(src, 0, "not a single value")
	}
	d.ast = ast

	// Only JSON5 values: json5.Parse reads the document the same way.
	if _, err := json5.Parse(src); err != nil {
		var jerr *json5.Error
		if errors.As(err, &jerr) {
			msg := jerr.Message
			if lang != JSON5 {
				msg = strings.Replace(msg, "in JSON5", "in JSON", 1)
			}
			return nil, syntaxError(src, jerr.Offset, msg)
		}
		return nil, err
	}
	if lang == JSON5 {
		return d, nil
	}
	if lang == JSONStringify && len(ast.Comments) > 0 {
		return nil, syntaxError(src, ast.Comments[0].Start-jsonShift, "comments are not allowed in JSON")
	}
	// JSON5 that JSON cannot express.
	value := ast.List[0].(*js.ExprStmt).Value.(*js.GroupExpr).X
	if n, msg := notJSON(value, lang); n != nil {
		return nil, syntaxError(src, n.Location().Start-jsonShift, msg)
	}
	return d, nil
}

// isWrappedValue reports whether ast is one parenthesized expression that spans the whole
// parsed text.
func isWrappedValue(ast *js.AST, size int) bool {
	if len(ast.List) != 1 {
		return false
	}
	s, ok := ast.List[0].(*js.ExprStmt)
	if !ok {
		return false
	}
	g, ok := s.Value.(*js.GroupExpr)
	return ok && g.Start == 0 && g.End == size
}

// onlyComments reports whether src has nothing but whitespace and comments, and whether it has
// comments.
func onlyComments(src []byte) (empty, comments bool) {
	check := slices.Clip(slices.Clone(src))
	ast, err := js.Parse(parse.NewInputBytes(check), js.Options{})
	if err != nil || len(ast.List) > 0 {
		return false, false
	}
	return true, len(ast.Comments) > 0
}

func syntaxError(src []byte, offset int, msg string) *SyntaxError {
	offset = min(max(offset, 0), len(src))
	e := parse.NewError(bytes.NewReader(src), offset, "%s", msg)
	return &SyntaxError{Message: e.Message, Offset: offset, Line: e.Line, Column: e.Column, Context: e.Context}
}

// jsonNumber is the grammar of numbers in JSON, without the sign.
var jsonNumber = regexp.MustCompile(`^(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?$`)

// lenientNumber is the numbers that printing turns into JSON: also .5, 5. and 5.e3.
var lenientNumber = regexp.MustCompile(`^(?:(?:0|[1-9][0-9]*)\.?[0-9]*|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

// notJSON returns the first node of a JSON5 value that has no equivalent in JSON, and why. The
// printer quotes keys, turns single quotes into double quotes and normalizes numbers (except
// for JSONStringify, which prints numbers as written); the rest must already be JSON.
func notJSON(e js.IExpr, lang Language) (js.INode, string) {
	switch n := e.(type) {
	case *js.ObjectExpr:
		for i := range n.List {
			prop := &n.List[i]
			if lit := &prop.Name.Literal; lit.TokenType == js.StringToken {
				if msg := notJSONString(lit.Data); msg != "" {
					return lit, msg
				}
			}
			if bad, msg := notJSON(prop.Value, lang); bad != nil {
				return bad, msg
			}
		}
	case *js.ArrayExpr:
		for _, el := range n.List {
			if bad, msg := notJSON(el.Value, lang); bad != nil {
				return bad, msg
			}
		}
	case *js.UnaryExpr:
		if n.Op == js.PosToken {
			return n, "a + sign is not allowed in JSON"
		}
		return notJSON(n.X, lang)
	case *js.Var:
		return n, string(n.Data) + " is not allowed in JSON" // Infinity or NaN
	case *js.LiteralExpr:
		switch {
		case n.TokenType == js.StringToken:
			if msg := notJSONString(n.Data); msg != "" {
				return n, msg
			}
		case n.TokenType == js.IntegerToken || n.TokenType == js.DecimalToken:
			grammar := lenientNumber
			if lang == JSONStringify {
				grammar = jsonNumber
			}
			if !grammar.Match(n.Data) {
				return n, "the number " + string(n.Data) + " is not allowed in JSON"
			}
		case n.TokenType&js.NumericToken != 0:
			return n, "the number " + string(n.Data) + " is not allowed in JSON"
		}
	}
	return nil, ""
}

// notJSONString returns why a string literal, with its quotes, cannot be printed as a JSON
// string, or "". Escapes are kept as written, except that of a single quote, which double quotes
// do not need.
func notJSONString(raw []byte) string {
	quote := raw[0]
	body := raw[1 : len(raw)-1]
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c < 0x20 {
			if c == '\t' {
				return "a tab in a string is not allowed in JSON; write \\t"
			}
			return "a line break or control character in a string is not allowed in JSON"
		}
		if c != '\\' {
			continue
		}
		i++
		switch body[i] {
		case '"', '\\', '/', 'b', 'f', 'n', 'r', 't', 'u':
		case '\'':
			if quote != '\'' {
				return `the escape \' is not allowed in JSON`
			}
		case '\n', '\r':
			return "a line continuation in a string is not allowed in JSON"
		default:
			return fmt.Sprintf("the escape \\%c is not allowed in JSON", body[i])
		}
	}
	return ""
}

// formatJSON formats a JSON document as printProgram does a program: src is the whole document,
// with its byte order mark if it has one.
func formatJSON(src []byte, lang Language, opts Options, eol string, cursor, alignment int) ([]byte, int, error) {
	bom := bomLen(src)
	d, err := parseJSON(src[bom:], lang)
	if err != nil {
		var serr *SyntaxError
		if errors.As(err, &serr) && bom > 0 {
			serr.Offset += bom
		}
		return nil, -1, err
	}
	popts := printerOptions(opts, eol, alignment)
	popts.JSON = string(lang)
	if lang == JSON {
		popts.TrailingComma = string(TrailingCommaNone)
	}

	var out bytes.Buffer
	out.Write(src[:bom])
	rel := -1
	if cursor >= bom {
		rel = cursor - bom
	}
	var printed string
	var newCursor int
	if d.ast == nil {
		// Only comments: print them as a program.
		check := slices.Clip(slices.Clone(d.src))
		ast, err := js.Parse(parse.NewInputBytes(check), js.Options{})
		if err != nil {
			return nil, -1, err
		}
		popts.JSON = ""
		printed, newCursor, err = printer.PrintCursor(d.src, ast, popts, rel)
		if err != nil {
			return nil, -1, fmt.Errorf("internal error: %w", err)
		}
	} else {
		if rel >= 0 {
			rel += jsonShift
		}
		printed, newCursor, err = printer.PrintCursor(d.wrapped, d.ast, popts, rel)
		if err != nil {
			return nil, -1, fmt.Errorf("internal error: %w", err)
		}
	}
	switch {
	case cursor >= 0 && cursor < bom:
		newCursor = cursor
	case newCursor >= 0:
		newCursor = bom + min(newCursor, len(printed))
	}
	out.WriteString(printed)

	// Check the result: it must have the same value and comments.
	res := out.Bytes()
	if err := sameJSON(d.src, res[bom:], d.ast == nil); err != nil {
		return nil, -1, fmt.Errorf("internal error: formatting changed the document: %w", err)
	}
	return res, newCursor, nil
}

// sameJSON compares the values and comments of two JSON documents.
func sameJSON(a, b []byte, commentsOnly bool) error {
	if commentsOnly {
		_, ca := onlyComments(a)
		empty, cb := onlyComments(b)
		if !empty || ca != cb {
			return errors.New("the comments changed")
		}
		return nil
	}
	da, err := json5.Parse(a)
	if err != nil {
		return err
	}
	db, err := json5.Parse(b)
	if err != nil {
		return fmt.Errorf("the output does not parse: %w", err)
	}
	if path := diffValues(da.Value, db.Value, "value"); path != "" {
		return errors.New(path + " changed")
	}
	ta, tb := jsonComments(da), jsonComments(db)
	if !slices.Equal(ta, tb) {
		return errors.New("the comments changed")
	}
	return nil
}

func jsonComments(d *json5.Document) []string {
	var out []string
	for _, c := range d.Comments {
		lines := strings.Split(strings.ReplaceAll(c.Text, "\r\n", "\n"), "\n")
		for i, l := range lines {
			lines[i] = strings.TrimSpace(l)
		}
		out = append(out, strings.Join(lines, "\n"))
	}
	slices.Sort(out)
	return out
}

// diffValues returns the path of the first difference between two values, or "".
func diffValues(a, b json5.Value, path string) string {
	if a.Kind != b.Kind {
		return path
	}
	switch a.Kind {
	case json5.Bool:
		if a.Bool != b.Bool {
			return path
		}
	case json5.Number:
		if a.Number != b.Number && !(math.IsNaN(a.Number) && math.IsNaN(b.Number)) {
			return path
		}
	case json5.String:
		if a.String != b.String {
			return path
		}
	case json5.Array:
		if len(a.List) != len(b.List) {
			return path
		}
		for i := range a.List {
			if p := diffValues(a.List[i], b.List[i], fmt.Sprintf("%s[%d]", path, i)); p != "" {
				return p
			}
		}
	case json5.Object:
		if len(a.Object) != len(b.Object) {
			return path
		}
		for i := range a.Object {
			if a.Object[i].Key != b.Object[i].Key {
				return path
			}
			if p := diffValues(a.Object[i].Value, b.Object[i].Value, path+"."+a.Object[i].Key); p != "" {
				return p
			}
		}
	}
	return ""
}
