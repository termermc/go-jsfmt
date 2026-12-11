package printer

import (
	"strings"

	"pkg.termer.net/jsfmt/internal/js"
)

// The special cases of comment attachment, from Prettier's language-js/comments/handle-comments.js.
// Each handler attaches the comment and returns true, or returns false to leave it to the next.

func (p *printer) handleOwnLineComment(ctx *commentContext) bool {
	return p.handleCommentInEmptyParens(ctx) ||
		p.handleTypeCastComments(ctx) ||
		p.handleConditionalExpressionComments(ctx) ||
		p.handleLastFunctionParameterComments(ctx) ||
		p.handleMemberExpressionComments(ctx) ||
		p.handleIfStatementComments(ctx) ||
		p.handleWhileLikeComments(ctx) ||
		p.handleSwitchStatementComments(ctx) ||
		p.handleTryStatementComments(ctx) ||
		p.handleClassComments(ctx) ||
		p.handleForXStatementComments(ctx) ||
		p.handleOnlyComments(ctx) ||
		p.handleModuleSpecifiersComments(ctx) ||
		p.handleAssignmentPatternComments(ctx) ||
		p.handleMethodNameComments(ctx) ||
		p.handleLabeledStatementComments(ctx) ||
		p.handleNestedConditionalExpressionComments(ctx) ||
		p.handleSequenceExpressionLeadingComment(ctx)
}

func (p *printer) handleEndOfLineComment(ctx *commentContext) bool {
	return p.handleCommentInEmptyParens(ctx) ||
		p.handleTypeCastComments(ctx) ||
		p.handleLastFunctionParameterComments(ctx) ||
		p.handleConditionalExpressionComments(ctx) ||
		p.handleModuleSpecifiersComments(ctx) ||
		p.handleIfStatementComments(ctx) ||
		p.handleWhileLikeComments(ctx) ||
		p.handleSwitchStatementComments(ctx) ||
		p.handleTryStatementComments(ctx) ||
		p.handleClassComments(ctx) ||
		p.handleForXStatementComments(ctx) ||
		p.handleLabeledStatementComments(ctx) ||
		p.handleCallExpressionComments(ctx) ||
		p.handlePropertyComments(ctx) ||
		p.handleOnlyComments(ctx) ||
		p.handleAssignmentLikeComments(ctx) ||
		p.handleSwitchDefaultCaseComments(ctx) ||
		p.handleLastBinaryOperatorOperand(ctx) ||
		p.handleArrowExpressionComments(ctx) ||
		p.handleParenthesizedExpressionTrailingComment(ctx) ||
		p.handleSequenceExpressionLeadingComment(ctx)
}

func (p *printer) handleRemainingComment(ctx *commentContext) bool {
	return p.handleCommentInEmptyParens(ctx) ||
		p.handleTypeCastComments(ctx) ||
		p.handleIfStatementComments(ctx) ||
		p.handleWhileLikeComments(ctx) ||
		p.handleSwitchStatementComments(ctx) ||
		p.handleForXStatementComments(ctx) ||
		p.handleMethodNameComments(ctx) ||
		p.handleOnlyComments(ctx) ||
		p.handleAssignmentLikeComments(ctx) ||
		p.handleCommentAfterArrowParams(ctx) ||
		p.handleFunctionNameComments(ctx) ||
		p.handleParenthesizedExpressionTrailingComment(ctx) ||
		p.handleSequenceExpressionLeadingComment(ctx)
}

// functionParts returns the function that n is or holds (a function declaration or
// expression, an arrow function, or the method of a class element or object property), with
// its parameters and block body (nil for an arrow function with an expression body).
func functionParts(n js.INode) (fn js.INode, params *js.Params, body *js.BlockStmt) {
	switch n := n.(type) {
	case *js.FuncDecl:
		return n, &n.Params, &n.Body
	case *js.ArrowFunc:
		return n, &n.Params, n.Body
	case *js.MethodDecl:
		return n, &n.Params, &n.Body
	case *js.ClassElement:
		if n.Method != nil {
			return n.Method, &n.Method.Params, &n.Method.Body
		}
	case *js.Property:
		if m, ok := n.Value.(*js.MethodDecl); ok {
			return m, &m.Params, &m.Body
		}
	}
	return nil, nil, nil
}

