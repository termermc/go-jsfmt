package printer

import (
	"strings"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

func (p *printer) program(ast *js.AST) doc.Doc {
	p.stack = append(p.stack, frame{&ast.BlockStmt, ""})
	body := p.blockBody(&ast.BlockStmt)
	var d doc.Doc = txt("")
	if body != nil {
		d = cat(body, hardline)
	}
	d = p.markCursor(&ast.BlockStmt, d)
	d = p.withComments(&ast.BlockStmt, d)
	p.stack = p.stack[:0]
	return d
}

// blockBody prints the statements and dangling comments of a block, or returns nil if there
// are none.
func (p *printer) blockBody(b *js.BlockStmt) doc.Doc {
	body := p.statements(b.List)
	dangling := p.danglingComments(b, danglingOpts{})
	switch {
	case body == nil:
		return dangling
	case dangling == nil:
		return body
	}
	return cat(body, dangling)
}

// statements prints a list of statements, one per line, keeping one blank line where the
// source has blank lines between statements. It returns nil if there is nothing to print.
func (p *printer) statements(list []js.IStmt) doc.Doc {
	var parts []doc.Doc
	var prev js.IStmt
	for _, s := range list {
		if _, ok := s.(*js.EmptyStmt); ok {
			continue
		}
		if prev != nil {
			parts = append(parts, hardline)
			if p.isNextLineEmpty(prev.Location().End) {
				parts = append(parts, hardline)
			}
		}
		parts = append(parts, p.print(s, "body"))
		prev = s
	}
	if len(parts) == 0 {
		return nil
	}
	return doc.Concat(parts)
}

// block prints a block statement: braces around its statements. An empty block is printed
// as {} in functions, for and while loops, a catch clause without finally, and static blocks,
// and as { and } on two lines elsewhere, as Prettier does.
func (p *printer) block(b *js.BlockStmt) doc.Doc {
	body := p.blockBody(b)
	if body != nil {
		return cat(txt("{"), indent(hardline, body), hardline, txt("}"))
	}
	parent, key := p.parent(0)
	switch pt := parent.(type) {
	case *js.FuncDecl, *js.ArrowFunc, *js.MethodDecl, *js.ForStmt, *js.WhileStmt, *js.DoWhileStmt, *js.ClassElement:
		return txt("{}")
	case *js.TryStmt:
		if key == "handler" && pt.Finally == nil {
			return txt("{}")
		}
	}
	return cat(txt("{"), hardline, txt("}"))
}

func (p *printer) printNode(n js.INode) doc.Doc {
	switch n := n.(type) {
	case *js.BlockStmt:
		return p.block(n)
	case *js.EmptyStmt:
		return txt("")
	case *js.ExprStmt:
		return p.exprStmt(n)
	case *js.DirectivePrologueStmt:
		return cat(literalText(p.directive(string(n.Value))), p.semi())
	case *js.VarDecl:
		return p.varDecl(n)
	case *js.IfStmt:
		return p.ifStmt(n)
	case *js.ForStmt:
		body := p.clause(n.Body, "body")
		var comments doc.Doc = txt("")
		if d := p.danglingComments(n, danglingOpts{}); d != nil {
			comments = cat(d, softline)
		}
		if n.Init == nil && n.Cond == nil && n.Post == nil {
			return cat(comments, group(txt("for (;;)"), body))
		}
		var forUpdate doc.Doc = txt("")
		if n.Post != nil {
			forUpdate = cat(line, p.print(n.Post, "update"))
		}
		return cat(comments, group(txt("for ("),
			group(indent(softline, p.print(n.Init, "init"), txt(";"), line, p.print(n.Cond, "test"), txt(";"), forUpdate), softline),
			txt(")"), body))
	case *js.ForInStmt:
		return group(txt("for ("), p.print(n.Init, "left"), txt(" in "), p.print(n.Value, "right"), txt(")"), p.clause(n.Body, "body"))
	case *js.ForOfStmt:
		kw := "for ("
		if n.Await {
			kw = "for await ("
		}
		return group(txt(kw), p.print(n.Init, "left"), txt(" of "), p.print(n.Value, "right"), txt(")"), p.clause(n.Body, "body"))
	case *js.WhileStmt:
		return group(txt("while ("), p.condition(n.Cond, "test"), txt(")"), p.clause(n.Body, "body"))
	case *js.DoWhileStmt:
		parts := doc.Concat{group(txt("do"), p.clause(n.Body, "body"))}
		if _, ok := n.Body.(*js.BlockStmt); ok {
			parts = append(parts, txt(" "))
		} else {
			parts = append(parts, hardline)
		}
		return append(parts, txt("while ("), p.condition(n.Cond, "test"), txt(")"), p.semi())
	case *js.ReturnStmt:
		return cat(txt("return"), p.returnArgument(n.Value), p.semi())
	case *js.ThrowStmt:
		return cat(txt("throw"), p.returnArgument(n.Value), p.semi())
	case *js.BranchStmt:
		s := "break"
		if n.Type == js.ContinueToken {
			s = "continue"
		}
		if n.Label != nil {
			return cat(txt(s+" "), p.print(n.Label, "label"), p.semi())
		}
		return cat(txt(s), p.semi())
	case *js.LabelledStmt:
		if _, ok := n.Value.(*js.EmptyStmt); ok {
			return txt(string(n.Label.Data) + ":;")
		}
		return cat(txt(string(n.Label.Data)+": "), p.print(n.Value, "body"))
	case *js.DebuggerStmt:
		return cat(txt("debugger"), p.semi())
	case *js.WithStmt:
		return group(txt("with ("), p.condition(n.Cond, "object"), txt(")"), p.clause(n.Body, "body"))
	case *js.TryStmt:
		return p.tryStmt(n)
	case *js.SwitchStmt:
		return p.switchStmt(n)
	case *js.FuncDecl:
		return p.function(n)
	case *js.ClassDecl:
		return p.class(n)
	case *js.ImportStmt:
		return p.importStmt(n)
	case *js.ExportStmt:
		return p.exportStmt(n)
	case *js.BindingArray, *js.BindingObject:
		return p.binding(n.(js.IBinding))
	}
	return p.expr(n)
}

func (p *printer) exprStmt(n *js.ExprStmt) doc.Doc {
	d := p.print(n.Value, "expression")
	// Without semicolons, a statement that starts with ( [ ` + - or / could continue the
	// previous line. Look at the printed statement, since printing may add parentheses.
	// Only statements in a statement list follow another statement.
	if !p.opts.Semi && p.inStatementList() && doc.MayStartWith(d, asiHazard) {
		return cat(txt(";"), d)
	}
	return cat(d, p.semi())
}

// asiHazard reports whether a statement that starts with text could continue the previous line.
// ++ and -- cannot: a line break before them ends the statement.
func asiHazard(text string) bool {
	if strings.HasPrefix(text, "++") || strings.HasPrefix(text, "--") {
		return false
	}
	return strings.IndexByte("([`+-/", text[0]) >= 0
}

// inStatementList reports whether the current statement is in a block, the program, or a case
// clause, rather than the body of an if statement or a loop.
func (p *printer) inStatementList() bool {
	switch parent, _ := p.parent(0); parent.(type) {
	case *js.BlockStmt, *js.CaseClause:
		return true
	}
	return false
}

// directive prints a directive such as "use strict" with the preferred quotes, unless it
// contains quotes.
func (p *printer) directive(raw string) string {
	raw = lfOnly(raw)
	content := raw[1 : len(raw)-1]
	if strings.ContainsAny(content, `"'`) {
		return raw
	}
	if p.opts.SingleQuote {
		return "'" + content + "'"
	}
	return `"` + content + `"`
}

// clause prints the body of an if, for or while statement: a block after a space, an empty
// statement as a semicolon, and other statements indented on their own line.
func (p *printer) clause(body js.IStmt, key string) doc.Doc {
	switch body.(type) {
	case *js.EmptyStmt:
		return txt(";")
	case *js.BlockStmt:
		return cat(txt(" "), p.print(body, key))
	case *js.IfStmt:
		if key == "alternate" {
			return cat(txt(" "), p.print(body, key))
		}
	}
	return indent(line, p.print(body, key))
}

// condition prints the condition of an if, while or do-while statement, or the object of a
// with statement, which breaks inside its parentheses.
func (p *printer) condition(e js.IExpr, key string) doc.Doc {
	d := p.print(e, key)
	if u, ok := unwrap(e).(*js.UnaryExpr); ok && u.Op == js.NotToken {
		arg := unwrapExpr(u.X)
		if u2, ok := arg.(*js.UnaryExpr); ok && u2.Op == js.NotToken {
			arg = unwrapExpr(u2.X)
		}
		if b, ok := arg.(*js.BinaryExpr); ok && isLogical(b.Op) {
			return d // !(a || b) stays inline
		}
	}
	return group(indent(softline, d), softline)
}

func (p *printer) ifStmt(n *js.IfStmt) doc.Doc {
	opening := group(txt("if ("), p.condition(n.Cond, "test"), txt(")"), p.clause(n.Body, "consequent"))
	if n.Else == nil {
		return opening
	}
	parts := doc.Concat{opening}
	_, isBlock := n.Body.(*js.BlockStmt)
	needSpace := isBlock
	if !isBlock {
		parts = append(parts, hardline)
	}
	if dangling := p.getComments(n, cDangling, nil); len(dangling) > 0 {
		first := dangling[0]
		switch {
		case p.isPreviousLineEmpty(first.Start):
			if isBlock {
				parts = append(parts, hardline, hardline)
			} else {
				parts = append(parts, hardline)
			}
		case p.hasNewlineBackward(first.Start):
			if isBlock {
				parts = append(parts, hardline)
			}
		default:
			parts = append(parts, txt(" "))
		}
		parts = append(parts, p.danglingComments(n, danglingOpts{}))
		if p.danglingEndsWithLineComment(n) || p.hasNewline(dangling[len(dangling)-1].End) {
			parts = append(parts, hardline)
		} else {
			parts = append(parts, txt(" "))
		}
		needSpace = false
	}
	if needSpace {
		parts = append(parts, txt(" "))
	}
	return append(parts, txt("else"), group(p.clause(n.Else, "alternate")))
}

func (p *printer) returnArgument(e js.IExpr) doc.Doc {
	if e == nil {
		return nil
	}
	if p.returnArgumentHasLeadingComment(unwrap(e)) {
		return cat(txt(" ("), indent(hardline, p.print(e, "argument")), hardline, txt(")"))
	}
	parens := false
	switch x := unwrapExpr(e).(type) {
	case *js.BinaryExpr:
		parens = !isAssignment(x.Op)
	case *js.CondExpr:
		if p.opts.CuriousTernaries {
			_, a := unwrap(x.X).(*js.CondExpr)
			_, b := unwrap(x.Y).(*js.CondExpr)
			parens = a || b
		}
	}
	if parens {
		return cat(txt(" "), group(ifBreak(txt("("), nil), indent(softline, p.print(e, "argument")), softline, ifBreak(txt(")"), nil)))
	}
	return cat(txt(" "), p.print(e, "argument"))
}

func (p *printer) tryStmt(n *js.TryStmt) doc.Doc {
	parts := doc.Concat{txt("try "), p.print(n.Body, "block")}
	if n.Catch != nil {
		parts = append(parts, txt(" catch "))
		if n.Binding != nil {
			parts = append(parts, txt("("), p.print(n.Binding, "param"), txt(") "))
		}
		parts = append(parts, p.print(n.Catch, "handler"))
	}
	if n.Finally != nil {
		parts = append(parts, txt(" finally "), p.print(n.Finally, "finalizer"))
	}
	return parts
}

func (p *printer) switchStmt(n *js.SwitchStmt) doc.Doc {
	parts := doc.Concat{group(txt("switch ("), indent(softline, p.print(n.Init, "discriminant")), softline, txt(")")), txt(" {")}
	if len(n.List) > 0 {
		var cases []doc.Doc
		for i := range n.List {
			c := &n.List[i]
			cases = append(cases, p.print(c, "cases"))
			if i < len(n.List)-1 && p.isNextLineEmpty(c.End) {
				cases = append(cases, txt(""))
			}
		}
		// Blank lines between cases are empty texts between hard lines.
		var body doc.Concat
		for i, c := range cases {
			if i > 0 {
				body = append(body, hardline)
			}
			body = append(body, c)
		}
		parts = append(parts, indent(hardline, body))
	} else if d := p.danglingComments(n, danglingOpts{indent: true}); d != nil {
		parts = append(parts, d)
	}
	return append(parts, hardline, txt("}"))
}

func (p *printer) caseClause(c *js.CaseClause) doc.Doc {
	var parts doc.Concat
	if c.Cond != nil {
		parts = doc.Concat{txt("case "), p.print(c.Cond, "test"), txt(":")}
	} else {
		parts = doc.Concat{txt("default:")}
	}
	if d := p.danglingComments(c, danglingOpts{}); d != nil {
		parts = append(parts, txt(" "), d)
	}
	var stmts []js.IStmt
	for _, s := range c.List {
		if _, ok := s.(*js.EmptyStmt); !ok {
			stmts = append(stmts, s)
		}
	}
	if len(stmts) == 0 {
		return parts
	}
	if b, ok := stmts[0].(*js.BlockStmt); ok && len(stmts) == 1 {
		return append(parts, txt(" "), p.print(b, "consequent"))
	}
	return append(parts, indent(hardline, p.statements(stmts)))
}

// isNextLineEmpty reports whether the line after the one that contains the offset end, apart
// from commas, semicolons and comments at the end of that line, is blank.
func (p *printer) isNextLineEmpty(end int) bool {
	src := p.src
	i := end
	for old := -1; i != old; {
		old = i
		for i < len(src) && (src[i] == ',' || src[i] == ';' || src[i] == ' ' || src[i] == '\t') {
			i++
		}
		if i+1 < len(src) && src[i] == '/' && src[i+1] == '*' {
			if j := strings.Index(string(src[i+2:]), "*/"); j >= 0 && !strings.ContainsAny(string(src[i+2:i+2+j]), "\r\n") {
				i += j + 4
			}
		}
		for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
			i++
		}
	}
	if i+1 < len(src) && src[i] == '/' && src[i+1] == '/' {
		for i < len(src) && src[i] != '\n' && src[i] != '\r' {
			i++
		}
	}
	// skip one newline
	switch {
	case i+1 < len(src) && src[i] == '\r' && src[i+1] == '\n':
		i += 2
	case i < len(src) && (src[i] == '\n' || src[i] == '\r'):
		i++
	default:
		return false
	}
	for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	return i < len(src) && (src[i] == '\n' || src[i] == '\r')
}

