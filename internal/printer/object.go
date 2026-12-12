package printer

import (
	"strconv"
	"strings"
	"unicode"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// objectItem is a property of an object literal or pattern, printed.
type objectItem struct {
	printed doc.Doc
	end     int // where the property ends in the source
}

// objectLike prints the braces and properties of an object literal or pattern, as Prettier's
// printObject. If hug is true, the result is not grouped, so that it breaks with its parent.
func (p *printer) objectLike(owner js.INode, items []objectItem, trailingComma bool, shouldBreak, hug bool) doc.Doc {
	if len(items) == 0 {
		return group(txt("{"), p.danglingInList(owner, nil), txt("}"))
	}
	var parts doc.Concat
	var separator doc.Concat
	for _, item := range items {
		parts = append(parts, separator, item.printed)
		separator = doc.Concat{txt(","), line}
		if p.isNextLineEmpty(item.end) {
			separator = append(separator, hardline)
		}
	}
	spacing := softline
	if p.opts.BracketSpacing {
		spacing = line
	}
	var comma doc.Doc = txt("")
	if trailingComma && p.opts.TrailingComma != "none" {
		comma = ifBreak(txt(","), txt(""))
	}
	content := cat(txt("{"), indent(spacing, parts), comma, spacing, txt("}"))
	if hug {
		return content
	}
	return &doc.Group{Contents: content, Break: shouldBreak}
}

// hasNewlineAfterBrace reports whether the source has a line break between the opening brace
// at start and the first property at first.
func (p *printer) hasNewlineAfterBrace(start, first int) bool {
	return p.hasNewlineBetween(start, first)
}

// object prints an object literal.
func (p *printer) object(n *js.ObjectExpr) doc.Doc {
	if p.isPatternPosition() {
		return p.objectPattern(n)
	}
	var items []objectItem
	names := objectKeys(n)
	for i := range n.List {
		prop := &n.List[i]
		items = append(items, objectItem{p.printAs(prop, "properties", func() doc.Doc { return p.property(prop, names) }), prop.Location().End})
	}
	shouldBreak := p.opts.ObjectWrapKeep && len(n.List) > 0 && p.hasNewlineAfterBrace(n.Location().Start, n.List[0].Location().Start)
	return p.objectLike(n, items, true, shouldBreak, false)
}

// objectPattern prints an object literal that is the target of a destructuring assignment.
func (p *printer) objectPattern(n *js.ObjectExpr) doc.Doc {
	var items []objectItem
	names := objectKeys(n)
	nested := false
	trailing := true
	for i := range n.List {
		prop := &n.List[i]
		if prop.Spread {
			trailing = false
		} else if !prop.Shorthand {
			switch unwrap(prop.Value).(type) {
			case *js.ObjectExpr, *js.ArrayExpr:
				nested = true
			}
		}
		items = append(items, objectItem{p.printAs(prop, "properties", func() doc.Doc { return p.property(prop, names) }), prop.Location().End})
	}
	parent, _ := p.parent(0)
	shouldBreak := nested && !isFunctionLike(parent)
	_, inAssignment := parent.(*js.BinaryExpr)
	return p.objectLike(n, items, trailing, shouldBreak, !shouldBreak && inAssignment)
}

// isPatternPosition reports whether the object or array literal being printed is the target
// of a destructuring assignment, which Prettier's parsers turn into a pattern.
func (p *printer) isPatternPosition() bool {
	for i := 0; ; i++ {
		anc, key := p.parent(i)
		switch a := anc.(type) {
		case *js.BinaryExpr:
			return a.Op == js.EqToken && key == "left"
		case *js.ForInStmt, *js.ForOfStmt:
			return key == "left"
		case *js.Property:
			if key != "value" && key != "argument" {
				return false
			}
		case *js.Element:
			// an element of an array pattern
		case *js.ArrayExpr, *js.ObjectExpr:
		default:
			return false
		}
	}
}

func isFunctionLike(n js.INode) bool {
	switch n.(type) {
	case *js.FuncDecl, *js.ArrowFunc, *js.MethodDecl, *js.TryStmt:
		return true
	}
	return false
}

// objectKeys returns the non-computed keys of an object literal, for quoteProps.
func objectKeys(n *js.ObjectExpr) []*js.PropertyName {
	var names []*js.PropertyName
	for _, prop := range n.List {
		if prop.Name != nil {
			names = append(names, prop.Name)
		} else if m, ok := prop.Value.(*js.MethodDecl); ok && m.Name.Private == nil {
			names = append(names, &m.Name.PropertyName)
		}
	}
	return names
}

// property prints a property of an object literal, which is the node being printed.
func (p *printer) property(prop *js.Property, siblings []*js.PropertyName) doc.Doc {
	if prop.Spread {
		return cat(txt("..."), p.print(prop.Value, "argument"))
	}
	if m, ok := prop.Value.(*js.MethodDecl); ok {
		p.stack = append(p.stack, frame{m, "value"})
		d := p.method(m, siblings)
		p.stack = p.stack[:len(p.stack)-1]
		return d
	}
	if prop.Shorthand {
		if prop.Init != nil {
			return cat(p.print(prop.Value, "left"), txt(" = "), p.print(prop.Init, "right"))
		}
		return p.print(prop.Value, "value")
	}
	key := p.key(prop.Name, siblings, false)
	return p.assignmentLike(prop, assignProperty, key, ":", prop.Value, "value")
}

// key prints a property key, quoted or unquoted as quoteProps says.
func (p *printer) key(name *js.PropertyName, siblings []*js.PropertyName, importAttribute bool) doc.Doc {
	if name.IsComputed() {
		return cat(txt("["), p.print(name.Computed, "key"), txt("]"))
	}
	lit := &name.Literal
	d := p.keyText(name, siblings, importAttribute)
	// Prettier prints a key it quotes or unquotes without its print function, which marks the
	// cursor.
	if !p.shouldQuoteKey(lit, siblings) && !p.shouldUnquoteKey(lit, siblings, importAttribute) {
		d = p.markCursor(lit, d)
	}
	return p.withComments(lit, d)
}

func (p *printer) keyText(name *js.PropertyName, siblings []*js.PropertyName, importAttribute bool) doc.Doc {
	lit := &name.Literal
	raw := string(lit.Data)
	if p.shouldQuoteKey(lit, siblings) {
		value := raw
		if isNumberToken(lit.TokenType) {
			value = printNumber(raw)
		}
		return literalText(p.str(strconv.Quote(value)))
	}
	if p.shouldUnquoteKey(lit, siblings, importAttribute) {
		value := raw[1 : len(raw)-1]
		if value[0] >= '0' && value[0] <= '9' {
			return txt(printNumber(value))
		}
		return txt(value)
	}
	switch {
	case lit.TokenType == js.StringToken:
		return literalText(p.str(raw))
	case isNumberToken(lit.TokenType):
		return txt(p.literal(lit))
	}
	return txt(raw)
}

func (p *printer) shouldQuoteKey(lit *js.LiteralExpr, siblings []*js.PropertyName) bool {
	if p.jsonQuotes() {
		return isKeySafeToQuote(lit)
	}
	return p.opts.QuoteProps == "consistent" && p.siblingsRequireQuotes(siblings) && isKeySafeToQuote(lit)
}

// jsonQuotes reports whether keys are always quoted, and strings in double quotes, as JSON
// requires.
func (p *printer) jsonQuotes() bool {
	return p.opts.JSON == JSON || p.opts.JSON == JSONC || p.opts.JSON == JSONStringify
}

func (p *printer) shouldUnquoteKey(lit *js.LiteralExpr, siblings []*js.PropertyName, importAttribute bool) bool {
	if p.jsonQuotes() {
		return false
	}
	switch p.opts.QuoteProps {
	case "as-needed":
	case "consistent":
		if p.siblingsRequireQuotes(siblings) {
			return false
		}
	default:
		return false
	}
	return p.isKeySafeToUnquote(lit, importAttribute)
}

func (p *printer) siblingsRequireQuotes(siblings []*js.PropertyName) bool {
	for _, s := range siblings {
		if !s.IsComputed() && s.Literal.TokenType == js.StringToken && !p.isKeySafeToUnquote(&s.Literal, false) {
			return true
		}
	}
	return false
}

func isKeySafeToQuote(lit *js.LiteralExpr) bool {
	if lit.TokenType == js.StringToken {
		return false
	}
	if !isNumberToken(lit.TokenType) {
		return true // an identifier name
	}
	printed := printNumber(string(lit.Data))
	return isSimpleNumber(printed) && jsNumberString(printed) == printed
}

func (p *printer) isKeySafeToUnquote(lit *js.LiteralExpr, importAttribute bool) bool {
	if lit.TokenType != js.StringToken {
		return false
	}
	raw := string(lit.Data)
	value := raw[1 : len(raw)-1]
	if strings.ContainsRune(value, '\\') {
		return false // the printed string and its value differ
	}
	if isES5IdentifierName(value) {
		return true
	}
	// Numbers only in JavaScript: JSON5 has no number keys.
	return p.opts.JSON == "" && !importAttribute && isSimpleNumber(value) && jsNumberString(value) == value
}

// isSimpleNumber reports whether s is digits, optionally with a fraction.
func isSimpleNumber(s string) bool {
	dot := strings.IndexByte(s, '.')
	digits := func(t string) bool {
		if t == "" {
			return false
		}
		for _, c := range t {
			if c < '0' || c > '9' {
				return false
			}
		}
		return true
	}
	if dot < 0 {
		return digits(s)
	}
	return digits(s[:dot]) && digits(s[dot+1:])
}

// jsNumberString returns String(Number(s)) for a simple number s.
func jsNumberString(s string) string {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return ""
	}
	if f >= 1e21 {
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// isES5IdentifierName reports whether s is an identifier name in ECMAScript 5, which allows
// Unicode letters but not escapes or astral characters.
func isES5IdentifierName(s string) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		switch {
		case c == '$' || c == '_' || c > 0xffff:
			if c > 0xffff {
				return false
			}
		case unicode.IsLetter(c) || unicode.Is(unicode.Nl, c):
		case i > 0 && (unicode.Is(unicode.Mn, c) || unicode.Is(unicode.Mc, c) || unicode.Is(unicode.Nd, c) || unicode.Is(unicode.Pc, c) || c == 0x200c || c == 0x200d):
		default:
			return false
		}
	}
	return true
}