func paramCountOf(params *js.Params) int {
	n := len(params.List)
	if params.Rest != nil {
		n++
	}
	return n
}

// inParens reports whether the comment is inside node and directly between ( and ).
func (p *printer) inParens(n js.INode, c *comment) bool {
	loc := n.Location()
	if c.Start >= loc.End || c.End <= loc.Start {
		return false
	}
	t := p.strippedText()
	return strings.HasSuffix(strings.TrimRight(string(t[:c.Start]), " \t\r\n"), "(") &&
		strings.HasPrefix(strings.TrimLeft(string(t[c.End:]), " \t\r\n"), ")")
}

func (p *printer) handleCommentInEmptyParens(ctx *commentContext) bool {
	if ctx.enclosing == nil {
		return false
	}
	switch n := ctx.enclosing.(type) {
	case *js.CallExpr:
		if len(n.Args.List) == 0 && p.inParens(n, ctx.c) {
			return p.addDangling(n, ctx.c, "")
		}
	case *js.NewExpr:
		if (n.Args == nil || len(n.Args.List) == 0) && p.inParens(n, ctx.c) {
			return p.addDangling(n, ctx.c, "")
		}
	}
	if fn, params, _ := functionParts(ctx.enclosing); fn != nil && paramCountOf(params) == 0 && p.inParens(fn, ctx.c) {
		return p.addDangling(fn, ctx.c, "")
	}
	return false
}

func (p *printer) handleTypeCastComments(ctx *commentContext) bool {
	if ctx.following != nil && ctx.c.isTypeCast() {
		return p.addLeading(ctx.following, ctx.c)
	}
	return false
}

func (p *printer) handleConditionalExpressionComments(ctx *commentContext) bool {
	sameLine := ctx.preceding != nil && !p.hasNewlineBetween(ctx.preceding.Location().End, ctx.c.Start)
	cond, ok := ctx.enclosing.(*js.CondExpr)
	if ok && (ctx.preceding == nil || !sameLine) && ctx.following != nil {
		if p.opts.CuriousTernaries && ctx.following == firstAttachable(p, cond.Y) &&
			!(ctx.c.block && !strings.Contains(ctx.c.value, "\n")) {
			return p.addDangling(cond, ctx.c, "")
		}
		return p.addLeading(ctx.following, ctx.c)
	}
	return false
}

// handleNestedConditionalExpressionComments makes a comment before a nested conditional
// expression dangle on the enclosing one, in the curious style.
func (p *printer) handleNestedConditionalExpressionComments(ctx *commentContext) bool {
	if !p.opts.CuriousTernaries {
		return false
	}
	if _, ok := ctx.enclosing.(*js.CondExpr); !ok {
		return false
	}
	if _, ok := ctx.following.(*js.CondExpr); ok {
		return p.addDangling(ctx.enclosing, ctx.c, "")
	}
	return false
}

// isParam reports whether n can be a function parameter.
func isParam(n js.INode) bool {
	switch n.(type) {
	case *js.BindingElement, *js.Var, *js.BindingObject, *js.BindingArray:
		return true
	}
	return false
}

func (p *printer) handleLastFunctionParameterComments(ctx *commentContext) bool {
	fn, _, body := functionParts(ctx.enclosing)
	if fn == nil {
		return false
	}
	if isParam(ctx.preceding) && p.nextChar(ctx.c.End) == ')' {
		return p.addTrailing(ctx.preceding, ctx.c)
	}
	// A comment between the parameters and the body.
	if !ctx.c.block && body != nil && ctx.following == js.INode(body) {
		if p.skipSpaceAndComments(ctx.c.End) == body.Start {
			return p.addBlockFirst(body, ctx.c)
		}
	}
	return false
}

func (p *printer) handleMemberExpressionComments(ctx *commentContext) bool {
	if d, ok := ctx.enclosing.(*js.DotExpr); ok && ctx.following != nil && ctx.following == js.INode(d.Y) {
		return p.addLeading(d, ctx.c)
	}
	return false
}