// hasNewlineBetween reports whether the source has a line break between the offsets.
func (p *printer) hasNewlineBetween(start, end int) bool {
	if start < 0 || end > len(p.src) || start >= end {
		return false
	}
	return strings.ContainsAny(string(p.src[start:end]), "\r\n")
}

// returnArgumentHasLeadingComment reports whether the argument of return or throw, or its
// leftmost part, has a leading comment on its own line, so that the argument goes in
// parentheses that keep the comment after the keyword.
func (p *printer) returnArgumentHasLeadingComment(n js.INode) bool {
	if p.hasLeadingOwnLineComment(n) || p.hasCommentFn(n, cLeading, func(c *comment) bool { return strings.Contains(c.value, "\n") }) {
		return true
	}
	for n = leftSide(n); n != nil; n = leftSide(n) {
		if p.hasLeadingOwnLineComment(n) {
			return true
		}
	}
	return false
}

// leftSide returns the leftmost child of an expression that starts with that child, such as
// the left operand of a binary expression, or nil.
func leftSide(n js.INode) js.INode {
	var l js.INode
	switch n := n.(type) {
	case *js.BinaryExpr:
		l = n.X
	case *js.CondExpr:
		l = n.Cond
	case *js.CallExpr:
		l = n.X
	case *js.DotExpr:
		l = n.X
	case *js.IndexExpr:
		l = n.X
	case *js.TemplateExpr:
		if n.Tag != nil {
			l = n.Tag
		}
	case *js.CommaExpr:
		l = n.List[0]
	case *js.UnaryExpr:
		if isPostfix(n.Op) {
			l = n.X
		}
	}
	if l == nil {
		return nil
	}
	return unwrap(l)
}
