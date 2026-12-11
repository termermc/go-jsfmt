package printer

import (
	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// binaryish prints a binary or logical expression, flattening operators of the same precedence
// into one sequence that breaks before (or after) each operator.
func (p *printer) binaryish(n *js.BinaryExpr) doc.Doc {
	parent, key := p.parent(0)
	grandparent, _ := p.parent(1)
	insideParens := false
	switch parent.(type) {
	case *js.IfStmt, *js.WhileStmt, *js.SwitchStmt, *js.DoWhileStmt:
		insideParens = key != "body"
	}
	parts := p.binaryParts(n, insideParens, false)
	if insideParens {
		return doc.Concat(parts)
	}

	// Break inside the parentheses of callees, unary operands and member objects:
	//   (
	//     a &&
	//     b
	//   ).call()
	_, parentIsUnary := parent.(*js.UnaryExpr)
	_, parentIsDot := parent.(*js.DotExpr)
	if key == "callee" && isCall(parent) || parentIsUnary && !p.hasComment(n, 0) || parentIsDot && key == "object" {
		return group(indent(softline, doc.Concat(parts)), softline)
	}

	shouldNotIndent := false
	switch pt := parent.(type) {
	case *js.ReturnStmt, *js.ThrowStmt, *js.YieldExpr:
		shouldNotIndent = key == "argument"
	case *js.UnaryExpr:
		shouldNotIndent = key == "argument" && !isPostfix(pt.Op) && pt.Op != js.PreIncrToken && pt.Op != js.PreDecrToken
	case *js.ArrowFunc:
		shouldNotIndent = key == "body"
	case *js.ForStmt:
		shouldNotIndent = key != "body"
	case *js.CondExpr:
		switch grandparent.(type) {
		case *js.ReturnStmt, *js.ThrowStmt, *js.CallExpr, *js.NewExpr:
		default:
			shouldNotIndent = true
		}
	case *js.TemplateExpr:
		shouldNotIndent = true
	case *js.CallExpr:
		// Boolean(a || b)
		v, ok := pt.X.(*js.Var)
		shouldNotIndent = key == "arguments" && ok && string(v.Data) == "Boolean" && !pt.Optional && len(pt.Args.List) == 1
	}
	shouldIndentIfInlining := false
	switch pt := parent.(type) {
	case *js.BinaryExpr:
		shouldIndentIfInlining = isAssignment(pt.Op)
	case *js.ClassElement, *js.Property:
		shouldIndentIfInlining = true
	case *js.BindingElement:
		shouldIndentIfInlining = p.isAssignmentOrDeclarator(0)
	}
	if shouldNotIndent || p.isInlineLogical(n) || !p.shouldInlineLogical(n) && shouldIndentIfInlining {
		return group(parts...)
	}
	// Do not indent the head of the chain: indent what follows it.
	head := 1
	for i, part := range parts {
		if _, ok := part.(*doc.Group); ok {
			head = i + 1
			break
		}
	}
	return group(doc.Concat(parts[:head]), indent(doc.Concat(parts[head:])))
}

// isInlineLogical reports whether n is a chain of logical expressions whose right sides are all
// object or array literals that stay on the line of the operator.
func (p *printer) isInlineLogical(n *js.BinaryExpr) bool {
	if !p.shouldInlineLogical(n) {
		return false
	}
	if left, ok := unwrap(n.X).(*js.BinaryExpr); ok && !isAssignment(left.Op) && shouldFlatten(n.Op, left.Op) {
		return p.isInlineLogical(left)
	}
	return true
}

// binaryParts returns the parts of a flattened binary expression.
func (p *printer) binaryParts(n *js.BinaryExpr, insideParens, nested bool) []doc.Doc {
	var parts []doc.Doc
	if left, ok := unwrap(n.X).(*js.BinaryExpr); ok && !isAssignment(left.Op) && shouldFlatten(n.Op, left.Op) && !keepParensNode(n.X) {
		p.stack = append(p.stack, frame{left, "left"})
		parts = p.binaryParts(left, insideParens, true)
		p.stack = p.stack[:len(p.stack)-1]
	} else {
		parts = append(parts, group(p.print(n.X, "left")))
	}

	op := txt(opString(n.Op))
	rightNode := unwrap(n.Y)
	commentBeforeOperator := p.hasLeadingOwnLineComment(rightNode) &&
		!p.hasCommentFn(rightNode, cLeading, func(c *comment) bool { return c.isTypeCast() })
	shouldInline := p.shouldInlineLogical(n)
	var right doc.Doc
	if shouldInline {
		if p.hasLeadingOwnLineComment(unwrap(n.Y)) {
			right = cat(op, indent(line, p.print(n.Y, "right")))
		} else {
			right = cat(op, txt(" "), p.print(n.Y, "right"))
		}
	} else if p.opts.OperatorAtStart {
		// An own-line comment before the right side goes before the operator.
		rightDoc := p.print(n.Y, "right")
		var comment doc.Doc = txt("")
		if commentBeforeOperator {
			comment, rightDoc = splitFirst(rightDoc)
		}
		right = cat(line, comment, op, txt(" "), rightDoc)
	} else {
		right = cat(op, line, p.print(n.Y, "right"))
	}

	parent, _ := p.node()
	parentNode, _ := p.parent(0)
	_ = parent
	// The root binary expression does not need a group: its parent group can break.
	shouldBreak := p.hasComment(unwrap(n.X), cTrailing|cLine)
	shouldGroup := shouldBreak || !(insideParens && isLogical(n.Op)) &&
		!sameKind(parentNode, n) && !sameKindExpr(n.X, n) && !sameKindExpr(n.Y, n)
	if p.opts.OperatorAtStart && !shouldInline && !commentBeforeOperator {
		parts = append(parts, txt(""))
	} else {
		parts = append(parts, txt(" "))
	}
	if shouldGroup {
		parts = append(parts, &doc.Group{Contents: right, Break: shouldBreak})
	} else {
		parts = append(parts, right)
	}
	// A nested operand of the chain is not printed with print, so print its comments here.
	if nested && len(p.comments[n]) > 0 {
		if l := p.leadingComments(n, nil); l != nil {
			parts = append([]doc.Doc{l}, parts...)
		}
		if t := p.trailingComments(n, nil); t != nil {
			parts = append(parts, t)
		}
	}
	return parts
}

// keepParensNode reports whether e is wrapped in parentheses that must stay.
func keepParensNode(e js.IExpr) bool {
	g, ok := e.(*js.GroupExpr)
	return ok && keepParens(g, "left")
}

// sameKind reports whether parent is the same kind of node as n in ESTree terms: both logical
// expressions, or both binary expressions.
func sameKind(parent js.INode, n *js.BinaryExpr) bool {
	b, ok := parent.(*js.BinaryExpr)
	return ok && !isAssignment(b.Op) && isLogical(b.Op) == isLogical(n.Op)
}

func sameKindExpr(e js.IExpr, n *js.BinaryExpr) bool {
	return sameKind(unwrap(e), n)
}

// shouldInlineLogical reports whether the right side of a logical expression is an object or
// array literal that stays on the line of the operator.
func (p *printer) shouldInlineLogical(n *js.BinaryExpr) bool {
	if !isLogical(n.Op) {
		return false
	}
	switch y := unwrap(n.Y).(type) {
	case *js.ObjectExpr:
		return len(y.List) > 0
	case *js.ArrayExpr:
		return len(y.List) > 0
	}
	return false
}

// precedence returns the precedence of a binary operator, higher binding tighter.
func precedence(op js.TokenType) int {
	switch op {
	case js.NullishToken:
		return 1
	case js.OrToken:
		return 2
	case js.AndToken:
		return 3
	case js.BitOrToken:
		return 4
	case js.BitXorToken:
		return 5
	case js.BitAndToken:
		return 6
	case js.EqEqToken, js.NotEqToken, js.EqEqEqToken, js.NotEqEqToken:
		return 7
	case js.LtToken, js.GtToken, js.LtEqToken, js.GtEqToken, js.InToken, js.InstanceofToken:
		return 8
	case js.LtLtToken, js.GtGtToken, js.GtGtGtToken:
		return 9
	case js.AddToken, js.SubToken:
		return 10
	case js.MulToken, js.DivToken, js.ModToken:
		return 11
	case js.ExpToken:
		return 12
	}
	return 0
}

func isEquality(op js.TokenType) bool {
	return op == js.EqEqToken || op == js.NotEqToken || op == js.EqEqEqToken || op == js.NotEqEqToken
}

func isMultiplicative(op js.TokenType) bool {
	return op == js.MulToken || op == js.DivToken || op == js.ModToken
}

func isBitshift(op js.TokenType) bool {
	return op == js.LtLtToken || op == js.GtGtToken || op == js.GtGtGtToken
}

func isBitwise(op js.TokenType) bool {
	return isBitshift(op) || op == js.BitOrToken || op == js.BitXorToken || op == js.BitAndToken
}

// shouldFlatten reports whether a binary expression with operator nodeOp, as the left operand
// of one with parentOp, is printed in the same sequence without parentheses.
func shouldFlatten(parentOp, nodeOp js.TokenType) bool {
	switch {
	case precedence(nodeOp) != precedence(parentOp):
		return false
	case parentOp == js.ExpToken:
		return false
	case isEquality(parentOp) && isEquality(nodeOp):
		return false
	case nodeOp == js.ModToken && isMultiplicative(parentOp) || parentOp == js.ModToken && isMultiplicative(nodeOp):
		return false
	case nodeOp != parentOp && isMultiplicative(nodeOp) && isMultiplicative(parentOp):
		return false
	case isBitshift(parentOp) && isBitshift(nodeOp):
		return false
	}
	return true
}

// splitFirst returns the first part of a concatenation, such as the leading comments that
// withComments puts before a node, and the rest.
func splitFirst(d doc.Doc) (doc.Doc, doc.Doc) {
	switch d := d.(type) {
	case doc.Concat:
		if len(d) > 0 {
			return d[0], d[1:]
		}
	case doc.Label:
		if c, ok := d.Contents.(doc.Concat); ok && len(c) > 0 {
			return c[0], doc.Label{Name: d.Name, Contents: c[1:]}
		}
	}
	return txt(""), d
}
