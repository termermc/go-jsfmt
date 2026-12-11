package printer

import (
	"strings"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// ternary prints a conditional expression, as Prettier's printTernaryOld, which Prettier uses
// unless experimentalTernaries is set:
//
//	test
//	  ? consequent
//	  : alternate
func (p *printer) ternary(n *js.CondExpr) doc.Doc {
	if p.opts.CuriousTernaries {
		return p.curiousTernary(n)
	}
	parent, key := p.parent(0)
	_, parentIsCond := parent.(*js.CondExpr)
	isParentTest := parentIsCond && key == "test"
	forceNoIndent := parentIsCond && !isParentTest

	// The first ancestor that is not a conditional expression reached through a branch.
	var firstNonCond js.INode
	for i := 0; ; i++ {
		anc, k := p.parent(i)
		if _, ok := anc.(*js.CondExpr); !ok || k == "test" {
			firstNonCond = anc
			break
		}
	}

	branch := func(e js.IExpr, key string) doc.Doc {
		if p.opts.UseTabs {
			return indent(p.print(e, key))
		}
		return align(2, p.print(e, key))
	}
	_, consequentIsCond := unwrap(n.X).(*js.CondExpr)
	var open, close doc.Doc = txt(""), txt("")
	if consequentIsCond {
		open, close = ifBreak(txt(""), txt("(")), ifBreak(txt(""), txt(")"))
	}
	part := cat(line, txt("? "), open, branch(n.X, "consequent"), close, line, txt(": "), branch(n.Y, "alternate"))

	var parts doc.Doc = part
	if parentIsCond && key == "consequent" {
		if p.opts.UseTabs {
			parts = doc.Align{Kind: doc.AlignDedent, Contents: indent(part)}
		} else {
			parts = align(max(0, p.opts.TabWidth-2), part)
		}
	}

	test := p.print(n.Cond, "test")
	if parentIsCond && key == "alternate" {
		test = align(2, test)
	}

	_, breakClosingParen := parent.(*js.DotExpr)
	shouldExtraIndent := p.shouldExtraIndentTernary()

	contents := doc.Concat{test}
	if forceNoIndent {
		contents = append(contents, parts)
	} else {
		contents = append(contents, indent(parts))
	}
	if breakClosingParen && !shouldExtraIndent {
		contents = append(contents, softline)
	}
	var result doc.Doc = contents
	if parent == firstNonCond {
		result = group(contents)
	}
	if isParentTest || shouldExtraIndent {
		return group(indent(softline, result), softline)
	}
	return result
}

// shouldExtraIndentTernary reports whether the conditional expression being printed starts a
// member chain or call that is the value of an assignment, declarator, return, throw, unary,
// yield or await, as in
//
//	const x = (
//	  a ? b : c
//	).method();
func (p *printer) shouldExtraIndentTernary() bool {
	node, _ := p.node()
	child := node
	var parent js.INode
	var childKey string
	for i := 0; parent == nil; i++ {
		anc, key := p.parent(i)
		if anc == nil {
			return false
		}
		switch a := anc.(type) {
		case *js.CallExpr:
			if key == "callee" {
				child = a
				continue
			}
		case *js.DotExpr, *js.IndexExpr:
			if key == "object" {
				child = a
				continue
			}
		case *js.NewExpr:
			if key == "callee" {
				child = a
				parent, childKey = p.parent(i + 1)
				continue
			}
		}
		parent, childKey = anc, key
	}
	if child == node {
		return false
	}
	switch a := parent.(type) {
	case *js.BinaryExpr:
		return isAssignment(a.Op) && childKey == "right"
	case *js.BindingElement:
		return childKey == "init"
	case *js.ReturnStmt, *js.ThrowStmt, *js.UnaryExpr, *js.YieldExpr:
		return true
	}
	return false
}

// curiousTernary prints a conditional expression in the curious style, as Prettier's
// printTernary with experimentalTernaries:
//
//	test ?
//	  consequent
//	: alternate
func (p *printer) curiousTernary(n *js.CondExpr) doc.Doc {
	parent, key := p.parent(0)
	_, isParentTernary := parent.(*js.CondExpr)
	isInAlternate := isParentTernary && key == "alternate"
	_, isConsequentTernary := unwrap(n.X).(*js.CondExpr)
	_, isAlternateTernary := unwrap(n.Y).(*js.CondExpr)
	isInChain := isAlternateTernary || isInAlternate
	isBigTabs := p.opts.TabWidth > 2 || p.opts.UseTabs

	// The first ancestor that is not a conditional expression reached through a branch.
	var firstNonCond js.INode
	for i := 0; ; i++ {
		anc, k := p.parent(i)
		if _, ok := anc.(*js.CondExpr); !ok || k == "test" {
			firstNonCond = anc
			break
		}
	}

	isOnSameLineAsAssignment := false
	if l := p.assignmentLayout(); l != layoutNone && l != layoutBreakAfterOperator {
		switch parent := parent.(type) {
		case *js.BinaryExpr:
			isOnSameLineAsAssignment = isAssignment(parent.Op)
		case *js.BindingElement, *js.ClassElement, *js.Field, *js.Property:
			isOnSameLineAsAssignment = true
		}
	}
	isOnSameLineAsReturn := false
	switch parent.(type) {
	case *js.ReturnStmt, *js.ThrowStmt:
		isOnSameLineAsReturn = !isConsequentTernary && !isAlternateTernary
	}

	shouldExtraIndent := p.shouldExtraIndentTernary()
	breakClosingParen := false
	if _, ok := parent.(*js.DotExpr); ok {
		breakClosingParen = true
	}

	fillTab := ""
	if isBigTabs {
		if p.opts.UseTabs {
			fillTab = "\t"
		} else {
			fillTab = strings.Repeat(" ", p.opts.TabWidth-1)
		}
	}

	// A whole chain of conditional expressions breaks if any of them breaks.
	multilineBlock := func(c *comment) bool { return c.block && strings.Contains(c.value, "\n") }
	shouldBreak := p.hasCommentFn(n.Cond, 0, multilineBlock) || p.hasCommentFn(n.X, 0, multilineBlock) ||
		p.hasCommentFn(n.Y, 0, multilineBlock) || isConsequentTernary || isAlternateTernary

	// const result = foo != null ? foo : (
	//   some + long + expression
	// );
	tryToParenthesizeAlternate := !isInChain && !isParentTernary &&
		p.isLoneShortArgument(n.X) && isSimpleExpressionByNodeCount(n.Cond, 3)

	shouldGroupTestAndConsequent := isInChain || isInAlternate ||
		isParentTernary && isSimpleExpressionByNodeCount(n.Cond, 1) || tryToParenthesizeAlternate

	var alternateComments doc.Concat
	if d := p.danglingComments(unwrap(n.Cond), danglingOpts{}); d != nil {
		alternateComments = append(alternateComments, d)
	}
	if d := p.danglingComments(n, danglingOpts{}); d != nil {
		alternateComments = append(alternateComments, d)
	}

	testID, consequentID, testAndConsequentID := p.newID(), p.newID(), p.newID()

	printedTest := doc.Concat{wrapInParens(p.print(n.Cond, "test"))}
	if _, ok := unwrap(n.Cond).(*js.CondExpr); ok {
		printedTest = append(printedTest, doc.BreakParent{})
	}
	testWithQuestionMark := &doc.Group{Contents: cat(printedTest, txt(" ?")), ID: testID}

	var consequentLine doc.Doc = line
	if isConsequentTernary {
		consequentLine = hardline
	}
	consequent := indent(consequentLine, p.print(n.X, "consequent"))

	var testAndConsequent doc.Doc
	if shouldGroupTestAndConsequent {
		var c doc.Doc = consequent
		if !isInChain {
			// If the test breaks, also break the consequent.
			c = doc.IfBreak{Break: consequent, Flat: &doc.Group{Contents: consequent, ID: consequentID}, GroupID: testID}
		}
		testAndConsequent = &doc.Group{Contents: cat(testWithQuestionMark, c), ID: testAndConsequentID}
	} else {
		testAndConsequent = cat(testWithQuestionMark, consequent)
	}

	printedAlternate := p.print(n.Y, "alternate")
	alternate := printedAlternate
	if tryToParenthesizeAlternate {
		alternate = doc.IfBreak{
			Break:   printedAlternate,
			Flat:    doc.Align{Kind: doc.AlignDedent, Contents: wrapInParens(printedAlternate)},
			GroupID: testAndConsequentID,
		}
	}

	parts := doc.Concat{testAndConsequent}
	switch {
	case len(alternateComments) > 0:
		parts = append(parts, indent(hardline, alternateComments), hardline)
	case isAlternateTernary:
		parts = append(parts, hardline)
	case tryToParenthesizeAlternate:
		parts = append(parts, doc.IfBreak{Break: line, Flat: txt(" "), GroupID: testAndConsequentID})
	default:
		parts = append(parts, line)
	}
	parts = append(parts, txt(":"))
	switch {
	case isAlternateTernary || !isBigTabs:
		parts = append(parts, txt(" "))
	case shouldGroupTestAndConsequent:
		inner := txt(fillTab)
		if isInChain || tryToParenthesizeAlternate {
			inner = txt(" ")
		}
		parts = append(parts, doc.IfBreak{
			Break:   txt(fillTab),
			Flat:    ifBreak(inner, txt(" ")),
			GroupID: testAndConsequentID,
		})
	default:
		parts = append(parts, ifBreak(txt(fillTab), txt(" ")))
	}
	if isAlternateTernary {
		parts = append(parts, alternate)
	} else {
		parts = append(parts, group(indent(alternate)))
	}
	if breakClosingParen && !shouldExtraIndent {
		parts = append(parts, softline)
	}
	if shouldBreak {
		parts = append(parts, doc.BreakParent{})
	}

	switch {
	case isOnSameLineAsAssignment && !shouldBreak:
		// const foo =
		//   cond ? result : otherwise;
		return group(indent(softline, group(parts)))
	case isOnSameLineAsAssignment || isOnSameLineAsReturn:
		return group(indent(parts))
	case shouldExtraIndent:
		return group(indent(softline, parts))
	case parent == firstNonCond:
		return group(parts)
	}
	return parts
}

// wrapInParens puts d in parentheses on lines of their own if it breaks.
func wrapInParens(d doc.Doc) doc.Doc {
	open := doc.Label{Name: doc.NotAStart, Contents: ifBreak(txt("("), txt(""))}
	return cat(open, indent(softline, d), softline, ifBreak(txt(")"), txt("")))
}

// isSimpleExpressionByNodeCount reports whether e has at most max nodes inside it, counted as
// in Prettier's syntax tree, to gauge its complexity.
func isSimpleExpressionByNodeCount(e js.INode, max int) bool {
	return innerNodeCount(unwrap(e), max) <= max
}

func innerNodeCount(n js.INode, max int) int {
	// Prettier counts the nodes in fields that hold a node, not in those that hold a list.
	switch n := n.(type) {
	case *js.ArrayExpr, *js.ObjectExpr, *js.CommaExpr, *js.BlockStmt, *js.Args, *js.Params:
		return 0
	case *js.TemplateExpr:
		if n.Tag == nil {
			return 0
		}
		return 1 + innerNodeCount(n.Tag, max-1)
	}
	count := 0
	for _, c := range js.Children(n) {
		switch c := c.(type) {
		case *js.Args, *js.Params, *js.ClassElement, *js.TemplatePart:
			continue
		case *js.GroupExpr:
			if !c.TypeCast {
				count += innerNodeCount(c, max-count)
				continue
			}
		}
		count++
		if isPrivateName(c) {
			count++ // a PrivateName holds an Identifier
		}
		count += innerNodeCount(c, max-count)
		if count > max {
			return count
		}
	}
	return count
}

// isPrivateName reports whether n is a private name, #x.
func isPrivateName(n js.INode) bool {
	switch n := n.(type) {
	case *js.Var:
		return len(n.Data) > 0 && n.Data[0] == '#'
	case *js.LiteralExpr:
		return n.TokenType == js.PrivateIdentifierToken
	}
	return false
}