func (p *printer) handleIfStatementComments(ctx *commentContext) bool {
	n, ok := ctx.enclosing.(*js.IfStmt)
	if !ok || ctx.following == nil {
		return false
	}
	// if (a /* comment */) {}
	if p.nextChar(ctx.c.End) == ')' {
		if ctx.preceding == nil {
			return false
		}
		return p.addTrailing(ctx.preceding, ctx.c)
	}
	if ctx.following == js.INode(n.Body) {
		return p.addLeading(ctx.following, ctx.c)
	}
	if n.Else != nil && ctx.preceding == js.INode(n.Body) && ctx.following == js.INode(n.Else) {
		elseIndex := p.indexAfter("else", n.Body.Location().End)
		if elseIndex >= 0 && ctx.c.Start >= elseIndex {
			return p.addLeading(ctx.following, ctx.c)
		}
		_, isBlock := n.Body.(*js.BlockStmt)
		if !isBlock && p.isSingleLineComment(ctx.c) && !p.hasNewlineBetween(ctx.preceding.Location().End, ctx.c.Start) {
			return p.addTrailing(ctx.preceding, ctx.c)
		}
		return p.addDangling(n, ctx.c, "")
	}
	return false
}

func (p *printer) handleWhileLikeComments(ctx *commentContext) bool {
	var body js.IStmt
	switch n := ctx.enclosing.(type) {
	case *js.WhileStmt:
		body = n.Body
	case *js.WithStmt:
		body = n.Body
	default:
		return false
	}
	if ctx.following == nil {
		return false
	}
	if p.nextChar(ctx.c.End) == ')' {
		if ctx.preceding == nil {
			return false
		}
		return p.addTrailing(ctx.preceding, ctx.c)
	}
	if ctx.following == js.INode(body) {
		return p.addLeading(ctx.following, ctx.c)
	}
	return false
}

func (p *printer) handleSwitchStatementComments(ctx *commentContext) bool {
	n, ok := ctx.enclosing.(*js.SwitchStmt)
	if !ok || len(n.List) != 0 || ctx.following != nil || ctx.preceding != js.INode(n.Init) {
		return false
	}
	if p.nextChar(ctx.c.End) == '}' {
		return p.addDangling(n, ctx.c, "")
	}
	return false
}

func (p *printer) handleTryStatementComments(ctx *commentContext) bool {
	n, ok := ctx.enclosing.(*js.TryStmt)
	if !ok || ctx.following == nil {
		return false
	}
	// Between the catch binding and its body.
	if n.Binding != nil && ctx.preceding == js.INode(n.Binding) {
		return p.addTrailing(ctx.preceding, ctx.c)
	}
	if b, ok := ctx.following.(*js.BlockStmt); ok {
		return p.addBlockFirst(b, ctx.c)
	}
	return false
}

// classBodyStart returns the offset of the { of the class body.
func (p *printer) classBodyStart(n *js.ClassDecl) int {
	start := n.Start
	if n.Extends != nil {
		start = n.Extends.Location().End
	} else if n.Name != nil {
		start = n.Name.End
	}
	return p.indexAfter("{", start)
}

func (p *printer) handleClassComments(ctx *commentContext) bool {
	n, ok := ctx.enclosing.(*js.ClassDecl)
	if !ok {
		return false
	}
	brace := p.classBodyStart(n)
	if ctx.c.Start > brace {
		// In the class body.
		if ctx.following == nil && ctx.preceding != nil && !isClassElement(ctx.preceding) {
			return p.addDangling(n, ctx.c, "body")
		}
		return false
	}
	// Before the body: move it into the body.
	if ctx.following != nil && isClassElement(ctx.following) {
		return p.addLeading(ctx.following, ctx.c)
	}
	if ctx.following == nil {
		return p.addDangling(n, ctx.c, "body")
	}
	// Do not put comments between the name and extends after extends.
	if ctx.preceding != nil && ctx.preceding == js.INode(n.Name) && ctx.following == js.INode(n.Extends) {
		return p.addTrailing(ctx.preceding, ctx.c)
	}
	return false
}

func isClassElement(n js.INode) bool {
	_, ok := n.(*js.ClassElement)
	return ok
}

