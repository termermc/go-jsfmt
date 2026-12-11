package json5

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"pkg.termer.net/jsfmt/internal/js"
)

// Evaluator evaluates the JavaScript expressions that have a value without running code: literals, arrays,
// objects, spreads of those, and identifiers bound to such expressions. In strict mode it accepts only
// JSON5. Errors are of type *Error.
type Evaluator struct {
	Source   []byte              // the text the nodes were parsed from
	Strict   bool                // accept only JSON5
	Bindings map[string]js.IExpr // the expressions of identifiers, such as top-level constants; not in strict mode

	shift     int             // the number of bytes before Source in the parsed text
	resolving map[string]bool // bindings being evaluated, to catch cycles
}

func (e *Evaluator) errorf(n js.INode, format string, a ...any) *Error {
	return newError(e.Source, n.Location().Start-e.shift, format, a...)
}

// unsupported returns the error for an expression that is not a literal value.
func (e *Evaluator) unsupported(n js.INode) *Error {
	if e.Strict {
		return e.errorf(n, "%s is not allowed in JSON5", e.text(n))
	}
	return e.errorf(n, "cannot evaluate %s: only literal values and top-level constants are supported", e.text(n))
}

// text returns the source text of a node, shortened for messages.
func (e *Evaluator) text(n js.INode) string {
	loc := n.Location()
	start := min(max(loc.Start-e.shift, 0), len(e.Source))
	end := min(max(loc.End-e.shift, start), len(e.Source))
	t := strings.Join(strings.Fields(string(e.Source[start:end])), " ")
	if 40 < utf8.RuneCountInString(t) {
		t = string([]rune(t)[:39]) + "…"
	}
	return t
}

func (e *Evaluator) loc(n js.INode) (int, int) {
	loc := n.Location()
	return loc.Start - e.shift, loc.End - e.shift
}

// Eval evaluates an expression.
func (e *Evaluator) Eval(x js.IExpr) (Value, error) {
	v, err := e.eval(x)
	if err != nil {
		return Value{}, err
	}
	return v, nil
}

func (e *Evaluator) eval(x js.IExpr) (Value, *Error) {
	switch x := x.(type) {
	case *js.GroupExpr:
		if !e.Strict {
			return e.eval(x.X)
		}
	case *js.LiteralExpr:
		return e.literal(x)
	case *js.UnaryExpr:
		if x.Op == js.NegToken || x.Op == js.PosToken {
			if e.Strict && !isNumber(x.X) {
				return Value{}, e.unsupported(x)
			}
			v, err := e.eval(x.X)
			if err != nil {
				return Value{}, err
			}
			if v.Kind != Number {
				return Value{}, e.errorf(x, "%s can only be applied to a number here", x.Op)
			}
			if x.Op == js.NegToken {
				v.Number = -v.Number
			}
			v.Start, v.End = e.loc(x)
			return v, nil
		}
	case *js.TemplateExpr:
		if e.Strict {
			return Value{}, e.unsupported(x)
		}
		if x.Tag == nil && len(x.List) == 0 {
			s, err := unescape(x.Tail[1:len(x.Tail)-1], false)
			if err != nil {
				return Value{}, e.errorf(x, "%v", err)
			}
			v := Value{Kind: String, String: s}
			v.Start, v.End = e.loc(x)
			return v, nil
		}
		return Value{}, e.errorf(x, "template literals with substitutions are not supported")
	case *js.ArrayExpr:
		return e.array(x)
	case *js.ObjectExpr:
		return e.object(x)
	case *js.Var:
		return e.ident(x)
	}
	return Value{}, e.unsupported(x)
}

// isNumber reports whether an expression is a number literal, Infinity or NaN.
func isNumber(x js.IExpr) bool {
	switch x := x.(type) {
	case *js.LiteralExpr:
		return x.TokenType&js.NumericToken != 0
	case *js.Var:
		return string(x.Data) == "Infinity" || string(x.Data) == "NaN"
	}
	return false
}

func (e *Evaluator) literal(x *js.LiteralExpr) (Value, *Error) {
	v := Value{}
	v.Start, v.End = e.loc(x)
	switch x.TokenType {
	case js.NullToken:
		v.Kind = Null
	case js.TrueToken, js.FalseToken:
		v.Kind = Bool
		v.Bool = x.TokenType == js.TrueToken
	case js.StringToken:
		s, err := unescape(x.Data[1:len(x.Data)-1], e.Strict)
		if err != nil {
			return Value{}, e.errorf(x, "%v", err)
		}
		v.Kind = String
		v.String = s
	case js.IntegerToken, js.DecimalToken, js.BinaryToken, js.OctalToken, js.HexadecimalToken:
		n, err := e.number(x)
		if err != nil {
			return Value{}, err
		}
		v.Kind = Number
		v.Number = n
	default:
		return Value{}, e.unsupported(x)
	}
	return v, nil
}

