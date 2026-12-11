package js

// Children returns the direct child nodes of n in source order. Absent children, such as a missing
// else branch, and holes in array literals and array patterns are left out. Nodes stored by value
// in their parent, such as properties or arguments, are returned as pointers into the parent.
//
// For a shorthand property or binding (`{a}`), the key and value are the same source text, so only
// the value is returned.
func Children(n INode) []INode {
	var c []INode
	expr := func(e IExpr) {
		if e != nil {
			c = append(c, e)
		}
	}
	stmt := func(s IStmt) {
		if s != nil {
			c = append(c, s)
		}
	}
	binding := func(b IBinding) {
		if b != nil {
			c = append(c, b)
		}
	}
	v := func(v *Var) {
		if v != nil {
			c = append(c, v)
		}
	}
	lit := func(l *LiteralExpr) {
		if l != nil {
			c = append(c, l)
		}
	}
	block := func(b *BlockStmt) {
		if b != nil {
			c = append(c, b)
		}
	}
	elementName := func(name *ClassElementName) {
		if name.Private != nil {
			c = append(c, name.Private)
		} else {
			c = append(c, &name.PropertyName)
		}
	}

	switch n := n.(type) {
	case *AST:
		for _, s := range n.List {
			stmt(s)
		}
	case *BlockStmt:
		for _, s := range n.List {
			stmt(s)
		}
	case *ExprStmt:
		expr(n.Value)
	case *IfStmt:
		expr(n.Cond)
		stmt(n.Body)
		stmt(n.Else)
	case *DoWhileStmt:
		stmt(n.Body)
		expr(n.Cond)
	case *WhileStmt:
		expr(n.Cond)
		stmt(n.Body)
	case *ForStmt:
		expr(n.Init)
		expr(n.Cond)
		expr(n.Post)
		stmt(n.Body)
	case *ForInStmt:
		expr(n.Init)
		expr(n.Value)
		stmt(n.Body)
	case *ForOfStmt:
		expr(n.Init)
		expr(n.Value)
		stmt(n.Body)
	case *SwitchStmt:
		expr(n.Init)
		for i := range n.List {
			c = append(c, &n.List[i])
		}
	case *CaseClause:
		expr(n.Cond)
		for _, s := range n.List {
			stmt(s)
		}
	case *BranchStmt:
		v(n.Label)
	case *ReturnStmt:
		expr(n.Value)
	case *ThrowStmt:
		expr(n.Value)
	case *WithStmt:
		expr(n.Cond)
		stmt(n.Body)
	case *LabelledStmt:
		v(n.Label)
		stmt(n.Value)
	case *TryStmt:
		block(n.Body)
		binding(n.Binding)
		block(n.Catch)
		block(n.Finally)
	case *ImportStmt:
		v(n.Default)
		for i := range n.List {
			c = append(c, &n.List[i])
		}
		lit(n.Module)
		for i := range n.Attributes {
			c = append(c, &n.Attributes[i])
		}
	case *ImportAttribute:
		lit(n.Key)
		lit(n.Value)
	case *ExportStmt:
		for i := range n.List {
			c = append(c, &n.List[i])
		}
		expr(n.Decl)
		lit(n.Module)
		for i := range n.Attributes {
			c = append(c, &n.Attributes[i])
		}
	case *PropertyName:
		if n.Computed != nil {
			expr(n.Computed)
		} else {
			c = append(c, &n.Literal)
		}
	case *BindingArray:
		for i := range n.List {
			if n.List[i].Binding != nil {
				c = append(c, &n.List[i])
			}
		}
		binding(n.Rest)
	case *BindingObjectItem:
		if n.Key != nil && !n.Shorthand {
			c = append(c, n.Key)
		}
		c = append(c, &n.Value)
	case *BindingObject:
		for i := range n.List {
			c = append(c, &n.List[i])
		}
		v(n.Rest)
	case *BindingElement:
		binding(n.Binding)
		expr(n.Default)
	case *VarDecl:
		for i := range n.List {
			c = append(c, &n.List[i])
		}
	case *Params:
		for i := range n.List {
			c = append(c, &n.List[i])
		}
		binding(n.Rest)
	case *FuncDecl:
		v(n.Name)
		c = append(c, &n.Params, &n.Body)
	case *MethodDecl:
		elementName(&n.Name)
		c = append(c, &n.Params, &n.Body)
	case *Field:
		elementName(&n.Name)
		expr(n.Init)
	case *ClassElement:
		if n.StaticBlock != nil {
			c = append(c, n.StaticBlock)
		} else if n.Method != nil {
			c = append(c, n.Method)
		} else {
			c = append(c, &n.Field)
		}
	case *ClassDecl:
		v(n.Name)
		expr(n.Extends)
		for i := range n.List {
			c = append(c, &n.List[i])
		}
	case *Element:
		expr(n.Value)
	case *ArrayExpr:
		for i := range n.List {
			if n.List[i].Value != nil {
				c = append(c, &n.List[i])
			}
		}
	case *Property:
		if n.Name != nil && !n.Shorthand {
			c = append(c, n.Name)
		}
		expr(n.Value)
		expr(n.Init)
	case *ObjectExpr:
		for i := range n.List {
			c = append(c, &n.List[i])
		}
	case *TemplatePart:
		expr(n.Expr)
	case *TemplateExpr:
		expr(n.Tag)
		for i := range n.List {
			c = append(c, &n.List[i])
		}
	case *GroupExpr:
		expr(n.X)
	case *IndexExpr:
		expr(n.X)
		expr(n.Y)
	case *DotExpr:
		expr(n.X)
		expr(n.Y)
	case *Arg:
		expr(n.Value)
	case *Args:
		for i := range n.List {
			c = append(c, &n.List[i])
		}
	case *NewExpr:
		expr(n.X)
		if n.Args != nil {
			c = append(c, n.Args)
		}
	case *CallExpr:
		expr(n.X)
		c = append(c, &n.Args)
	case *UnaryExpr:
		expr(n.X)
	case *BinaryExpr:
		expr(n.X)
		expr(n.Y)
	case *CondExpr:
		expr(n.Cond)
		expr(n.X)
		expr(n.Y)
	case *YieldExpr:
		expr(n.X)
	case *ArrowFunc:
		c = append(c, &n.Params)
		block(n.Body)
		expr(n.Expr)
	case *CommaExpr:
		for _, e := range n.List {
			expr(e)
		}
	}
	return c
}