// bindingObject prints an object pattern.
func (p *printer) bindingObject(n *js.BindingObject) doc.Doc {
	var items []objectItem
	var names []*js.PropertyName
	nested := false
	for _, item := range n.List {
		if item.Key != nil {
			names = append(names, item.Key)
		}
		if !item.Shorthand && item.Value.Default == nil {
			switch item.Value.Binding.(type) {
			case *js.BindingObject, *js.BindingArray:
				nested = true
			}
		}
	}
	for i := range n.List {
		item := &n.List[i]
		d := p.printAs(item, "properties", func() doc.Doc {
			if item.Shorthand {
				return p.print(&item.Value, "value")
			}
			return p.assignmentLike(item, assignProperty, p.key(item.Key, names, false), ":", &item.Value, "value")
		})
		items = append(items, objectItem{d, item.Location().End})
	}
	if n.Rest != nil {
		items = append(items, objectItem{p.restElement(n.Rest, "argument"), n.Rest.Location().End})
	}
	// Prettier breaks nested patterns, except in parameters, catch clauses and patterns with a
	// default value, whose parents in ESTree are functions, catch clauses and assignment
	// patterns.
	parent, _ := p.parent(0)
	shouldBreak := false
	if nested {
		switch pt := parent.(type) {
		case *js.TryStmt:
		case *js.BindingElement:
			gp, _ := p.parent(1)
			if _, isDecl := gp.(*js.VarDecl); isDecl {
				shouldBreak = true
			} else {
				shouldBreak = !isFunctionLike(gp) && pt.Default == nil
			}
		default:
			shouldBreak = !isFunctionLike(parent)
		}
	}
	hug := p.isHuggedParameter() || !shouldBreak && p.isAssignmentOrDeclarator(0)
	return p.objectLike(n, items, n.Rest == nil, shouldBreak, hug)
}