func (p *printer) handleForXStatementComments(ctx *commentContext) bool {
	var left, right js.IExpr
	var body js.IStmt
	keyword := ""
	switch n := ctx.enclosing.(type) {
	case *js.ForInStmt:
		left, right, body, keyword = n.Init, n.Value, n.Body, "in"
	case *js.ForOfStmt:
		left, right, body, keyword = n.Init, n.Value, n.Body, "of"
	case *js.ForStmt:
		body = n.Body
	default:
		return false
	}
	if keyword != "" && ctx.preceding != nil && ctx.preceding == js.INode(unwrapExpr(left)) && ctx.following == js.INode(unwrapExpr(right)) {
		if i := p.indexAfter(keyword, ctx.preceding.Location().End); i >= 0 && ctx.c.Start > i {
			p.addLeading(ctx.following, ctx.c)
		} else {
			p.addTrailing(ctx.preceding, ctx.c)
		}
		return true
	}
	if ctx.following != nil && ctx.following == js.INode(body) {
		if ctx.c.Start > p.lastIndexBefore(")", body.Location().Start) {
			return p.addLeading(ctx.following, ctx.c)
		}
	}
	return false
}

func (p *printer) handleOnlyComments(ctx *commentContext) bool {
	if len(p.root.List) == 0 || ctx.enclosing == nil && allEmpty(p.root.List) {
		if ctx.last {
			p.addDangling(p.root, ctx.c, "")
		} else {
			p.addLeading(p.root, ctx.c)
		}
		return true
	}
	return false
}

func allEmpty(list []js.IStmt) bool {
	for _, s := range list {
		if _, ok := s.(*js.EmptyStmt); !ok {
			return false
		}
	}
	return true
}

func (p *printer) handleModuleSpecifiersComments(ctx *commentContext) bool {
	if _, ok := ctx.enclosing.(*js.Alias); ok {
		return p.addLeading(ctx.enclosing, ctx.c)
	}
	if _, ok := ctx.preceding.(*js.Alias); ok {
		switch ctx.enclosing.(type) {
		case *js.ImportStmt, *js.ExportStmt:
			if p.hasNewline(ctx.c.End) {
				return p.addTrailing(ctx.preceding, ctx.c)
			}
		}
	}
	return false
}

func (p *printer) handleAssignmentPatternComments(ctx *commentContext) bool {
	if b, ok := ctx.enclosing.(*js.BindingElement); ok && b.Default != nil && !p.isDeclarator(ctx) {
		return p.addLeading(b, ctx.c)
	}
	return false
}

// isDeclarator reports whether the enclosing node is a declarator of a variable declaration.
func (p *printer) isDeclarator(ctx *commentContext) bool {
	if len(ctx.ancestors) < 2 {
		return false
	}
	_, ok := ctx.ancestors[1].(*js.VarDecl)
	return ok
}

// propertyKey returns the key node of a property or class element, as comments attach to it.
func propertyKeyNode(n js.INode) js.INode {
	var name *js.PropertyName
	switch n := n.(type) {
	case *js.Property:
		name = n.Name
	case *js.ClassElement:
		if n.Method != nil {
			if n.Method.Name.Private != nil {
				return n.Method.Name.Private
			}
			name = &n.Method.Name.PropertyName
		} else if n.StaticBlock == nil {
			if n.Name.Private != nil {
				return n.Name.Private
			}
			name = &n.Name.PropertyName
		}
	}
	if name == nil {
		return nil
	}
	if name.Computed != nil {
		return unwrap(name.Computed)
	}
	return &name.Literal
}

func (p *printer) handleMethodNameComments(ctx *commentContext) bool {
	// { fn /* comment */ () {} }
	if ctx.enclosing != nil && ctx.preceding != nil && p.nextChar(ctx.c.End) == '(' {
		if _, ok := ctx.enclosing.(*js.Property); ok && propertyKeyNode(ctx.enclosing) == ctx.preceding &&
			p.nextChar(ctx.preceding.Location().End) != ':' {
			return p.addTrailing(ctx.preceding, ctx.c)
		}
	}
	if _, ok := ctx.enclosing.(*js.ClassElement); ok && ctx.following == nil && ctx.placement == "remaining" {
		if p.nextChar(ctx.c.End) == '(' && ctx.preceding != nil {
			return p.addTrailing(ctx.preceding, ctx.c)
		}
		return p.addTrailing(ctx.enclosing, ctx.c)
	}
	return false
}

