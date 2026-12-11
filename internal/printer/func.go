package printer

import (
	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// function prints a function declaration or expression, as Prettier's printFunction.
func (p *printer) function(n *js.FuncDecl) doc.Doc {
	expandParams := false
	if p.expanding() == expandLast {
		if c, ok := p.parentOfNode().(*js.CallExpr); ok {
			allNames := n.Params.Rest == nil
			for _, param := range n.Params.List {
				if _, isVar := param.Binding.(*js.Var); !isVar || param.Default != nil {
					allNames = false
				}
			}
			expandParams = len(c.Args.List) > 1 || allNames
		}
	}
	parts := doc.Concat{}
	if n.Async {
		parts = append(parts, txt("async "))
	}
	parts = append(parts, txt("function"))
	if n.Generator {
		parts = append(parts, txt("*"))
	}
	parts = append(parts, txt(" "))
	if n.Name != nil {
		parts = append(parts, p.print(n.Name, "id"))
	}
	parts = append(parts, group(p.params(&n.Params, expandParams)), txt(" "), p.print(&n.Body, "body"))
	return parts
}

// params prints the parameters of the function being printed, as Prettier's
// printFunctionParameters.
func (p *printer) params(params *js.Params, expand bool) doc.Doc {
	fn, _ := p.node()
	if paramCount(params) == 0 {
		owner, _, _ := functionParts(fn)
		return cat(txt("("), p.danglingInList(owner, func(c *comment) bool { return p.nextChar(c.End) == ')' }), txt(")"))
	}
	inTestCall := false
	if c, ok := p.parentOfNode().(*js.CallExpr); ok {
		inTestCall = p.isTestCallOf(c)
	}
	hug := shouldHugTheOnlyParameter(params)

	var printed doc.Concat
	count := paramCount(params)
	for i := 0; i < count; i++ {
		last := i == count-1
		var end int
		if i < len(params.List) {
			param := &params.List[i]
			printed = append(printed, p.print(param, "params"))
			end = param.Location().End
		} else {
			printed = append(printed, p.restElement(params.Rest, "rest"))
		}
		if last {
			break
		}
		printed = append(printed, txt(","))
		switch {
		case inTestCall || hug:
			printed = append(printed, txt(" "))
		case p.isNextLineEmpty(end):
			printed = append(printed, hardline, hardline)
		default:
			printed = append(printed, line)
		}
	}
	_ = fn

	if expand && !p.isDecoratedFunction() {
		if doc.WillBreak(printed) {
			panic(argBailout{})
		}
		return group(txt("("), doc.RemoveLines(printed), txt(")"))
	}
	if hug || inTestCall {
		return cat(txt("("), printed, txt(")"))
	}
	var comma doc.Doc = txt("")
	if params.Rest == nil && p.opts.TrailingComma == "all" {
		comma = ifBreak(txt(","), txt(""))
	}
	return cat(txt("("), indent(softline, printed), comma, softline, txt(")"))
}

// isTestCallOf reports whether c, the parent of the function being printed, is a test call.
func (p *printer) isTestCallOf(c *js.CallExpr) bool {
	depth := len(p.stack)
	saved := p.stack[depth-1]
	// isTestCall looks at the parent of the call for Angular wrappers: move up one level.
	p.stack = p.stack[:depth-1]
	ok := p.isTestCall(c)
	p.stack = append(p.stack, saved)
	return ok
}

// isDecoratedFunction reports whether the arrow function being printed is the argument of a
// call to a decorator, as in const f = decorator(a)((b) => {}), which stays hugged even if its
// parameters break.
func (p *printer) isDecoratedFunction() bool {
	n, _ := p.node()
	a, ok := n.(*js.ArrowFunc)
	if !ok || a.Body == nil {
		return false
	}
	call, key := p.parent(0)
	c, ok := call.(*js.CallExpr)
	if !ok || key != "arguments" || len(c.Args.List) != 1 {
		return false
	}
	inner, ok := unwrap(c.X).(*js.CallExpr)
	if !ok {
		return false
	}
	switch d := unwrap(inner.X).(type) {
	case *js.Var:
	case *js.DotExpr:
		if _, ok := unwrap(d.X).(*js.Var); !ok {
			return false
		}
		if _, ok := d.Y.(*js.LiteralExpr); !ok {
			return false
		}
	default:
		return false
	}
	container, ckey := p.parent(1)
	switch x := container.(type) {
	case *js.BindingElement:
		gp, _ := p.parent(2)
		decl, ok := gp.(*js.VarDecl)
		return ok && ckey == "init" && decl.TokenType == js.ConstToken && len(decl.List) == 1
	case *js.ExportStmt:
		return x.Default
	case *js.BinaryExpr:
		if x.Op != js.EqToken || ckey != "right" {
			return false
		}
		return p.text(unwrap(x.X).Location()) == "module.exports"
	}
	return false
}

// method prints a method of an object literal or class, which is the node being printed.
func (p *printer) method(m *js.MethodDecl, siblings []*js.PropertyName) doc.Doc {
	var parts doc.Concat
	if m.Static {
		parts = append(parts, txt("static "))
	}
	switch {
	case m.Get:
		parts = append(parts, txt("get "))
	case m.Set:
		parts = append(parts, txt("set "))
	case m.Async:
		parts = append(parts, txt("async "))
	}
	if m.Generator {
		parts = append(parts, txt("*"))
	}
	parts = append(parts, p.elementName(&m.Name, siblings))
	return append(parts, group(p.params(&m.Params, false)), txt(" "), p.print(&m.Body, "body"))
}

// elementName prints the name of a class element or method.
func (p *printer) elementName(name *js.ClassElementName, siblings []*js.PropertyName) doc.Doc {
	if name.Private != nil {
		return p.withComments(name.Private, txt(string(name.Private.Data)))
	}
	return p.key(&name.PropertyName, siblings, false)
}

// arrow prints an arrow function, or a chain of arrow functions, as Prettier's
// printArrowFunction.
func (p *printer) arrow(n *js.ArrowFunc) doc.Doc {
	mode := p.expanding()
	assignLayout := p.assignmentLayout()
	_, isChain := unwrapExpr(n.Expr).(*js.ArrowFunc)
	shouldPrintAsChain := mode != expandLast && n.Body == nil && isChain

	// Print the signatures of the chain, descending into the bodies.
	var signatures []doc.Doc
	var bodyComments doc.Concat
	shouldBreakChain := false
	depth := len(p.stack)
	cur := n
	for {
		sig := p.arrowSignature(cur, mode)
		if len(signatures) == 0 {
			signatures = append(signatures, sig)
		} else {
			// The comments of the arrow functions of a chain go around their signatures and
			// after the body.
			signatures = append(signatures, cat(orEmpty(p.leadingComments(cur, nil)), sig))
			bodyComments = append(doc.Concat{orEmpty(p.trailingComments(cur, nil))}, bodyComments...)
		}
		if shouldPrintAsChain {
			if cur.Params.Rest != nil {
				shouldBreakChain = true
			}
			for _, param := range cur.Params.List {
				if _, isVar := param.Binding.(*js.Var); !isVar || param.Default != nil {
					shouldBreakChain = true
				}
			}
		}
		next, ok := unwrapExpr(cur.Expr).(*js.ArrowFunc)
		if !shouldPrintAsChain || cur.Body != nil || !ok {
			break
		}
		p.stack = append(p.stack, frame{next, "body"})
		cur = next
	}
	var body js.INode = cur.Body
	if cur.Body == nil {
		body = cur.Expr
	}
	var bodyDoc doc.Doc
	if b, ok := unwrapExpr(cur.Expr).(*js.ArrowFunc); ok && mode != expandNone && cur.Body == nil {
		// The hugged argument's flags pass to its body.
		saved := p.expandArg
		p.expandArg = b
		bodyDoc = p.print(body, "body")
		p.expandArg = saved
	} else {
		bodyDoc = p.print(body, "body")
	}
	p.stack = p.stack[:depth]
	bodyNode := unwrap(body)

	shouldAddParensIfNotBreak := false
	if c, ok := bodyNode.(*js.CondExpr); ok {
		_, startsWithObject := leftmost(c).(*js.ObjectExpr)
		shouldAddParensIfNotBreak = !startsWithObject
	}
	_, isSequence := bodyNode.(*js.CommaExpr)
	shouldPutBodyOnSameLine := !p.hasLeadingOwnLineComment(bodyNode) &&
		(isSequence || p.mayBreakAfterShortPrefix(bodyNode) || !shouldBreakChain && shouldAddParensIfNotBreak)

	parent, key := p.parent(0)
	isCallee := key == "callee" && isCall(parent)
	chainID := p.newID()

	signaturesDoc := p.arrowSignatures(signatures, shouldBreakChain, assignLayout)
	shouldBreakSignatures, shouldIndentSignatures := false, false
	if shouldPrintAsChain && (isCallee || assignLayout != layoutNone) {
		shouldIndentSignatures = true
		shouldBreakSignatures = assignLayout == layoutChainTailArrowChain || isCallee && !shouldPutBodyOnSameLine
	}

	// The body.
	var trailingComma, trailingSpace doc.Doc = txt(""), txt("")
	if mode == expandLast {
		if p.opts.TrailingComma == "all" {
			trailingComma = ifBreak(txt(","), txt(""))
		}
		if !p.hasComment(n, 0) {
			trailingSpace = softline
		}
	}
	switch {
	case shouldPutBodyOnSameLine && shouldAddParensIfNotBreak:
		bodyDoc = cat(txt(" "), group(ifBreak(txt(""), txt("(")), indent(softline, bodyDoc), ifBreak(txt(""), txt(")")), trailingComma, trailingSpace), bodyComments)
	case shouldPutBodyOnSameLine:
		bodyDoc = cat(txt(" "), bodyDoc, bodyComments)
	default:
		bodyDoc = cat(indent(line, bodyDoc, bodyComments), trailingComma, trailingSpace)
	}

	var sigs doc.Doc = signaturesDoc
	if shouldIndentSignatures {
		// Prettier checks for any comment here (its flags combine to none).
		if p.hasComment(n, 0) {
			sigs = indent(signaturesDoc)
		} else {
			sigs = indent(softline, signaturesDoc)
		}
	}
	parts := doc.Concat{&doc.Group{Contents: sigs, Break: shouldBreakSignatures, ID: chainID}, txt(" =>")}
	if shouldPrintAsChain {
		parts = append(parts, doc.IndentIfBreak{Contents: bodyDoc, GroupID: chainID})
	} else {
		parts = append(parts, group(bodyDoc))
	}
	if shouldPrintAsChain && isCallee {
		parts = append(parts, doc.IfBreak{Break: softline, Flat: txt(""), GroupID: chainID})
	}
	return group(parts...)
}

// arrowSignature prints the parameters of an arrow function, which is the node being printed
// or, in a chain, its descendant at the top of the stack.
func (p *printer) arrowSignature(n *js.ArrowFunc, mode expandMode) doc.Doc {
	var parts doc.Concat
	if n.Async {
		parts = append(parts, txt("async "))
	}
	if p.canPrintParamsWithoutParens(n) {
		parts = append(parts, p.print(&n.Params.List[0], "params"))
	} else {
		parts = append(parts, group(p.params(&n.Params, mode != expandNone)))
	}
	var dangling doc.Concat
	var prev *comment
	for _, c := range p.getComments(n, cDangling, nil) {
		if c.marker != "commentBeforeArrow" {
			continue
		}
		if prev != nil && prev.End != c.Start {
			dangling = append(dangling, txt(" "))
		}
		dangling = append(dangling, p.printComment(c))
		prev = c
	}
	if dangling != nil {
		parts = append(parts, txt(" "), dangling)
	}
	return parts
}

func (p *printer) canPrintParamsWithoutParens(n *js.ArrowFunc) bool {
	if !p.opts.ArrowParensAvoid || n.Params.Rest != nil || len(n.Params.List) != 1 {
		return false
	}
	param := &n.Params.List[0]
	_, isVar := param.Binding.(*js.Var)
	return isVar && param.Default == nil && !p.hasComment(n, cDangling) &&
		!p.hasComment(param, 0) && !p.hasComment(param.Binding, 0)
}

// mayBreakAfterShortPrefix reports whether an arrow function body starts on the line of the
// arrow and breaks on its own.
func (p *printer) mayBreakAfterShortPrefix(body js.INode) bool {
	switch b := body.(type) {
	case *js.ArrayExpr, *js.ObjectExpr, *js.ArrowFunc, *js.BlockStmt:
		return true
	case js.IExpr:
		return p.isTemplateOnItsOwnLine(b)
	}
	return false
}

// arrowSignatures joins the signatures of a chain of arrow functions.
func (p *printer) arrowSignatures(signatures []doc.Doc, shouldBreak bool, assignLayout layout) doc.Doc {
	if len(signatures) == 1 {
		return signatures[0]
	}
	sep := cat(txt(" =>"), line)
	parent, key := p.parent(0)
	isBinaryish := false
	if b, ok := parent.(*js.BinaryExpr); ok && !isAssignment(b.Op) {
		isBinaryish = true
	}
	switch {
	case key != "callee" && isCall(parent) || isBinaryish:
		return &doc.Group{Contents: cat(signatures[0], txt(" =>"), indent(line, join(sep, signatures[1:]))), Break: shouldBreak}
	case key == "callee" && isCall(parent) || assignLayout != layoutNone:
		return &doc.Group{Contents: join(sep, signatures), Break: shouldBreak}
	}
	return &doc.Group{Contents: indent(join(sep, signatures)), Break: shouldBreak}
}

// leftmost returns the leftmost node of an expression, the one it starts with.
func leftmost(e js.INode) js.INode {
	for {
		switch x := e.(type) {
		case *js.GroupExpr:
			return x
		case *js.BinaryExpr:
			e = x.X
		case *js.CondExpr:
			e = x.Cond
		case *js.CallExpr:
			e = x.X
		case *js.DotExpr:
			e = x.X
		case *js.IndexExpr:
			e = x.X
		case *js.TemplateExpr:
			if x.Tag == nil {
				return x
			}
			e = x.Tag
		case *js.CommaExpr:
			e = x.List[0]
		case *js.UnaryExpr:
			if !isPostfix(x.Op) {
				return x
			}
			e = x.X
		default:
			return e
		}
	}
}

// class prints a class declaration or expression, as Prettier's printClass.
func (p *printer) class(n *js.ClassDecl) doc.Doc {
	parent, _ := p.parent(0)
	parentIsAssignment := false
	if b, ok := parent.(*js.BinaryExpr); ok && isAssignment(b.Op) {
		parentIsAssignment = true
	}
	groupMode := false
	if n.Extends != nil && !parentIsAssignment {
		groupMode = isMemberNode(unwrap(n.Extends))
	}
	parts := doc.Concat{txt("class")}
	var head doc.Concat
	if n.Name != nil {
		head = append(head, txt(" "), p.print(n.Name, "id"))
	}
	var extends doc.Concat
	if n.Extends != nil {
		superClass := p.print(n.Extends, "superClass")
		if parentIsAssignment {
			superClass = group(ifBreak(cat(txt("("), indent(softline, superClass), softline, txt(")")), superClass))
		}
		printed := cat(txt("extends "), superClass)
		if groupMode {
			extends = append(extends, line, group(printed))
		} else {
			extends = append(extends, txt(" "), printed)
		}
	}
	id := p.newID()
	if groupMode {
		parts = append(parts, &doc.Group{Contents: cat(head, indent(extends)), ID: id})
	} else {
		parts = append(parts, head, extends)
	}
	if groupMode && len(n.List) > 0 {
		parts = append(parts, doc.IfBreak{Break: hardline, Flat: txt(" "), GroupID: id})
	} else {
		parts = append(parts, txt(" "))
	}
	return append(parts, p.classBody(n))
}

func (p *printer) classBody(n *js.ClassDecl) doc.Doc {
	dangling := p.danglingComments(n, danglingOpts{marker: "body"})
	if len(n.List) == 0 {
		if dangling != nil {
			return cat(txt("{"), indent(hardline, dangling), hardline, txt("}"))
		}
		return txt("{}")
	}
	var siblings []*js.PropertyName
	for i := range n.List {
		el := &n.List[i]
		switch {
		case el.Method != nil && el.Method.Name.Private == nil:
			siblings = append(siblings, &el.Method.Name.PropertyName)
		case el.StaticBlock == nil && el.Method == nil && el.Field.Name.Private == nil:
			siblings = append(siblings, &el.Field.Name.PropertyName)
		}
	}
	var parts doc.Concat
	for i := range n.List {
		el := &n.List[i]
		parts = append(parts, p.printAs(el, "body", func() doc.Doc { return p.classElement(el, siblings) }))
		if !p.opts.Semi && el.Method == nil && el.StaticBlock == nil {
			var next *js.ClassElement
			if i+1 < len(n.List) {
				next = &n.List[i+1]
			}
			if p.classPropertyNeedsSemicolon(el, next) {
				parts = append(parts, txt(";"))
			}
		}
		if i < len(n.List)-1 {
			parts = append(parts, hardline)
			if p.isNextLineEmpty(el.Location().End) {
				parts = append(parts, hardline)
			}
		}
	}
	if dangling != nil {
		parts = append(parts, dangling)
	}
	return cat(txt("{"), indent(hardline, parts), hardline, txt("}"))
}

// classElement prints a method, field or static block, which is the node being printed.
func (p *printer) classElement(el *js.ClassElement, siblings []*js.PropertyName) doc.Doc {
	switch {
	case el.StaticBlock != nil:
		return cat(txt("static "), p.print(el.StaticBlock, "body"))
	case el.Method != nil:
		p.stack = append(p.stack, frame{el.Method, "value"})
		d := p.method(el.Method, siblings)
		p.stack = p.stack[:len(p.stack)-1]
		return d
	}
	f := &el.Field
	var left doc.Concat
	if f.Static {
		left = append(left, txt("static "))
	}
	left = append(left, p.elementName(&f.Name, siblings))
	return cat(p.assignmentLike(el, assignField, left, " =", f.Init, "value"), p.semi())
}

// classPropertyNeedsSemicolon reports whether a class field needs a semicolon without semi, to
// not be joined with the next element.
func (p *printer) classPropertyNeedsSemicolon(el, next *js.ClassElement) bool {
	f := &el.Field
	if f.Init == nil && f.Name.Private == nil && !f.Name.IsComputed() {
		switch string(f.Name.Literal.Data) {
		case "static", "get", "set":
			return true
		}
	}
	if next == nil {
		return false
	}
	if next.StaticBlock != nil {
		return false
	}
	if next.Method != nil {
		m := next.Method
		if m.Static {
			return false
		}
		if m.Async || m.Get || m.Set {
			return false
		}
		return m.Name.IsComputed() || m.Generator
	}
	if next.Field.Static {
		return false
	}
	name := &next.Field.Name
	if name.Private == nil && !name.IsComputed() {
		switch string(name.Literal.Data) {
		case "in", "instanceof":
			return true
		}
	}
	return name.IsComputed()
}
