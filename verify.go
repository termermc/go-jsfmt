package jsfmt

import (
	"bytes"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"pkg.termer.net/jsfmt/internal/js"
)

// sameProgram reports whether two syntax trees mean the same program, apart from the
// differences that formatting makes: parentheses that do not change the meaning, quotes and
// escapes of quotes in strings, the form of numbers and property keys, the order of regular
// expression flags, the arguments of new A versus new A(), and empty statements. If they
// differ, it returns a description of the first difference.
func sameProgram(a, b *js.AST) (bool, string) {
	c := &comparer{}
	if c.value(reflect.ValueOf(&a.BlockStmt), reflect.ValueOf(&b.BlockStmt), false) {
		return true, ""
	}
	return false, c.diff
}

type comparer struct {
	diff string
}

var (
	typeLoc     = reflect.TypeFor[js.Loc]()
	typeIStmts  = reflect.TypeFor[[]js.IStmt]()
	typeLiteral = reflect.TypeFor[js.LiteralExpr]()
	typeBinary  = reflect.TypeFor[js.BinaryExpr]()
	typePropKey = reflect.TypeFor[js.PropertyName]()
	typeArgs    = reflect.TypeFor[*js.Args]()
)

func (c *comparer) fail(format string, args ...any) bool {
	if c.diff == "" {
		c.diff = fmt.Sprintf(format, args...)
	}
	return false
}

// value compares two values of the same type. keepParens is true in the positions where
// parentheses around an optional chain change the meaning: the object of a member access,
// the callee of a call and the tag of a template.
func (c *comparer) value(a, b reflect.Value, keepParens bool) bool {
	if a.Kind() == reflect.Interface {
		if a.IsNil() || b.IsNil() {
			if a.IsNil() != b.IsNil() {
				return c.fail("%v versus %v", a, b)
			}
			return true
		}
		a, b = c.unwrap(a.Elem(), keepParens), c.unwrap(b.Elem(), keepParens)
		if a.Type() != b.Type() {
			return c.fail("%s versus %s", nodeString(a), nodeString(b))
		}
	}
	switch a.Kind() {
	case reflect.Pointer:
		if a.Type() == typeArgs {
			return c.args(a, b)
		}
		if a.IsNil() || b.IsNil() {
			if a.IsNil() != b.IsNil() {
				return c.fail("%s versus %s", nodeString(a), nodeString(b))
			}
			return true
		}
		return c.value(a.Elem(), b.Elem(), keepParens)
	case reflect.Struct:
		switch a.Type() {
		case typeLoc:
			return true
		case typeBinary:
			ea, eb := a.Addr().Interface().(*js.BinaryExpr), b.Addr().Interface().(*js.BinaryExpr)
			if isLogicalOp(ea.Op) && ea.Op == eb.Op {
				// a && (b && c) and (a && b) && c mean the same.
				la, lb := logicalOperands(ea, ea.Op, nil), logicalOperands(eb, eb.Op, nil)
				if len(la) != len(lb) {
					return c.fail("%d versus %d operands of %s", len(la), len(lb), ea.Op)
				}
				for i := range la {
					if !c.value(reflect.ValueOf(&la[i]).Elem(), reflect.ValueOf(&lb[i]).Elem(), false) {
						return false
					}
				}
				return true
			}
		case typeLiteral:
			return c.literal(a.Addr().Interface().(*js.LiteralExpr), b.Addr().Interface().(*js.LiteralExpr))
		case typePropKey:
			ka, kb := a.Addr().Interface().(*js.PropertyName), b.Addr().Interface().(*js.PropertyName)
			if ka.IsComputed() || kb.IsComputed() {
				if ka.IsComputed() != kb.IsComputed() {
					return c.fail("computed key versus %s", kb.Literal.Data)
				}
				return c.value(reflect.ValueOf(&ka.Computed).Elem(), reflect.ValueOf(&kb.Computed).Elem(), false)
			}
			if propertyKey(&ka.Literal) != propertyKey(&kb.Literal) {
				return c.fail("key %s versus %s", ka.Literal.Data, kb.Literal.Data)
			}
			return true
		}
		for i := range a.NumField() {
			f := a.Type().Field(i)
			if f.Name == "TypeCast" {
				continue // set by the printer
			}
			keep := f.Name == "X" || f.Name == "Tag"
			switch a.Interface().(type) {
			case js.DotExpr, js.IndexExpr, js.CallExpr, js.NewExpr, js.TemplateExpr:
			default:
				keep = false
			}
			if !c.value(a.Field(i), b.Field(i), keep) {
				return false
			}
		}
		return true
	case reflect.Slice:
		if a.Type() == typeIStmts {
			a, b = withoutEmpty(a), withoutEmpty(b)
		}
		if a.Type().Elem().Kind() == reflect.Uint8 {
			return c.bytes(a.Bytes(), b.Bytes())
		}
		if a.IsNil() != b.IsNil() && (a.Len() != 0 || b.Len() != 0) || a.Len() != b.Len() {
			return c.fail("%d versus %d items of %s", a.Len(), b.Len(), a.Type())
		}
		for i := range a.Len() {
			if !c.value(a.Index(i), b.Index(i), false) {
				return false
			}
		}
		return true
	}
	if !a.Equal(b) {
		return c.fail("%v versus %v", a, b)
	}
	return true
}

// unwrap removes the parentheses around an expression, unless they matter.
func (c *comparer) unwrap(v reflect.Value, keepParens bool) reflect.Value {
	for {
		g, ok := v.Interface().(*js.GroupExpr)
		if !ok {
			return v
		}
		if keepParens && isOptionalChain(g.X) {
			return v
		}
		v = reflect.ValueOf(g.X)
	}
}