func (p *printer) handleFunctionNameComments(ctx *commentContext) bool {
	if p.nextChar(ctx.c.End) != '(' {
		return false
	}
	if fn, _, _ := functionParts(ctx.enclosing); fn != nil && ctx.preceding != nil {
		if _, isArrow := fn.(*js.ArrowFunc); !isArrow {
			return p.addTrailing(ctx.preceding, ctx.c)
		}
	}
	return false
}

func (p *printer) handleCommentAfterArrowParams(ctx *commentContext) bool {
	if _, ok := ctx.enclosing.(*js.ArrowFunc); !ok {
		return false
	}
	i := p.skipSpaceAndComments(ctx.c.End)
	if i+1 < len(p.src) && p.src[i] == '=' && p.src[i+1] == '>' {
		return p.addDangling(ctx.enclosing, ctx.c, "commentBeforeArrow")
	}
	return false
}

func (p *printer) handleLabeledStatementComments(ctx *commentContext) bool {
	if _, ok := ctx.enclosing.(*js.LabelledStmt); ok {
		return p.addLeading(ctx.enclosing, ctx.c)
	}
	return false
}

func (p *printer) handleCallExpressionComments(ctx *commentContext) bool {
	var callee js.IExpr
	var args []js.Arg
	switch n := ctx.enclosing.(type) {
	case *js.CallExpr:
		callee, args = n.X, n.Args.List
	case *js.NewExpr:
		callee = n.X
		if n.Args != nil {
			args = n.Args.List
		}
	default:
		return false
	}
	if len(args) == 0 || ctx.preceding == nil || ctx.preceding != js.INode(unwrapExpr(callee)) {
		return false
	}
	open := p.indexAfter("(", callee.Location().End)
	if open < 0 || ctx.c.Start < open || ctx.c.End > ctx.enclosing.Location().End {
		return false
	}
	return p.addLeading(firstAttachable(p, &args[0]), ctx.c)
}

// firstAttachable returns n, or the first node inside it that comments attach to.
func firstAttachable(p *printer, n js.INode) js.INode {
	for !p.canAttach(n) {
		children := p.commentChildren(n)
		if len(children) == 0 {
			return n
		}
		n = children[0]
	}
	return n
}

func (p *printer) handlePropertyComments(ctx *commentContext) bool {
	switch ctx.enclosing.(type) {
	case *js.Property, *js.BindingObjectItem:
		return p.addLeading(ctx.enclosing, ctx.c)
	}
	return false
}

func (p *printer) handleAssignmentLikeComments(ctx *commentContext) bool {
	assignmentLike := false
	switch n := ctx.enclosing.(type) {
	case *js.BinaryExpr:
		assignmentLike = isAssignment(n.Op)
	case *js.BindingElement:
		assignmentLike = p.isDeclarator(ctx)
	}
	if !assignmentLike || ctx.following == nil || ctx.placement != "endOfLine" {
		return false
	}
	complex := false
	switch f := ctx.following.(type) {
	case *js.ObjectExpr, *js.ArrayExpr, *js.TemplateExpr:
		complex = true
	case *js.GroupExpr:
		_ = f
	}
	if complex || ctx.c.block {
		return p.addLeading(ctx.following, ctx.c)
	}
	return false
}

func (p *printer) handleSwitchDefaultCaseComments(ctx *commentContext) bool {
	n, ok := ctx.enclosing.(*js.CaseClause)
	if !ok || n.Cond != nil || ctx.following == nil || len(n.List) == 0 || ctx.following != js.INode(n.List[0]) {
		return false
	}
	if b, ok := ctx.following.(*js.BlockStmt); ok && !ctx.c.block {
		return p.addBlockFirst(b, ctx.c)
	}
	return p.addDangling(n, ctx.c, "")
}

func (p *printer) handleLastBinaryOperatorOperand(ctx *commentContext) bool {
	u, ok := ctx.enclosing.(*js.UnaryExpr)
	if !ok || ctx.following != nil {
		return false
	}
	b, ok := ctx.preceding.(*js.BinaryExpr)
	if !ok || isAssignment(b.Op) {
		return false
	}
	right := unwrap(b.Y)
	if p.hasNewlineBetween(u.X.Location().Start, right.Location().Start) && p.isSingleLineComment(ctx.c) &&
		!p.hasNewlineBetween(right.Location().Start, ctx.c.Start) {
		return p.addTrailing(right, ctx.c)
	}
	return false
}

