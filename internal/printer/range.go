package printer

import (
	"slices"
	"strings"
	"unicode"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// SourceRange widens the range [start, end) of src to the statements and declarations it
// touches, as Prettier's calculateRange (src/main/range.js): the range is first contracted to
// its first and last characters other than whitespace, then each end is moved to the innermost
// statement around it, and the two statements to siblings. ok is false if there is no statement
// to format.
func SourceRange(src []byte, ast *js.AST, start, end int) (int, int, bool) {
	if end <= start {
		return 0, 0, false
	}
	p := &printer{src: src, childCache: map[js.INode][]js.INode{}}
	p.root = &ast.BlockStmt

	isStatement := func(n, parent js.INode, isStart bool) bool {
		return n != js.INode(p.root) && isSourceElement(n, parent, isStart)
	}
	start, end, allSpace := contractRange(src, start, end)
	startNodes := p.nodeAtOffset(p.root, start, nil, true, isStatement)
	if startNodes == nil {
		return 0, 0, false
	}
	endNodes := startNodes
	if !allSpace {
		endNodes = p.nodeAtOffset(p.root, end, nil, false, isStatement)
		if endNodes == nil {
			return 0, 0, false
		}
	}
	startNode, endNode := p.siblingAncestors(startNodes, endNodes)
	s, e := startNode.Location(), endNode.Location()
	return min(s.Start, e.Start), max(s.End, e.End), true
}

// SourceRangeJSON widens the range [start, end) of a JSON document to the innermost value
// that holds both its ends, as Prettier does for JSON. src and ast are as for Options.JSON. ok
// is false if the range has no value, and whole is true if it is the whole document.
func SourceRangeJSON(src []byte, ast *js.AST, start, end int) (s, e int, whole, ok bool) {
	if end <= start {
		return 0, 0, false, false
	}
	p := &printer{src: src, childCache: map[js.INode][]js.INode{}}
	p.root = &ast.BlockStmt
	isValue := func(n, _ js.INode, _ bool) bool {
		switch n := n.(type) {
		case *js.ObjectExpr, *js.ArrayExpr, *js.UnaryExpr, *js.TemplateExpr:
			return true
		case *js.LiteralExpr:
			return n.TokenType != js.PrivateIdentifierToken
		case *js.BlockStmt:
			return n == p.root
		}
		return false
	}
	start, end, allSpace := contractRange(src, start, end)
	startNodes := p.nodeAtOffset(p.root, start, nil, true, isValue)
	if startNodes == nil {
		return 0, 0, false, false
	}
	endNodes := startNodes
	if !allSpace {
		endNodes = p.nodeAtOffset(p.root, end, nil, false, isValue)
		if endNodes == nil {
			return 0, 0, false, false
		}
	}
	for _, n := range startNodes {
		if !isValue(n, nil, false) || !slices.Contains(endNodes, n) {
			continue
		}
		if n == js.INode(p.root) {
			return 0, 0, true, true
		}
		loc := n.Location()
		return loc.Start, loc.End, false, true
	}
	return 0, 0, true, true
}

// contractRange contracts [start, end) to its first and last characters other than whitespace,
// unless it has only whitespace.
func contractRange(src []byte, start, end int) (int, int, bool) {
	text := string(src[start:end])
	trimmed := strings.TrimLeftFunc(text, isJSSpace)
	if trimmed == "" {
		return start, end, true
	}
	start += len(text) - len(trimmed)
	return start, start + len(strings.TrimRightFunc(trimmed, isJSSpace)), false
}

// isJSSpace reports whether r matches \s in a JavaScript regular expression.
func isJSSpace(r rune) bool {
	return unicode.IsSpace(r) || r == 0xFEFF
}

// nodeAtOffset returns the innermost node that contains offset and for which isElement is
// true, followed by its ancestors, innermost first. A range does not start at the end of a
// node, nor end at its start. isElement gets the node, its parent and isStart.
func (p *printer) nodeAtOffset(n js.INode, offset int, ancestors []js.INode, isStart bool, isElement func(n, parent js.INode, isStart bool) bool) []js.INode {
	loc := n.Location()
	if offset > loc.End || offset < loc.Start || !isStart && offset == loc.Start || isStart && offset == loc.End {
		return nil
	}
	nodes := append([]js.INode{n}, ancestors...)
	for _, c := range p.commentChildren(n) {
		if found := p.nodeAtOffset(c, offset, nodes, isStart, isElement); found != nil {
			return found
		}
	}
	var parent js.INode
	if len(ancestors) > 0 {
		parent = ancestors[0]
	}
	if isElement(n, parent, isStart) {
		return nodes
	}
	return nil
}

// siblingAncestors moves the start and end nodes out to ancestors that are siblings, as
// Prettier's findSiblingAncestors.
func (p *printer) siblingAncestors(startNodes, endNodes []js.INode) (js.INode, js.INode) {
	startNode, endNode := startNodes[0], endNodes[0]
	if startNode == endNode {
		return startNode, endNode
	}
	dropRoot := func(nodes []js.INode) []js.INode {
		for len(nodes) > 0 && nodes[len(nodes)-1] == js.INode(p.root) {
			nodes = nodes[:len(nodes)-1]
		}
		return nodes
	}
	startStart := startNode.Location().Start
	for _, a := range dropRoot(endNodes[1:]) {
		if a.Location().Start < startStart {
			break
		}
		endNode = a
	}
	endEnd := endNode.Location().End
	startAncestors := dropRoot(startNodes[1:])
	for i, a := range startAncestors {
		if a.Location().End > endEnd {
			break
		}
		var parent js.INode
		if i+2 < len(startNodes) {
			parent = startNodes[i+2]
		}
		if isSourceElement(a, parent, false) {
			startNode = a
		}
		if startNode == endNode {
			break
		}
	}
	return startNode, endNode
}

// isSourceElement reports whether n is a statement or declaration, a node of a type whose
// ESTree name ends in Statement or Declaration, or a directive. parent is n's parent, or nil.
// As in Prettier, the declaration that starts a for loop counts only if not forHead.
func isSourceElement(n, parent js.INode, forHead bool) bool {
	switch n := n.(type) {
	case *js.BlockStmt:
		// A static block of a class is a StaticBlock in ESTree.
		if el, ok := parent.(*js.ClassElement); ok && el.StaticBlock == n {
			return false
		}
		return true
	case *js.VarDecl:
		if !forHead {
			return true
		}
		switch parent := parent.(type) {
		case *js.ForStmt:
			return parent.Init != js.IExpr(n)
		case *js.ForInStmt:
			return parent.Init != js.IExpr(n)
		case *js.ForOfStmt:
			return parent.Init != js.IExpr(n)
		}
		return true
	case *js.FuncDecl, *js.ClassDecl:
		// Declarations, not expressions.
		return inStatementPosition(n, parent)
	case *js.ExprStmt, *js.IfStmt, *js.DoWhileStmt, *js.WhileStmt, *js.ForStmt, *js.ForInStmt,
		*js.ForOfStmt, *js.SwitchStmt, *js.BranchStmt, *js.ReturnStmt, *js.WithStmt,
		*js.LabelledStmt, *js.ThrowStmt, *js.TryStmt, *js.DebuggerStmt, *js.ImportStmt,
		*js.ExportStmt, *js.DirectivePrologueStmt, *js.EmptyStmt:
		return true
	}
	return false
}

// inStatementPosition reports whether n is where a statement goes in parent.
func inStatementPosition(n, parent js.INode) bool {
	switch parent := parent.(type) {
	case *js.BlockStmt:
		for _, s := range parent.List {
			if js.INode(s) == n {
				return true
			}
		}
	case *js.ExportStmt:
		return js.INode(parent.Decl) == n
	case *js.LabelledStmt:
		return js.INode(parent.Value) == n
	case *js.IfStmt:
		return js.INode(parent.Body) == n || js.INode(parent.Else) == n
	case *js.WhileStmt:
		return js.INode(parent.Body) == n
	case *js.DoWhileStmt:
		return js.INode(parent.Body) == n
	case *js.ForStmt:
		return js.INode(parent.Body) == n
	case *js.ForInStmt:
		return js.INode(parent.Body) == n
	case *js.ForOfStmt:
		return js.INode(parent.Body) == n
	case *js.WithStmt:
		return js.INode(parent.Body) == n
	}
	return false
}

// addAlignment indents d by size columns from the start of the line, as indentation levels
// and then spaces, as Prettier's addAlignmentToDoc.
func addAlignment(d doc.Doc, size, tabWidth int) doc.Doc {
	for range size / tabWidth {
		d = indent(d)
	}
	d = doc.Align{Kind: doc.AlignWidth, Width: size % tabWidth, Contents: d}
	return doc.Align{Kind: doc.AlignToRoot, Contents: d}
}