func isOptionalChain(e js.IExpr) bool {
	for {
		switch x := e.(type) {
		case *js.GroupExpr:
			return false
		case *js.DotExpr:
			if x.Optional {
				return true
			}
			e = x.X
		case *js.IndexExpr:
			if x.Optional {
				return true
			}
			e = x.X
		case *js.CallExpr:
			if x.Optional {
				return true
			}
			e = x.X
		case *js.TemplateExpr:
			if x.Tag == nil {
				return false
			}
			if x.Optional {
				return true
			}
			e = x.Tag
		default:
			return false
		}
	}
}

// args compares the arguments of new expressions, where none and () are the same.
func (c *comparer) args(a, b reflect.Value) bool {
	if a.IsNil() || b.IsNil() {
		n := func(v reflect.Value) int {
			if v.IsNil() {
				return 0
			}
			return len(v.Interface().(*js.Args).List)
		}
		if n(a) != n(b) {
			return c.fail("%d versus %d arguments", n(a), n(b))
		}
		return true
	}
	return c.value(a.Elem(), b.Elem(), false)
}

func withoutEmpty(v reflect.Value) reflect.Value {
	list := v.Interface().([]js.IStmt)
	var out []js.IStmt
	for _, s := range list {
		if _, ok := s.(*js.EmptyStmt); !ok {
			out = append(out, s)
		}
	}
	return reflect.ValueOf(out)
}

// bytes compares names and the values of directives, which may be quoted strings.
func (c *comparer) bytes(a, b []byte) bool {
	// Line endings are converted everywhere, also in template literals.
	a, b = normalizeNewlines(a), normalizeNewlines(b)
	if bytes.Equal(a, b) || isQuoted(a) && isQuoted(b) && stringContent(a) == stringContent(b) {
		return true
	}
	return c.fail("%q versus %q", a, b)
}

func isQuoted(s []byte) bool {
	return len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0]
}

var escapedQuote = regexp.MustCompile(`\\(["'])`)

// stringContent returns the content of a string literal with escaped quotes unescaped and line
// endings as \n, which is what changing its quotes and line endings can change.
func stringContent(raw []byte) string {
	// Line continuations stand for nothing, whatever line ending they use.
	return escapedQuote.ReplaceAllString(string(normalizeNewlines(raw[1:len(raw)-1])), "$1")
}

func (c *comparer) literal(a, b *js.LiteralExpr) bool {
	if a.TokenType == js.StringToken && b.TokenType == js.StringToken {
		if stringContent(a.Data) != stringContent(b.Data) {
			return c.fail("string %s versus %s", a.Data, b.Data)
		}
		return true
	}
	if a.TokenType == js.RegExpToken && b.TokenType == js.RegExpToken {
		if regexpKey(a.Data) != regexpKey(b.Data) {
			return c.fail("regular expression %s versus %s", a.Data, b.Data)
		}
		return true
	}
	if isNumber(a.TokenType) && isNumber(b.TokenType) {
		if numberKey(a.Data) != numberKey(b.Data) {
			return c.fail("number %s versus %s", a.Data, b.Data)
		}
		return true
	}
	if a.TokenType != b.TokenType || !bytes.Equal(a.Data, b.Data) {
		return c.fail("%s versus %s", a.Data, b.Data)
	}
	return true
}

func isNumber(tt js.TokenType) bool {
	switch tt {
	case js.DecimalToken, js.BinaryToken, js.OctalToken, js.HexadecimalToken, js.IntegerToken:
		return true
	}
	return false
}

// numberKey returns a form of a number literal that is the same for all ways of writing it
// that formatting produces.
func numberKey(raw []byte) string {
	s := strings.ToLower(strings.ReplaceAll(string(raw), "_", ""))
	if strings.HasSuffix(s, "n") || strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0b") || strings.HasPrefix(s, "0o") {
		return s
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	return s
}

func regexpKey(raw []byte) string {
	i := bytes.LastIndexByte(raw, '/')
	flags := []byte(string(raw[i+1:]))
	slices.Sort(flags)
	return string(raw[:i+1]) + string(flags)
}

// propertyKey returns the name a non-computed property key stands for.
func propertyKey(l *js.LiteralExpr) string {
	switch {
	case l.TokenType == js.StringToken:
		return stringContent(l.Data)
	case isNumber(l.TokenType):
		return numberKey(l.Data)
	}
	return string(l.Data)
}

func nodeString(v reflect.Value) string {
	if v.IsValid() && v.CanInterface() {
		if n, ok := v.Interface().(js.INode); ok && !(v.Kind() == reflect.Pointer && v.IsNil()) {
			s := n.String()
			if len(s) > 60 {
				s = s[:60] + "..."
			}
			return fmt.Sprintf("%T %s", n, s)
		}
	}
	return v.Type().String()
}

func normalizeNewlines(s []byte) []byte {
	if bytes.IndexByte(s, '\r') < 0 {
		return s
	}
	s = bytes.ReplaceAll(s, []byte("\r\n"), []byte("\n"))
	return bytes.ReplaceAll(s, []byte("\r"), []byte("\n"))
}

func isLogicalOp(op js.TokenType) bool {
	return op == js.AndToken || op == js.OrToken || op == js.NullishToken
}

// logicalOperands appends the operands of a chain of the logical operator op, looking through
// parentheses.
func logicalOperands(e js.IExpr, op js.TokenType, list []js.IExpr) []js.IExpr {
	inner := e
	for {
		g, ok := inner.(*js.GroupExpr)
		if !ok {
			break
		}
		inner = g.X
	}
	if b, ok := inner.(*js.BinaryExpr); ok && b.Op == op {
		list = logicalOperands(b.X, op, list)
		return logicalOperands(b.Y, op, list)
	}
	return append(list, e)
}