// isHuggedParameter reports whether the pattern being printed is the only parameter of a
// function, which is printed hugged.
func (p *printer) isHuggedParameter() bool {
	parent, key := p.parent(0)
	be, ok := parent.(*js.BindingElement)
	if !ok || key != "id" || be.Default != nil {
		return false
	}
	fn, _ := p.parent(1)
	params := functionParams(fn)
	return params != nil && shouldHugTheOnlyParameter(params)
}

// functionParams returns the parameters of a function, method or arrow function.
func functionParams(n js.INode) *js.Params {
	switch f := n.(type) {
	case *js.FuncDecl:
		return &f.Params
	case *js.ArrowFunc:
		return &f.Params
	case *js.MethodDecl:
		return &f.Params
	}
	return nil
}

// shouldHugTheOnlyParameter reports whether a function has a single parameter that is a
// pattern, which is printed without breaking the parentheses.
func shouldHugTheOnlyParameter(params *js.Params) bool {
	if paramCount(params) != 1 || params.Rest != nil {
		return false
	}
	param := params.List[0]
	switch param.Binding.(type) {
	case *js.BindingObject, *js.BindingArray:
	default:
		return false
	}
	if param.Default == nil {
		return true
	}
	switch d := unwrap(param.Default).(type) {
	case *js.Var:
		return true
	case *js.ObjectExpr:
		return len(d.List) == 0
	case *js.ArrayExpr:
		return len(d.List) == 0
	}
	return false
}

