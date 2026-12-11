package printer

import (
	"pkg.termer.net/jsfmt/internal/js"
)

// needsParens reports whether the node being printed needs parentheses in its position.
func (p *printer) needsParens() bool {
	n, key := p.node()
	parent, _ := p.parent(0)
	if parent == nil {
		return false
	}
	if _, ok := n.(js.IStmt); ok {
		if _, isExpr := n.(js.IExpr); !isExpr {
			return false
		}
	}

	// Expressions at the start of a statement that would be read as something else.
	switch n.(type) {
	case *js.ObjectExpr, *js.FuncDecl, *js.ClassDecl:
		// An object that is the target of a destructuring assignment is a pattern in
		// Prettier's syntax tree; the assignment gets the parentheses instead.
		if _, isObj := n.(*js.ObjectExpr); isObj && p.isPatternPosition() {
			break
		}
		if p.startsStatement(n) {
			return true
		}
	}
	if obj, ok := n.(*js.ObjectExpr); ok {
		if p.startsArrowBody(obj) {
			return true
		}
	}
	if _, ok := parent.(*js.ExprStmt); ok {
		if _, isFunc := n.(*js.FuncDecl); isFunc {
			return true
		}
	}

	// let[ at the start of a statement, and in for-of heads, reads as a declaration.
	if v, ok := n.(*js.Var); ok && string(v.Data) == "let" {
		if key == "object" {
			if _, isIndex := parent.(*js.IndexExpr); isIndex && p.leftmostOfStatement() {
				return true
			}
		}
		if key == "left" {
			if _, isForOf := parent.(*js.ForOfStmt); isForOf {
				return true
			}
		}
	}
	if v, ok := n.(*js.Var); ok && string(v.Data) == "async" && key == "left" {
		if f, isForOf := parent.(*js.ForOfStmt); isForOf && !f.Await {
			return true
		}
	}

	if parent, ok := parent.(*js.ClassDecl); ok && key == "superClass" {
		_ = parent
		switch e := n.(type) {
		case *js.ArrowFunc, *js.CondExpr, *js.NewExpr, *js.ObjectExpr, *js.CommaExpr, *js.YieldExpr:
			return true
		case *js.BinaryExpr:
			return true
		case *js.UnaryExpr:
			return true
		case *js.TemplateExpr:
			return e.Tag != nil
		}
	}
	if _, ok := parent.(*js.ExportStmt); ok && key == "declaration" {
		// export default (function () {})() and the like
		if p.startsWithFunctionOrClass(n) {
			if _, isFunc := n.(*js.FuncDecl); !isFunc {
				if _, isClass := n.(*js.ClassDecl); !isClass {
					return true
				}
			}
		}
	}
	if key == "init" {
		// for (var a = (b in c);;)
		if _, ok := parent.(*js.BindingElement); ok {
			if _, isFor := p.ancestorForInit(); isFor && containsIn(n) {
				return true
			}
		}
	}

	switch n := n.(type) {
	case *js.UnaryExpr:
		switch n.Op {
		case js.AwaitToken:
			return awaitNeedsParens(parent, key)
		case js.PostIncrToken, js.PostDecrToken, js.PreIncrToken, js.PreDecrToken:
			if u, ok := parent.(*js.UnaryExpr); ok && !isPostfix(u.Op) && u.Op != js.AwaitToken {
				return n.Op == js.PreIncrToken && u.Op == js.PosToken || n.Op == js.PreDecrToken && u.Op == js.NegToken
			}
		}
		switch pt := parent.(type) {
		case *js.UnaryExpr:
			if isPostfix(pt.Op) {
				return true
			}
			return n.Op == pt.Op && (n.Op == js.PosToken || n.Op == js.NegToken) && !isPostfix(n.Op)
		case *js.DotExpr, *js.IndexExpr:
			return key == "object"
		case *js.TemplateExpr:
			return key == "tag"
		case *js.CallExpr, *js.NewExpr:
			return key == "callee"
		case *js.BinaryExpr:
			if key == "left" && (pt.Op == js.InToken || pt.Op == js.InstanceofToken) {
				return true
			}
			return key == "left" && pt.Op == js.ExpToken
		}
		return false

	case *js.BinaryExpr:
		if isAssignment(n.Op) {
			return p.assignmentNeedsParens(n, parent, key)
		}
		if u, ok := parent.(*js.UnaryExpr); ok && isPostfix(u.Op) {
			return true
		}
		if n.Op == js.InToken && p.inForInit() {
			return true
		}
		switch pt := parent.(type) {
		case *js.CondExpr:
			return n.Op == js.NullishToken // a ? (b ?? c) : d, for clarity
		case *js.CallExpr, *js.NewExpr:
			return key == "callee"
		case *js.ClassDecl:
			return key == "superClass"
		case *js.TemplateExpr:
			return key == "tag"
		case *js.UnaryExpr:
			// A unary operator adds parentheses around an operand with comments.
			return !p.hasComment(n, 0) || pt.Op == js.PreIncrToken || pt.Op == js.PreDecrToken || pt.Op == js.AwaitToken
		case *js.Element, *js.Arg, *js.Property:
			return key == "argument" // spread
		case *js.DotExpr, *js.IndexExpr:
			return key == "object"
		case *js.BinaryExpr:
			if isAssignment(pt.Op) {
				return false
			}
			// Different logical operators get parentheses for clarity, or because ?? cannot be
			// mixed with && or || without them. The same operator nested on the right is
			// flattened: a && (b && c) is a && b && c, as Prettier's parser rebalances it.
			if isLogical(n.Op) && isLogical(pt.Op) {
				return pt.Op != n.Op
			}
			po, pp, np := pt.Op, precedence(pt.Op), precedence(n.Op)
			switch {
			case pp > np:
				return true
			case key == "right" && pp == np:
				return true
			case pp == np && !shouldFlatten(po, n.Op):
				return true
			case pp < np && n.Op == js.ModToken && (po == js.AddToken || po == js.SubToken):
				return true
			case isBitwise(po):
				return true
			}
			return false
		}
		return false

	case *js.CommaExpr:
		// Prettier errs on the side of parentheses, except in the head of a for loop.
		_, inFor := parent.(*js.ForStmt)
		return !inFor

	case *js.YieldExpr:
		if u, ok := parent.(*js.UnaryExpr); ok && u.Op == js.AwaitToken {
			return true
		}
		return awaitNeedsParens(parent, key)

	case *js.CondExpr:
		switch pt := parent.(type) {
		case *js.TemplateExpr:
			return key == "tag"
		case *js.UnaryExpr, *js.BinaryExpr:
			if b, ok := pt.(*js.BinaryExpr); ok && isAssignment(b.Op) {
				return false
			}
			return true
		case *js.Element, *js.Arg, *js.Property:
			return key == "argument"
		case *js.CallExpr, *js.NewExpr:
			return key == "callee"
		case *js.CondExpr:
			if p.opts.CuriousTernaries {
				return false
			}
			return key == "test"
		case *js.DotExpr, *js.IndexExpr:
			return key == "object"
		}
		return false

	case *js.FuncDecl:
		switch parent.(type) {
		case *js.CallExpr, *js.NewExpr:
			return key == "callee"
		case *js.TemplateExpr:
			return key == "tag"
		}
		return false

	case *js.ArrowFunc:
		switch pt := parent.(type) {
		case *js.BinaryExpr:
			return !isAssignment(pt.Op) || key == "left"
		case *js.CallExpr, *js.NewExpr:
			return key == "callee"
		case *js.DotExpr, *js.IndexExpr:
			return key == "object"
		case *js.TemplateExpr:
			return key == "tag"
		case *js.UnaryExpr:
			return true
		case *js.CondExpr:
			return key == "test"
		}
		return false

	case *js.ClassDecl:
		if _, ok := parent.(*js.NewExpr); ok {
			return key == "callee"
		}
		return false

	case *js.CallExpr, *js.DotExpr, *js.IndexExpr, *js.TemplateExpr:
		if key == "callee" {
			if _, ok := parent.(*js.NewExpr); ok {
				// new (a())(), new (a.b())()
				for e := js.INode(n); ; {
					switch x := unwrap(e).(type) {
					case *js.CallExpr:
						return true
					case *js.DotExpr:
						e = x.X
						continue
					case *js.IndexExpr:
						e = x.X
						continue
					case *js.TemplateExpr:
						if x.Tag != nil {
							e = x.Tag
							continue
						}
					}
					break
				}
			}
		}
		return false

	case *js.LiteralExpr:
		if key == "object" && isNumberToken(n.TokenType) {
			_, ok := parent.(*js.DotExpr)
			return ok
		}
		// A string at the start of a statement would be a directive.
		if n.TokenType == js.StringToken {
			if _, ok := parent.(*js.ExprStmt); ok {
				return true
			}
		}
		return false
	}
	return false
}

