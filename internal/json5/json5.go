// Package json5 reads JSON5 documents (https://spec.json5.org) and the literal values of JavaScript
// expressions, using the JavaScript parser: JSON5 is a subset of JavaScript expressions.
package json5

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"unicode/utf8"

	"pkg.termer.net/jsfmt/internal/js"
	"pkg.termer.net/jsfmt/internal/parse"
)

// Kind is the type of a Value.
type Kind int

const (
	Undefined Kind = iota // only from JavaScript, not from JSON5
	Null
	Bool
	Number
	String
	Array
	Object
)

// Value is a value read from a document. Offsets are byte offsets into the document.
type Value struct {
	Kind       Kind
	Start, End int

	Bool   bool
	Number float64
	String string
	List   []Value
	Object []Member // in source order; a repeated key replaces the earlier value in place, as in JavaScript
}

// Member is a property of an object Value.
type Member struct {
	Key        string
	Start, End int // the range of the key
	Value      Value
}

// Get returns the member of an object with the given key.
func (v Value) Get(key string) (Member, bool) {
	for _, m := range v.Object {
		if m.Key == key {
			return m, true
		}
	}
	return Member{}, false
}

// set adds a member, or replaces the value of the member with the same key.
func (v *Value) set(m Member) {
	for i := range v.Object {
		if v.Object[i].Key == m.Key {
			v.Object[i].Value = m.Value
			return
		}
	}
	v.Object = append(v.Object, m)
}

// Describe returns a short description of the value for messages.
func (v Value) Describe() string {
	switch v.Kind {
	case Undefined:
		return "undefined"
	case Null:
		return "null"
	case Bool:
		return strconv.FormatBool(v.Bool)
	case Number:
		return FormatNumber(v.Number)
	case String:
		return strconv.Quote(v.String)
	case Array:
		return "an array"
	default:
		return "an object"
	}
}

// FormatNumber formats a number as JavaScript does for the integers and short decimals of configs.
func FormatNumber(n float64) string {
	switch {
	case math.IsInf(n, 1):
		return "Infinity"
	case math.IsInf(n, -1):
		return "-Infinity"
	case math.IsNaN(n):
		return "NaN"
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

// Comment is a comment in a document.
type Comment struct {
	Start, End int
	Text       string // with its delimiters
}

// Error is an error at a position in a document.
type Error struct {
	Offset       int
	Line, Column int // 1-based; the column counts characters
	Message      string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Message)
}

func newError(data []byte, offset int, format string, a ...any) *Error {
	line, col := Position(data, offset)
	return &Error{Offset: offset, Line: line, Column: col, Message: fmt.Sprintf(format, a...)}
}

// Position returns the 1-based line and column, counted in characters, of a byte offset into data.
func Position(data []byte, offset int) (line, col int) {
	offset = min(max(offset, 0), len(data))
	before := data[:offset]
	line = 1 + bytes.Count(before, []byte("\n"))
	col = 1 + utf8.RuneCount(before[bytes.LastIndexByte(before, '\n')+1:])
	return line, col
}

// ParseError turns an error from js.Parse of data into an *Error. Shift is the number of bytes that were
// put before data when it was parsed.
func ParseError(data []byte, shift int, err error) error {
	var perr *parse.Error
	if errors.As(err, &perr) {
		return newError(data, perr.Offset-shift, "%s", perr.Message)
	}
	return err
}

// Document is a parsed JSON5 document.
type Document struct {
	Value    Value
	Comments []Comment // in source order
}

// Parse parses a JSON5 document. Errors are of type *Error.
func Parse(data []byte) (*Document, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, newError(data, 0, "empty document")
	}
	// The document is parsed as a parenthesized expression, so that an object is not read as a block.
	// The newline ends a line comment at the end of the document.
	wrapped := make([]byte, 0, len(data)+3)
	wrapped = append(append(append(wrapped, '('), data...), "\n)"...)
	const shift = 1
	ast, err := js.Parse(parse.NewInputBytes(wrapped), js.Options{})
	if err != nil {
		return nil, ParseError(data, shift, err)
	}
	if len(ast.List) != 1 {
		return nil, newError(data, 0, "not a single JSON5 value")
	}
	stmt, ok := ast.List[0].(*js.ExprStmt)
	if !ok {
		return nil, newError(data, 0, "not a JSON5 value")
	}
	group, ok := stmt.Value.(*js.GroupExpr)
	if !ok || group.Start != 0 || group.End != len(wrapped) {
		return nil, newError(data, 0, "not a single JSON5 value")
	}
	e := &Evaluator{Source: data, Strict: true, shift: shift}
	v, err := e.Eval(group.X)
	if err != nil {
		return nil, err
	}
	doc := &Document{Value: v}
	for _, c := range ast.Comments {
		doc.Comments = append(doc.Comments, Comment{Start: c.Start - shift, End: c.End - shift, Text: string(c.Value)})
	}
	return doc, nil
}

// ToJSON converts a JSON5 document into compact JSON, keeping the order of object members. Errors are of
// type *Error.
func ToJSON(data []byte) ([]byte, error) {
	doc, err := Parse(data)
	if err != nil {
		return nil, err
	}
	return appendJSON(nil, data, doc.Value)
}

func appendJSON(b, data []byte, v Value) ([]byte, error) {
	switch v.Kind {
	case Null:
		return append(b, "null"...), nil
	case Bool:
		return strconv.AppendBool(b, v.Bool), nil
	case Number:
		if math.IsInf(v.Number, 0) || math.IsNaN(v.Number) {
			return nil, newError(data, v.Start, "%s cannot be written as JSON", FormatNumber(v.Number))
		}
		n, err := json.Marshal(v.Number)
		if err != nil {
			return nil, newError(data, v.Start, "%v", err)
		}
		return append(b, n...), nil
	case String:
		return AppendString(b, v.String), nil
	case Array:
		b = append(b, '[')
		for i, item := range v.List {
			if i != 0 {
				b = append(b, ',')
			}
			var err error
			if b, err = appendJSON(b, data, item); err != nil {
				return nil, err
			}
		}
		return append(b, ']'), nil
	case Object:
		b = append(b, '{')
		for i, m := range v.Object {
			if i != 0 {
				b = append(b, ',')
			}
			b = append(AppendString(b, m.Key), ':')
			var err error
			if b, err = appendJSON(b, data, m.Value); err != nil {
				return nil, err
			}
		}
		return append(b, '}'), nil
	}
	return nil, newError(data, v.Start, "%s cannot be written as JSON", v.Describe())
}

// AppendString appends a string as a JSON string, without escaping HTML characters.
func AppendString(b []byte, s string) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		panic(err) // a string always encodes
	}
	return append(b, bytes.TrimSuffix(buf.Bytes(), []byte("\n"))...)
}