// bindingElement prints a variable declarator, a parameter, or an element of a pattern, with
// its default value.
func (p *printer) bindingElement(n *js.BindingElement) doc.Doc {
	if n.Binding == nil {
		return txt("") // a hole in an array pattern
	}
	if parent, _ := p.parent(0); parent != nil {
		if _, ok := parent.(*js.VarDecl); ok {
			return p.assignmentLike(n, assignDeclarator, p.print(n.Binding, "id"), " =", n.Default, "init")
		}
	}
	left := p.print(n.Binding, "id")
	if n.Default == nil {
		return left
	}
	return cat(left, txt(" = "), p.print(n.Default, "right"))
}

// binding prints a binding pattern.
func (p *printer) binding(n js.IBinding) doc.Doc {
	switch b := n.(type) {
	case *js.BindingObject:
		return p.bindingObject(b)
	case *js.BindingArray:
		return p.bindingArray(b)
	}
	return p.print(n, "id")
}

// varDecl prints a variable declaration, as Prettier's printVariableDeclaration.
func (p *printer) varDecl(n *js.VarDecl) doc.Doc {
	_, key := p.node()
	parent, _ := p.parent(0)
	isForInit := false
	switch parent.(type) {
	case *js.ForStmt:
		isForInit = key == "init"
	case *js.ForInStmt, *js.ForOfStmt:
		isForInit = key == "left"
	}
	hasValue := false
	var printed []doc.Doc
	for i := range n.List {
		hasValue = hasValue || n.List[i].Default != nil
		printed = append(printed, p.print(&n.List[i], "declarations"))
	}
	kind := n.TokenType.String()
	if n.Await {
		kind = "await " + kind
	}
	parts := doc.Concat{txt(kind)}
	if len(printed) > 0 {
		first := printed[0]
		if len(printed) > 1 {
			first = indent(first)
		}
		parts = append(parts, txt(" "), first)
	}
	var rest doc.Concat
	for _, d := range printed[1:] {
		var sep doc.Doc = line
		if hasValue && !isForInit {
			sep = hardline
		}
		rest = append(rest, txt(","), sep, d)
	}
	parts = append(parts, indent(rest))
	if !isForInit {
		parts = append(parts, p.semi())
	}
	return group(parts...)
}