func (p *printer) handleArrowExpressionComments(ctx *commentContext) bool {
	a, ok := ctx.enclosing.(*js.ArrowFunc)
	if !ok || ctx.following == nil || ctx.preceding == nil {
		return false
	}
	var body js.INode = a.Body
	if a.Body == nil {
		body = a.Expr
	}
	arrow := p.lastIndexBefore("=>", body.Location().Start)
	if !(ctx.c.End < arrow) {
		return p.addToPossibleBlock(ctx.following, ctx.c)
	}
	return false
}

func (p *printer) handleParenthesizedExpressionTrailingComment(ctx *commentContext) bool {
	if ctx.following != nil || ctx.enclosing == nil || ctx.preceding == nil {
		return false
	}
	if s, ok := ctx.enclosing.(*js.ExprStmt); ok && js.INode(unwrapExpr(s.Value)) == ctx.preceding {
		return p.addTrailing(s, ctx.c)
	}
	precedingAssign := false
	if b, ok := ctx.preceding.(*js.BinaryExpr); ok && isAssignment(b.Op) {
		precedingAssign = true
	}
	_, precedingArrow := ctx.preceding.(*js.ArrowFunc)
	enclosingAssign, isEnclosingRight := false, false
	if b, ok := ctx.enclosing.(*js.BinaryExpr); ok && isAssignment(b.Op) {
		enclosingAssign = true
		isEnclosingRight = js.INode(unwrapExpr(b.Y)) == ctx.preceding
	}
	a, enclosingArrow := ctx.enclosing.(*js.ArrowFunc)
	isArrowBody := enclosingArrow && a.Expr != nil && js.INode(unwrapExpr(a.Expr)) == ctx.preceding
	if precedingAssign && enclosingAssign && isEnclosingRight || precedingArrow && isArrowBody {
		if s := enclosingAssignmentChainStatement(ctx.enclosing, ctx.ancestors[1:]); s != nil {
			return p.addTrailing(s, ctx.c)
		}
	}
	seq, isSeq := ctx.preceding.(*js.CommaExpr)
	if isSeq || precedingAssign {
		match := isArrowBody || enclosingAssign && isEnclosingRight
		switch n := ctx.enclosing.(type) {
		case *js.BindingElement:
			match = p.isDeclarator(ctx) && js.INode(unwrapExpr(n.Default)) == ctx.preceding
		case *js.ReturnStmt:
			match = js.INode(unwrapExpr(n.Value)) == ctx.preceding
		}
		if match {
			if isSeq {
				return p.addTrailing(unwrap(seq.List[len(seq.List)-1]), ctx.c)
			}
			return p.addTrailing(unwrap(ctx.preceding.(*js.BinaryExpr).Y), ctx.c)
		}
	}
	return false
}

// enclosingAssignmentChainStatement returns the expression statement of a chain of
// assignments and arrow functions that ends with n, or nil.
func enclosingAssignmentChainStatement(n js.INode, ancestors []js.INode) js.INode {
	child := n
	for _, anc := range ancestors {
		if b, ok := anc.(*js.BinaryExpr); ok && isAssignment(b.Op) && js.INode(unwrapExpr(b.Y)) == child {
			child = anc
			continue
		}
		if a, ok := anc.(*js.ArrowFunc); ok && a.Expr != nil && js.INode(unwrapExpr(a.Expr)) == child {
			child = anc
			continue
		}
		if s, ok := anc.(*js.ExprStmt); ok && js.INode(unwrapExpr(s.Value)) == child {
			return s
		}
		return nil
	}
	return nil
}

func (p *printer) handleSequenceExpressionLeadingComment(ctx *commentContext) bool {
	if s, ok := ctx.enclosing.(*js.CommaExpr); ok && ctx.preceding == nil && ctx.following != nil &&
		ctx.following == js.INode(unwrap(s.List[0])) {
		return p.addLeading(s, ctx.c)
	}
	return false
}
