package printer

import (
	"regexp"
	"sort"
	"strings"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

func (p *printer) expr(n js.INode) doc.Doc {
	switch n := n.(type) {
	case *js.Var:
		return txt(string(n.Data))
	case *js.LiteralExpr:
		return literalText(p.literal(n)) // a line continuation breaks the groups around it
	case *js.UnaryExpr:
		return p.unary(n)
	case *js.BinaryExpr:
		if isAssignment(n.Op) {
			return p.assignment(n)
		}
		return p.binaryish(n)
	case *js.CondExpr:
		return p.ternary(n)
	case *js.DotExpr, *js.IndexExpr:
		return p.member(n.(js.IExpr))
	case *js.CallExpr:
		return p.call(n)
	case *js.NewExpr:
		return p.newExpr(n)
	case *js.NewTargetExpr:
		return txt("new.target")
	case *js.ImportMetaExpr:
		return txt("import.meta")
	case *js.TemplateExpr:
		return p.template(n)
	case *js.YieldExpr:
		s := "yield"
		if n.Generator {
			s = "yield*"
		}
		if n.X == nil {
			return txt(s)
		}
		return cat(txt(s), p.returnArgument(n.X))
	case *js.CommaExpr:
		return p.sequence(n)
	case *js.ArrayExpr:
		return p.array(n)
	case *js.ObjectExpr:
		return p.object(n)
	case *js.ArrowFunc:
		return p.arrow(n)
	case *js.FuncDecl:
		return p.function(n)
	case *js.ClassDecl:
		return p.class(n)
	case *js.CaseClause:
		return p.caseClause(n)
	case *js.BindingElement:
		return p.bindingElement(n)
	case *js.ImportAttribute:
		return cat(p.print(n.Key, "key"), txt(": "), p.print(n.Value, "value"))
	}
	panic("printer: unexpected node " + n.String())
}

// literal prints a literal: strings with the preferred quotes, numbers normalized, regular
// expressions with sorted flags, and other literals as written.
func (p *printer) literal(n *js.LiteralExpr) string {
	raw := string(n.Data)
	switch n.TokenType {
	case js.StringToken:
		return p.str(raw)
	case js.DecimalToken, js.BinaryToken, js.OctalToken, js.HexadecimalToken:
		return printNumber(raw)
	case js.IntegerToken:
		if strings.HasSuffix(raw, "n") {
			return strings.ToLower(raw) // BigInt
		}
		return printNumber(raw)
	case js.RegExpToken:
		i := strings.LastIndexByte(raw, '/')
		flags := []byte(raw[i+1:])
		sort.Slice(flags, func(a, b int) bool { return flags[a] < flags[b] })
		return raw[:i+1] + string(flags)
	}
	return raw
}

// str prints a string literal with the preferred quotes, unless they need more escapes than
// the other quotes.
func (p *printer) str(raw string) string {
	// A line continuation ends in the line ending the output uses.
	raw = lfOnly(raw)
	content := raw[1 : len(raw)-1]
	preferred, alternate := byte('"'), byte('\'')
	if p.opts.SingleQuote {
		preferred, alternate = '\'', '"'
	}
	np := strings.Count(content, string(preferred))
	na := strings.Count(content, string(alternate))
	enclosing := preferred
	if np > na {
		enclosing = alternate
	}
	// JSON has double quotes; JSON5 with quoteProps preserve and double quotes keeps them too,
	// as Prettier does.
	if p.jsonQuotes() || p.opts.JSON == JSON5 && p.opts.QuoteProps == "preserve" && !p.opts.SingleQuote {
		enclosing = '"'
	}
	if raw[0] == enclosing {
		return raw
	}
	return makeString(content, enclosing)
}

var quoteRegexp = regexp.MustCompile(`\\(["'\\])|(["'])`)

// makeString encloses raw string content in quotes, escaping the enclosing quote and removing
// escapes from the other quote.
func makeString(content string, enclosing byte) string {
	other := byte('"')
	if enclosing == '"' {
		other = '\''
	}
	res := quoteRegexp.ReplaceAllStringFunc(content, func(m string) string {
		if m[0] == '\\' {
			if m[1] == other {
				return string(other)
			}
			return m
		}
		if m[0] == enclosing {
			return `\` + m
		}
		return m
	})
	return string(enclosing) + res + string(enclosing)
}

var (
	numberExpSign   = regexp.MustCompile(`^([+-]?[\d.]+e)(?:\+|(-))?0*(\d)`)
	numberExpZero   = regexp.MustCompile(`^([+-]?[\d.]+)e[+-]?0+$`)
	numberLeadDot   = regexp.MustCompile(`^([+-])?\.`)
	numberTrailZero = regexp.MustCompile(`(\.\d+?)0+(e|$)`)
	numberTrailDot  = regexp.MustCompile(`\.(e|$)`)
)

// printNumber normalizes a number literal: lowercase, no unneeded exponent signs, zeroes or
// trailing dot, and a digit before a leading dot.
func printNumber(raw string) string {
	if len(raw) == 1 {
		return raw
	}
	s := strings.ToLower(raw)
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0b") || strings.HasPrefix(s, "0o") {
		return s
	}
	s = numberExpSign.ReplaceAllString(s, "$1$2$3")
	s = numberExpZero.ReplaceAllString(s, "$1")
	s = numberLeadDot.ReplaceAllString(s, "${1}0.")
	s = numberTrailZero.ReplaceAllString(s, "$1$2")
	s = numberTrailDot.ReplaceAllString(s, "$1")
	return s
}

func (p *printer) unary(n *js.UnaryExpr) doc.Doc {
	switch n.Op {
	case js.PostIncrToken:
		return cat(p.print(n.X, "argument"), txt("++"))
	case js.PostDecrToken:
		return cat(p.print(n.X, "argument"), txt("--"))
	case js.AwaitToken:
		arg := p.print(n.X, "argument")
		if parent, key := p.parent(0); key == "callee" || key == "object" {
			// await in a member chain or call: break inside the parentheses
			switch parent.(type) {
			case *js.CallExpr, *js.NewExpr, *js.DotExpr, *js.IndexExpr:
				if p.needsParens() {
					return group(indent(softline, txt("await "), arg), softline)
				}
			}
		}
		return cat(txt("await "), arg)
	}
	op := map[js.TokenType]string{
		js.PosToken: "+", js.NegToken: "-", js.NotToken: "!", js.BitNotToken: "~",
		js.PreIncrToken: "++", js.PreDecrToken: "--",
		js.TypeofToken: "typeof ", js.VoidToken: "void ", js.DeleteToken: "delete ",
	}[n.Op]
	arg := p.print(n.X, "argument")
	if n.Op != js.PreIncrToken && n.Op != js.PreDecrToken && p.hasComment(unwrap(n.X), 0) {
		return cat(txt(op), group(txt("("), indent(softline, arg), softline, txt(")")))
	}
	return cat(txt(op), arg)
}

func (p *printer) sequence(n *js.CommaExpr) doc.Doc {
	parent, key := p.parent(0)
	switch parent.(type) {
	case *js.ExprStmt, *js.ForStmt:
		// Indent the expressions after the first one.
		var parts []doc.Doc
		for i, e := range n.List {
			if i == 0 {
				parts = append(parts, p.print(e, "expressions"))
			} else {
				parts = append(parts, txt(","), indent(line, p.print(e, "expressions")))
			}
		}
		return group(parts...)
	}
	var docs []doc.Doc
	for _, e := range n.List {
		docs = append(docs, p.print(e, "expressions"))
	}
	parts := join(cat(txt(","), line), docs)
	// In arrow function bodies and as the argument of return, throw, yield and unary
	// operators, which put it in parentheses, break inside them.
	unaryLike := false
	switch pt := parent.(type) {
	case *js.ReturnStmt, *js.ThrowStmt, *js.YieldExpr:
		unaryLike = true
	case *js.UnaryExpr:
		unaryLike = pt.Op != js.AwaitToken && !isPostfix(pt.Op)
	}
	_, inArrow := parent.(*js.ArrowFunc)
	if inArrow && key == "body" || unaryLike && key == "argument" {
		return group(ifBreak(cat(indent(softline, parts), softline), parts))
	}
	return group(parts)
}

// member prints a member access that is not part of a call chain, as Prettier's
// printMemberExpression.
func (p *printer) member(e js.IExpr) doc.Doc {
	var object js.IExpr
	switch n := e.(type) {
	case *js.DotExpr:
		object = n.X
	case *js.IndexExpr:
		object = n.X
	}
	objectDoc := p.print(object, "object")
	lookup := p.memberLookup(e)

	// The first ancestor that is not a member access, in any position.
	var firstNonMember js.INode
	for i := 0; ; i++ {
		if anc, _ := p.parent(i); anc == nil || !isMemberNode(anc) {
			firstNonMember = anc
			break
		}
	}
	parent, _ := p.parent(0)

	inline := false
	if a, ok := firstNonMember.(*js.BinaryExpr); ok && isAssignment(a.Op) {
		if _, isVar := unwrap(a.X).(*js.Var); !isVar {
			inline = true
		}
	}
	// The callee of new, through member objects: new a.b.c()
	for i := 0; ; i++ {
		anc, key := p.parent(i)
		if anc != nil && isMemberNode(anc) && key == "object" {
			continue
		}
		if _, ok := anc.(*js.NewExpr); ok && key == "callee" {
			inline = true
		}
		break
	}
	if _, computed := e.(*js.IndexExpr); computed {
		inline = true
	}
	if d, ok := e.(*js.DotExpr); ok {
		_, objectIsVar := unwrap(d.X).(*js.Var)
		_, propertyIsName := d.Y.(*js.LiteralExpr)
		if objectIsVar && propertyIsName && !isMemberNode(parent) {
			inline = true
		}
	}
	if p.isAssignmentOrDeclarator(0) {
		if c, ok := unwrap(object).(*js.CallExpr); ok && len(c.Args.List) > 0 {
			inline = true
		}
		if l, ok := objectDoc.(doc.Label); ok && l.Name == "member-chain" {
			inline = true
		}
	}
	if !inline {
		lookup = group(indent(softline, lookup))
	}
	d := cat(objectDoc, doc.LineSuffixBoundary{}, lookup)
	// Keep the label of the object, so that a.b().c is still known as a member chain.
	if l, ok := objectDoc.(doc.Label); ok {
		return doc.Label{Name: l.Name, Contents: d}
	}
	return d
}

// isAssignmentOrDeclarator reports whether the i-th ancestor of the node being printed is an
// assignment expression or a variable declarator.
func (p *printer) isAssignmentOrDeclarator(i int) bool {
	anc, _ := p.parent(i)
	switch a := anc.(type) {
	case *js.BinaryExpr:
		return isAssignment(a.Op)
	case *js.BindingElement:
		gp, _ := p.parent(i + 1)
		_, ok := gp.(*js.VarDecl)
		return ok
	}
	return false
}

func isMemberNode(n js.INode) bool {
	switch n.(type) {
	case *js.DotExpr, *js.IndexExpr:
		return true
	}
	return false
}

// memberLookup prints .b, ?.b, [b] or ?.[b] of a member access.
func (p *printer) memberLookup(e js.IExpr) doc.Doc {
	switch n := e.(type) {
	case *js.DotExpr:
		dot := "."
		if n.Optional {
			dot = "?."
		}
		return cat(txt(dot), p.print(n.Y, "property"))
	case *js.IndexExpr:
		open := "["
		if n.Optional {
			open = "?.["
		}
		if lit, ok := unwrap(n.Y).(*js.LiteralExpr); ok && isNumberToken(lit.TokenType) {
			return cat(txt(open), p.print(n.Y, "property"), txt("]"))
		}
		return group(txt(open), indent(softline, p.print(n.Y, "property")), softline, txt("]"))
	}
	return nil
}

func isNumberToken(tt js.TokenType) bool {
	switch tt {
	case js.DecimalToken, js.BinaryToken, js.OctalToken, js.HexadecimalToken, js.IntegerToken:
		return true
	}
	return false
}

func (p *printer) newExpr(n *js.NewExpr) doc.Doc {
	callee := p.print(n.X, "callee")
	var args []js.Arg
	if n.Args != nil {
		args = n.Args.List
	}
	if len(args) == 1 && !args[0].Rest && p.isTemplateOnItsOwnLine(args[0].Value) {
		return cat(txt("new "), callee, txt("("), p.arg(&args[0]), txt(")"))
	}
	return cat(txt("new "), callee, p.callArguments(args))
}

func (p *printer) template(n *js.TemplateExpr) doc.Doc {
	var parts doc.Concat
	if n.Tag != nil {
		parts = append(parts, p.print(n.Tag, "tag"))
		if n.Optional {
			parts = append(parts, txt("?."))
		}
	}
	parts = append(parts, doc.LineSuffixBoundary{})
	prevIndent := 0
	for i, part := range n.List {
		// part.Value is the raw text from ` or } up to and including ${.
		raw := string(part.Value)
		text := raw[:len(raw)-2]
		parts = append(parts, templateText(text))

		// The quasi text, without its delimiters, for the indentation of the interpolation.
		quasi := strings.TrimPrefix(strings.TrimPrefix(text, "`"), "}")
		indentSize := prevIndent
		if strings.ContainsAny(quasi, "\r\n") {
			indentSize = templateIndentSize(quasi, p.opts.TabWidth)
		}
		prevIndent = indentSize

		start := part.Location().Start + len(raw)
		end := n.Location().End - len(n.Tail)
		if i+1 < len(n.List) {
			end = n.List[i+1].Location().Start
		}
		parts = append(parts, p.templateExpression(part.Expr, start, end, indentSize, quasi))
	}
	parts = append(parts, templateText(string(n.Tail)))
	return parts
}

// templateExpression prints an interpolation of a template literal, as Prettier's
// printTemplateExpression. start and end are the offsets of the source between ${ and }.
func (p *printer) templateExpression(e js.IExpr, start, end, indentSize int, quasi string) doc.Doc {
	d := p.print(e, "expressions")
	hasNewline := p.hasNewlineBetween(start, end)
	if !hasNewline {
		// Never add a line break to an interpolation that had none, unless one is forced.
		rendered := doc.Print(d, doc.Options{Width: 1<<31 - 1, TabWidth: p.opts.TabWidth, UseTabs: p.opts.UseTabs, Newline: "\n"})
		if strings.Contains(rendered, "\n") {
			hasNewline = true
		} else {
			d = txt(rendered)
		}
	}
	if hasNewline {
		switch x := unwrapExpr(e).(type) {
		case *js.Var, *js.DotExpr, *js.IndexExpr, *js.CondExpr, *js.CommaExpr:
			d = cat(indent(softline, d), softline)
		case *js.BinaryExpr:
			if !isAssignment(x.Op) {
				d = cat(indent(softline, d), softline)
			}
		}
	}
	if indentSize == 0 && strings.HasSuffix(quasi, "\n") {
		d = doc.Align{Kind: doc.AlignToRoot, Contents: d}
	} else if indentSize > 0 {
		for range indentSize / p.opts.TabWidth {
			d = indent(d)
		}
		d = align(indentSize%p.opts.TabWidth, d)
		d = doc.Align{Kind: doc.AlignToRoot, Contents: d}
	}
	return group(txt("${"), d, doc.LineSuffixBoundary{}, txt("}"))
}

// templateIndentSize returns the width of the indentation of the last line of text.
func templateIndentSize(text string, tabWidth int) int {
	i := strings.LastIndexAny(text, "\r\n")
	if i < 0 {
		return 0
	}
	width := 0
	for _, c := range text[i+1:] {
		switch c {
		case ' ':
			width++
		case '\t':
			width = width - width%tabWidth + tabWidth
		default:
			return width
		}
	}
	return width
}

// templateText prints the raw text of a template literal. The } that closes the previous
// interpolation is printed with it, so it is dropped here.
func templateText(raw string) doc.Doc {
	return templateLines(strings.TrimPrefix(raw, "}"))
}

func templateLines(raw string) doc.Doc {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	lines := strings.Split(raw, "\n")
	if len(lines) == 1 {
		return txt(raw)
	}
	var docs []doc.Doc
	for _, l := range lines {
		docs = append(docs, txt(l))
	}
	return join(doc.LiteralLine, docs)
}

func isAssignment(op js.TokenType) bool {
	switch op {
	case js.EqToken, js.AddEqToken, js.SubEqToken, js.MulEqToken, js.DivEqToken, js.ModEqToken,
		js.ExpEqToken, js.LtLtEqToken, js.GtGtEqToken, js.GtGtGtEqToken, js.BitAndEqToken,
		js.BitOrEqToken, js.BitXorEqToken, js.AndEqToken, js.OrEqToken, js.NullishEqToken:
		return true
	}
	return false
}

func isLogical(op js.TokenType) bool {
	return op == js.AndToken || op == js.OrToken || op == js.NullishToken
}

// opString returns the operator's text.
func opString(op js.TokenType) string {
	return op.String()
}

// lfOnly replaces \r\n and \r in s with \n, which the document printer writes as the line
// ending of the output.
func lfOnly(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
