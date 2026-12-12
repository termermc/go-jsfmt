package printer

import (
	"reflect"
	"strings"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// Assignment layouts, as in Prettier's assignment.js.
type layout int

const (
	layoutNone layout = iota
	layoutOnlyLeft
	layoutBreakAfterOperator
	layoutNeverBreakAfterOperator
	layoutFluid
	layoutBreakLHS
	layoutChain
	layoutChainTail
	layoutChainTailArrowChain
)

// assignKind is the kind of assignment-like node.
type assignKind int

const (
	assignExpr       assignKind = iota // a = b
	assignDeclarator                   // let a = b
	assignProperty                     // {a: b}
	assignField                        // class { a = b }
)

func (p *printer) assignment(n *js.BinaryExpr) doc.Doc {
	left := p.print(n.X, "left")
	return p.assignmentLike(n, assignExpr, left, " "+opString(n.Op), n.Y, "right")
}

// assignmentLike prints a node with a left side, an operator and possibly a right side, such
// as an assignment, a variable declarator, an object property or a class field.
func (p *printer) assignmentLike(n js.INode, kind assignKind, left doc.Doc, op string, right js.INode, rightKey string) doc.Doc {
	l := p.chooseLayout(n, kind, left, right)
	var rightDoc doc.Doc
	if !isNilNode(right) {
		savedLayout, savedNode := p.rhsLayout, p.rhsNode
		p.rhsLayout, p.rhsNode = l, nil
		if e, ok := unwrap(right).(js.IExpr); ok {
			p.rhsNode = e
		}
		rightDoc = p.print(right, rightKey)
		p.rhsLayout, p.rhsNode = savedLayout, savedNode
	}
	switch l {
	case layoutBreakAfterOperator:
		return group(group(left), txt(op), group(indent(line, rightDoc)))
	case layoutNeverBreakAfterOperator:
		return group(group(left), txt(op), txt(" "), rightDoc)
	case layoutFluid:
		id := p.newID()
		return group(group(left), txt(op), &doc.Group{Contents: indent(line), ID: id}, doc.LineSuffixBoundary{}, doc.IndentIfBreak{Contents: rightDoc, GroupID: id})
	case layoutBreakLHS:
		return group(left, txt(op), txt(" "), group(rightDoc))
	case layoutChain:
		return cat(group(left), txt(op), line, rightDoc)
	case layoutChainTail:
		return cat(group(left), txt(op), indent(line, rightDoc))
	case layoutChainTailArrowChain:
		return cat(group(left), txt(op), rightDoc)
	}
	return left
}

// assignmentLayout returns the layout of the assignment whose right side is being printed, or
// layoutNone.
func (p *printer) assignmentLayout() layout {
	n, _ := p.node()
	if p.rhsNode != nil && n == js.INode(p.rhsNode) {
		return p.rhsLayout
	}
	return layoutNone
}

func isAssignmentExpr(e js.INode) bool {
	b, ok := unwrap(e).(*js.BinaryExpr)
	return ok && isAssignment(b.Op)
}

// chooseLayout chooses the layout of an assignment-like node n, which is being printed, as
// Prettier's chooseLayout.
func (p *printer) chooseLayout(n js.INode, kind assignKind, left doc.Doc, right js.INode) layout {
	if isNilNode(right) {
		return layoutOnlyLeft
	}
	rightNode := unwrap(right)
	if be, ok := rightNode.(*js.BindingElement); ok && be.Default == nil {
		rightNode = be.Binding
	}
	isTail := !isAssignmentExpr(rightNode)

	// a = b = c: chain formatting, unless it is a statement with only two segments.
	if kind == assignExpr && p.isAssignmentOrDeclarator(0) {
		gp, _ := p.parent(1)
		_, gpIsStmt := gp.(*js.ExprStmt)
		_, gpIsDecl := gp.(*js.VarDecl)
		if !isTail || !gpIsStmt && !gpIsDecl {
			if !isTail {
				return layoutChain
			}
			if a, ok := rightNode.(*js.ArrowFunc); ok && a.Body == nil {
				if _, isArrow := unwrapExpr(a.Expr).(*js.ArrowFunc); isArrow {
					return layoutChainTailArrowChain
				}
			}
			return layoutChainTail
		}
	}
	if !isTail && isAssignmentExpr(rightNode.(*js.BinaryExpr).Y) {
		return layoutBreakAfterOperator // head of a long chain
	}
	if p.hasLeadingOwnLineComment(rightNode) || p.hasCommentFn(rightNode, cLeading, func(c *comment) bool {
		return c.block && indentableLines(c.inner()) != nil
	}) {
		return layoutBreakAfterOperator
	}
	if c, ok := rightNode.(*js.CallExpr); ok {
		if v, ok := c.X.(*js.Var); ok && string(v.Data) == "require" {
			return layoutNeverBreakAfterOperator
		}
	}
	if p.opts.JSON != "" {
		return layoutNeverBreakAfterOperator // a value stays on the line of its key
	}
	canBreakLeft := doc.CanBreak(left)
	if (kind == assignExpr || kind == assignDeclarator) && isComplexDestructuring(n) {
		return layoutBreakLHS
	}
	if _, isArrow := rightNode.(*js.ArrowFunc); kind == assignDeclarator && isArrow && canBreakLeft {
		return layoutBreakLHS
	}
	hasShortKey := kind == assignProperty && p.isShortKey(left)
	if e, ok := rightNode.(js.IExpr); ok && p.shouldBreakAfterOperator(e, rightKey(kind), hasShortKey) {
		return layoutBreakAfterOperator
	}
	if !canBreakLeft {
		if hasShortKey {
			return layoutNeverBreakAfterOperator
		}
		rightExpr, _ := rightNode.(js.IExpr)
		switch exprType(rightExpr) {
		case "TemplateLiteral", "TaggedTemplateExpression", "NumericLiteral", "ClassExpression":
			return layoutNeverBreakAfterOperator
		}
		if l, ok := rightNode.(*js.LiteralExpr); ok && (l.TokenType == js.TrueToken || l.TokenType == js.FalseToken) {
			return layoutNeverBreakAfterOperator
		}
	}
	return layoutFluid
}

// rightKey returns the name of the field of the right side of an assignment-like node.
func rightKey(kind assignKind) string {
	switch kind {
	case assignDeclarator:
		return "init"
	case assignProperty, assignField:
		return "value"
	}
	return "right"
}

// isShortKey reports whether an object property key is short enough that breaking after it
// would not save space.
func (p *printer) isShortKey(key doc.Doc) bool {
	s, ok := flatText(key)
	return ok && doc.StringWidth(s) < p.opts.TabWidth+3
}

// flatText returns the text of a document made only of texts.
func flatText(d doc.Doc) (string, bool) {
	switch d := d.(type) {
	case doc.Text:
		return string(d), true
	case doc.Concat:
		var b strings.Builder
		for _, c := range d {
			s, ok := flatText(c)
			if !ok {
				return "", false
			}
			b.WriteString(s)
		}
		return b.String(), true
	}
	return "", false
}

// isComplexDestructuring reports whether n assigns to an object pattern of more than two
// properties, some of which have a default value or are not shorthand.
func isComplexDestructuring(n js.INode) bool {
	var target js.INode
	switch n := n.(type) {
	case *js.BinaryExpr:
		target = unwrap(n.X)
	case *js.BindingElement:
		target = n.Binding
	}
	switch t := target.(type) {
	case *js.BindingObject:
		if len(t.List)+boolInt(t.Rest != nil) <= 2 {
			return false
		}
		for _, item := range t.List {
			if !item.Shorthand || item.Value.Default != nil {
				return true
			}
		}
	case *js.ObjectExpr:
		if len(t.List) <= 2 {
			return false
		}
		for _, prop := range t.List {
			if prop.Spread {
				continue
			}
			if !prop.Shorthand || prop.Init != nil || isAssignmentExpr(prop.Value) {
				return true
			}
		}
	}
	return false
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// shouldBreakAfterOperator reports whether the right side of an assignment goes on its own
// line when the assignment breaks. The assignment is the node being printed; right is in its
// field key.
func (p *printer) shouldBreakAfterOperator(right js.IExpr, key string, hasShortKey bool) bool {
	switch r := right.(type) {
	case *js.BinaryExpr:
		if !isAssignment(r.Op) && !p.shouldInlineLogical(r) {
			return true
		}
	case *js.CommaExpr:
		return true
	case *js.CondExpr:
		if !p.opts.CuriousTernaries {
			t, ok := unwrap(r.Cond).(*js.BinaryExpr)
			return ok && !isAssignment(t.Op) && !p.shouldInlineLogical(t)
		}
		_, a := unwrap(r.X).(*js.CondExpr)
		_, b := unwrap(r.Y).(*js.CondExpr)
		return a || b
	}
	if hasShortKey {
		return false
	}
	depth := len(p.stack)
	defer func() { p.stack = p.stack[:depth] }()
	node := right
	for {
		if u, ok := node.(*js.UnaryExpr); ok && !isPostfix(u.Op) {
			p.stack = append(p.stack, frame{u, key})
			node, key = unwrapExpr(u.X), "argument"
			continue
		}
		if y, ok := node.(*js.YieldExpr); ok && y.X != nil {
			p.stack = append(p.stack, frame{y, key})
			node, key = unwrapExpr(y.X), "argument"
			continue
		}
		break
	}
	if isStringLiteral(node) {
		return true
	}
	return p.isPoorlyBreakableChain(node, key, false)
}

// isPoorlyBreakableChain reports whether e, in the field key of the node being printed, is a
// short chain of member accesses and calls without arguments, or with one short argument, that
// cannot be broken in a useful way.
func (p *printer) isPoorlyBreakableChain(e js.IExpr, key string, deep bool) bool {
	e = unwrapExpr(e)
	switch n := e.(type) {
	case *js.CallExpr:
		if l, ok := p.print(n, key).(doc.Label); ok && l.Name == "member-chain" {
			return false
		}
		args := n.Args.List
		if len(args) > 1 || len(args) == 1 && (args[0].Rest || !p.isLoneShortArgument(args[0].Value)) {
			return false
		}
		p.stack = append(p.stack, frame{n, key})
		ok := p.isPoorlyBreakableChain(n.X, "callee", true)
		p.stack = p.stack[:len(p.stack)-1]
		return ok
	case *js.DotExpr, *js.IndexExpr:
		var object js.IExpr
		if d, ok := n.(*js.DotExpr); ok {
			object = d.X
		} else {
			object = n.(*js.IndexExpr).X
		}
		p.stack = append(p.stack, frame{n, key})
		ok := p.isPoorlyBreakableChain(object, "object", true)
		p.stack = p.stack[:len(p.stack)-1]
		return ok
	case *js.Var:
		return deep
	case *js.LiteralExpr:
		return deep && n.TokenType == js.ThisToken
	}
	return false
}

// isLoneShortArgument reports whether e is short enough as the only argument of a call to not
// be worth breaking.
func (p *printer) isLoneShortArgument(e js.IExpr) bool {
	threshold := p.opts.PrintWidth / 4
	switch n := unwrapExpr(e).(type) {
	case *js.Var:
		return len(n.Data) <= threshold
	case *js.LiteralExpr:
		switch n.TokenType {
		case js.RegExpToken:
			raw := string(n.Data)
			return len(raw[1:strings.LastIndexByte(raw, '/')]) <= threshold
		case js.StringToken:
			return len(p.str(string(n.Data))) <= threshold
		}
		return true
	case *js.UnaryExpr:
		if isPostfix(n.Op) || n.Op == js.PreIncrToken || n.Op == js.PreDecrToken || n.Op == js.AwaitToken {
			return false
		}
		return p.isLoneShortArgument(n.X)
	case *js.TemplateExpr:
		return n.Tag == nil && len(n.List) == 0 && len(n.Tail) <= threshold && !strings.Contains(string(n.Tail), "\n")
	case *js.CallExpr:
		v, ok := n.X.(*js.Var)
		return ok && len(n.Args.List) == 0 && len(v.Data) <= threshold-2
	}
	return false
}

// isNilNode reports whether n is nil, including a typed nil pointer in an interface.
func isNilNode(n js.INode) bool {
	if n == nil {
		return true
	}
	if e, ok := n.(js.IExpr); ok && e == nil {
		return true
	}
	return reflect.ValueOf(n).Kind() == reflect.Pointer && reflect.ValueOf(n).IsNil()
}
