package printer

import (
	"errors"
	"strconv"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// The values of Options.JSON, as Prettier's parsers of the same names.
const (
	JSON          = "json"           // keys and strings in double quotes, no trailing commas
	JSONC         = "jsonc"          // as JSON, with trailing commas as TrailingComma says
	JSON5         = "json5"          // as JavaScript
	JSONStringify = "json-stringify" // every object and array broken, as JSON.stringify
)

// jsonValue returns the value of a JSON document: the expression in the parentheses of its
// only statement.
func jsonValue(ast *js.AST) (js.IExpr, error) {
	if len(ast.List) == 1 {
		if s, ok := ast.List[0].(*js.ExprStmt); ok {
			if g, ok := s.Value.(*js.GroupExpr); ok {
				return g.X, nil
			}
		}
	}
	return nil, errors.New("printer: not a parenthesized JSON value")
}

// stringify prints a JSON value as Prettier's estree-json printer, for package.json and similar
// files: every non-empty object and array is broken, one item per line. The value has no
// comments.
func (p *printer) stringify(e js.IExpr, isKey bool) doc.Doc {
	p.stack = append(p.stack, frame{e, ""})
	defer func() { p.stack = p.stack[:len(p.stack)-1] }()
	return p.markCursor(e, p.stringifyNode(e, isKey))
}

func (p *printer) stringifyNode(e js.IExpr, isKey bool) doc.Doc {
	switch n := e.(type) {
	case *js.ArrayExpr:
		if len(n.List) == 0 {
			return txt("[]")
		}
		var items doc.Concat
		for i, el := range n.List {
			if i > 0 {
				items = append(items, txt(","), hardline)
			}
			if el.Value == nil {
				items = append(items, txt("null"))
				continue
			}
			items = append(items, p.stringify(el.Value, false))
		}
		return cat(txt("["), indent(hardline, items), hardline, txt("]"))
	case *js.ObjectExpr:
		if len(n.List) == 0 {
			return txt("{}")
		}
		var items doc.Concat
		for i := range n.List {
			prop := &n.List[i]
			if i > 0 {
				items = append(items, txt(","), hardline)
			}
			key := p.markCursor(&prop.Name.Literal, p.stringifyKey(&prop.Name.Literal))
			items = append(items, p.markCursor(prop, cat(key, txt(": "), p.stringify(prop.Value, false))))
		}
		return cat(txt("{"), indent(hardline, items), hardline, txt("}"))
	case *js.UnaryExpr:
		if n.Op == js.PosToken {
			return p.stringify(n.X, false)
		}
		return cat(txt("-"), p.stringify(n.X, false))
	case *js.LiteralExpr:
		switch {
		case n.TokenType == js.StringToken:
			return literalText(p.str(string(n.Data)))
		case isNumberToken(n.TokenType):
			return txt(string(n.Data))
		}
		return txt(string(n.Data)) // null, true or false
	case *js.Var:
		return txt(string(n.Data))
	}
	return txt(string(p.src[e.Location().Start:e.Location().End]))
}

// stringifyKey prints the key of a property, in double quotes.
func (p *printer) stringifyKey(lit *js.LiteralExpr) doc.Doc {
	raw := string(lit.Data)
	switch {
	case lit.TokenType == js.StringToken:
		return literalText(p.str(raw))
	case isNumberToken(lit.TokenType):
		if jsNumberString(raw) == raw {
			return txt(`"` + raw + `"`)
		}
		return txt(raw)
	}
	return txt(strconv.Quote(raw)) // an identifier
}