func isPostfix(op js.TokenType) bool {
	return op == js.PostIncrToken || op == js.PostDecrToken
}

// awaitNeedsParens reports whether an await or yield expression needs parentheses in parent.
func awaitNeedsParens(parent js.INode, key string) bool {
	switch pt := parent.(type) {
	case *js.TemplateExpr:
		return key == "tag"
	case *js.UnaryExpr:
		return true
	case *js.BinaryExpr:
		if isAssignment(pt.Op) {
			return false
		}
		return true
	case *js.Element, *js.Arg, *js.Property:
		return key == "argument"
	case *js.DotExpr, *js.IndexExpr:
		return key == "object"
	case *js.CallExpr, *js.NewExpr:
		return key == "callee"
	case *js.CondExpr:
		return key == "test"
	}
	return false
}

// assignmentNeedsParens reports whether an assignment needs parentheses, as Prettier's rules:
// it has them everywhere except as a statement, in the head of a for loop, and in a chain
// of assignments.
func (p *printer) assignmentNeedsParens(n *js.BinaryExpr, parent js.INode, key string) bool {
	switch pt := parent.(type) {
	case *js.ForStmt:
		return key != "init" && key != "update"
	case *js.ExprStmt:
		_, isObject := unwrap(n.X).(*js.ObjectExpr)
		return isObject
	case *js.BinaryExpr:
		return !isAssignment(pt.Op)
	case *js.CommaExpr:
		gp, gkey := p.parent(1)
		if _, ok := gp.(*js.ForStmt); ok && (gkey == "init" || gkey == "update") {
			return false
		}
	}
	return true
}