func (e *Evaluator) number(x *js.LiteralExpr) (float64, *Error) {
	s := string(x.Data)
	if strings.HasSuffix(s, "n") {
		return 0, e.errorf(x, "BigInt %s is not supported", s)
	}
	if e.Strict && (x.TokenType == js.BinaryToken || x.TokenType == js.OctalToken || strings.Contains(s, "_")) {
		return 0, e.unsupported(x)
	}
	digits := strings.ReplaceAll(s, "_", "")
	var n float64
	var err error
	if x.TokenType == js.IntegerToken || x.TokenType == js.DecimalToken {
		n, err = strconv.ParseFloat(digits, 64)
	} else {
		var u uint64
		u, err = strconv.ParseUint(digits, 0, 64)
		n = float64(u)
	}
	if err != nil {
		return 0, e.errorf(x, "invalid number %s", s)
	}
	return n, nil
}

func (e *Evaluator) array(x *js.ArrayExpr) (Value, *Error) {
	v := Value{Kind: Array, List: []Value{}}
	v.Start, v.End = e.loc(x)
	for _, el := range x.List {
		if el.Value == nil {
			return Value{}, e.errorf(el, "array holes are not supported")
		}
		if el.Spread && e.Strict {
			return Value{}, e.unsupported(el)
		}
		item, err := e.eval(el.Value)
		if err != nil {
			return Value{}, err
		}
		if el.Spread {
			if item.Kind != Array {
				return Value{}, e.errorf(el.Value, "only arrays can be spread into an array")
			}
			v.List = append(v.List, item.List...)
			continue
		}
		v.List = append(v.List, item)
	}
	return v, nil
}

func (e *Evaluator) object(x *js.ObjectExpr) (Value, *Error) {
	v := Value{Kind: Object, Object: []Member{}}
	v.Start, v.End = e.loc(x)
	for _, p := range x.List {
		if e.Strict && (p.Spread || p.Shorthand || p.Name == nil || p.Name.IsComputed() || p.Init != nil) {
			return Value{}, e.unsupported(p)
		}
		if p.Spread {
			item, err := e.eval(p.Value)
			if err != nil {
				return Value{}, err
			}
			if item.Kind != Object {
				return Value{}, e.errorf(p.Value, "only objects can be spread into an object")
			}
			for _, m := range item.Object {
				v.set(m)
			}
			continue
		}
		if _, ok := p.Value.(*js.MethodDecl); ok {
			if e.Strict {
				return Value{}, e.unsupported(p)
			}
			return Value{}, e.errorf(p, "methods are not supported")
		}
		key, err := e.key(p.Name)
		if err != nil {
			return Value{}, err
		}
		item, err := e.eval(p.Value)
		if err != nil {
			return Value{}, err
		}
		m := Member{Key: key, Value: item}
		m.Start, m.End = e.loc(p.Name)
		v.set(m)
	}
	return v, nil
}

func (e *Evaluator) key(name *js.PropertyName) (string, *Error) {
	if name.IsComputed() {
		k, err := e.eval(name.Computed)
		if err != nil {
			return "", err
		}
		if k.Kind != String {
			return "", e.errorf(name, "computed property names must be strings")
		}
		return k.String, nil
	}
	lit := name.Literal
	switch {
	case lit.TokenType == js.StringToken:
		s, err := unescape(lit.Data[1:len(lit.Data)-1], e.Strict)
		if err != nil {
			return "", e.errorf(name, "%v", err)
		}
		return s, nil
	case lit.TokenType&js.NumericToken != 0:
		if e.Strict {
			return "", e.unsupported(name)
		}
		n, err := e.number(&lit)
		if err != nil {
			return "", err
		}
		return FormatNumber(n), nil
	}
	return string(lit.Data), nil
}