// startsStatement reports whether the node being printed is the leftmost part of an expression
// statement or of an export default declaration.
func (p *printer) startsStatement(n js.INode) bool {
	for i := 0; ; i++ {
		anc, key := p.parent(i)
		switch a := anc.(type) {
		case *js.ExprStmt:
			return true
		case *js.ExportStmt:
			// export default (function () {})(): a bare function or class there is a
			// declaration, so only an expression starting with one needs parentheses.
			_, isObj := n.(*js.ObjectExpr)
			return a.Default && key == "declaration" && !isObj && i > 0
		case nil:
			return false
		}
		if !isLeftmostChild(anc, key) {
			return false
		}
	}
}

// leftmostOfStatement reports whether the node being printed starts an expression statement.
func (p *printer) leftmostOfStatement() bool {
	for i := 0; ; i++ {
		anc, key := p.parent(i)
		if _, ok := anc.(*js.ExprStmt); ok {
			return true
		}
		if anc == nil || !isLeftmostChild(anc, key) {
			return false
		}
	}
}

// startsArrowBody reports whether the object being printed starts the expression body of an
// arrow function, where it would be read as a block.
func (p *printer) startsArrowBody(obj *js.ObjectExpr) bool {
	for i := 0; ; i++ {
		anc, key := p.parent(i)
		if a, ok := anc.(*js.ArrowFunc); ok {
			if key != "body" {
				return false
			}
			switch b := unwrapExpr(a.Expr).(type) {
			case *js.CommaExpr:
				return false
			case *js.BinaryExpr:
				if isAssignment(b.Op) {
					return false
				}
			}
			return true
		}
		if anc == nil || !isLeftmostChild(anc, key) {
			return false
		}
	}
}

// isLeftmostChild reports whether the child in the field key is the leftmost part of n.
func isLeftmostChild(n js.INode, key string) bool {
	switch n := n.(type) {
	case *js.BinaryExpr:
		return key == "left"
	case *js.CondExpr:
		return key == "test"
	case *js.CallExpr, *js.NewExpr:
		_, isNew := n.(*js.NewExpr)
		return key == "callee" && !isNew
	case *js.DotExpr, *js.IndexExpr:
		return key == "object"
	case *js.TemplateExpr:
		return key == "tag"
	case *js.UnaryExpr:
		return key == "argument" && isPostfix(n.Op)
	case *js.CommaExpr:
		return key == "expressions" // only the first is printed with this check in mind
	}
	return false
}

func (p *printer) startsWithFunctionOrClass(n js.INode) bool {
	for {
		switch x := unwrap(n).(type) {
		case *js.FuncDecl, *js.ClassDecl:
			return true
		case *js.CallExpr:
			n = x.X
		case *js.DotExpr:
			n = x.X
		case *js.IndexExpr:
			n = x.X
		case *js.TemplateExpr:
			if x.Tag == nil {
				return false
			}
			n = x.Tag
		case *js.BinaryExpr:
			n = x.X
		case *js.CondExpr:
			n = x.Cond
		case *js.CommaExpr:
			n = x.List[0]
		default:
			return false
		}
	}
}

// inForInit reports whether the node being printed is in the initializer of a for statement,
// where an in operator would be read as for-in.
func (p *printer) inForInit() bool {
	for i := 0; ; i++ {
		anc, key := p.parent(i)
		switch anc.(type) {
		case nil:
			return false
		case *js.ForStmt:
			return key == "init"
		case js.IStmt:
			if _, ok := anc.(*js.VarDecl); !ok {
				return false
			}
		case *js.FuncDecl, *js.ArrowFunc, *js.ClassDecl:
			return false
		}
	}
}

func (p *printer) ancestorForInit() (js.INode, bool) {
	return nil, p.inForInit()
}

func containsIn(n js.INode) bool {
	b, ok := unwrap(n).(*js.BinaryExpr)
	return ok && b.Op == js.InToken
}