func (e *Evaluator) ident(x *js.Var) (Value, *Error) {
	name := string(x.Data)
	v := Value{}
	v.Start, v.End = e.loc(x)
	switch name {
	case "Infinity":
		v.Kind, v.Number = Number, math.Inf(1)
		return v, nil
	case "NaN":
		v.Kind, v.Number = Number, math.NaN()
		return v, nil
	}
	if e.Strict {
		return Value{}, e.unsupported(x)
	}
	init, ok := e.Bindings[name]
	if !ok {
		if name == "undefined" {
			v.Kind = Undefined
			return v, nil
		}
		return Value{}, e.errorf(x, "cannot evaluate %s: it is not a top-level constant with a literal value", name)
	}
	if e.resolving[name] {
		return Value{}, e.errorf(x, "%s refers to itself", name)
	}
	if e.resolving == nil {
		e.resolving = map[string]bool{}
	}
	e.resolving[name] = true
	defer delete(e.resolving, name)
	return e.eval(init)
}

// unescape returns the value of the body of a JS string or template literal. In strict mode it accepts only
// the escape sequences of JSON5, which leaves out the \u{…} form.
func unescape(b []byte, strict bool) (string, error) {
	var s strings.Builder
	for i := 0; i < len(b); {
		c := b[i]
		if c == '\r' { // a template literal normalizes line endings to \n
			s.WriteByte('\n')
			i++
			if i < len(b) && b[i] == '\n' {
				i++
			}
			continue
		}
		if c != '\\' {
			s.WriteByte(c)
			i++
			continue
		}
		i++
		if i == len(b) {
			return "", fmt.Errorf("unterminated escape sequence")
		}
		c = b[i]
		i++
		switch c {
		case 'n':
			s.WriteByte('\n')
		case 't':
			s.WriteByte('\t')
		case 'r':
			s.WriteByte('\r')
		case 'b':
			s.WriteByte('\b')
		case 'f':
			s.WriteByte('\f')
		case 'v':
			s.WriteByte('\v')
		case '0':
			if i < len(b) && '0' <= b[i] && b[i] <= '9' {
				return "", fmt.Errorf("octal escape sequences are not supported")
			}
			s.WriteByte(0)
		case '1', '2', '3', '4', '5', '6', '7', '8', '9':
			return "", fmt.Errorf("octal escape sequences are not supported")
		case '\n': // line continuation
		case '\r':
			if i < len(b) && b[i] == '\n' {
				i++
			}
		case 'x':
			if i+2 > len(b) {
				return "", fmt.Errorf("invalid \\x escape sequence")
			}
			n, err := strconv.ParseUint(string(b[i:i+2]), 16, 8)
			if err != nil {
				return "", fmt.Errorf("invalid \\x escape sequence")
			}
			s.WriteRune(rune(n))
			i += 2
		case 'u':
			if strict && i < len(b) && b[i] == '{' {
				return "", fmt.Errorf("\\u{…} escape sequences are not allowed in JSON5")
			}
			r, n, err := unescapeUnicode(b[i:])
			if err != nil {
				return "", err
			}
			i += n
			if 0xD800 <= r && r < 0xDC00 && i+1 < len(b) && b[i] == '\\' && b[i+1] == 'u' {
				if lo, n, err := unescapeUnicode(b[i+2:]); err == nil && 0xDC00 <= lo && lo < 0xE000 {
					r = 0x10000 + (r-0xD800)<<10 + (lo - 0xDC00)
					i += 2 + n
				}
			}
			s.WriteRune(r) // a lone surrogate becomes U+FFFD
		default:
			// Any other character escapes itself. U+2028 and U+2029 are line continuations.
			i--
			r, n := utf8.DecodeRune(b[i:])
			i += n
			if r != '\u2028' && r != '\u2029' {
				s.WriteRune(r)
			}
		}
	}
	return s.String(), nil
}

// unescapeUnicode reads the code point of a \u escape sequence after the \u, and the number of bytes it took.
func unescapeUnicode(b []byte) (rune, int, error) {
	if 0 < len(b) && b[0] == '{' {
		end := strings.IndexByte(string(b), '}')
		if end < 2 {
			return 0, 0, fmt.Errorf("invalid \\u escape sequence")
		}
		n, err := strconv.ParseUint(string(b[1:end]), 16, 32)
		if err != nil || 0x10FFFF < n {
			return 0, 0, fmt.Errorf("invalid \\u escape sequence")
		}
		return rune(n), end + 1, nil
	}
	if len(b) < 4 {
		return 0, 0, fmt.Errorf("invalid \\u escape sequence")
	}
	n, err := strconv.ParseUint(string(b[:4]), 16, 16)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid \\u escape sequence")
	}
	return rune(n), 4, nil
}
