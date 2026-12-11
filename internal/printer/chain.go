package printer

import (
	"regexp"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// chainNode is a part of a member chain: a call's arguments, a member lookup, or the head of
// the chain.
type chainNode struct {
	node                 js.INode
	printed              doc.Doc
	hasTrailingEmptyLine bool
}

func isCallNode(n js.INode) bool {
	_, ok := n.(*js.CallExpr)
	return ok
}

func isComputedNumber(n js.INode) bool {
	x, ok := n.(*js.IndexExpr)
	if !ok {
		return false
	}
	l, ok := unwrap(x.Y).(*js.LiteralExpr)
	return ok && isNumberToken(l.TokenType)
}

var factoryName = regexp.MustCompile(`^[A-Z]|^[$_]+$`)

// memberChain prints a call whose callee is a member access, such as a.b().c(), breaking the
// chain one call per line when it does not fit. It follows Prettier's printMemberChain.
func (p *printer) memberChain(n *js.CallExpr) doc.Doc {
	_, isExpressionStatement := p.parentOfNode().(*js.ExprStmt)

	shouldInsertEmptyLineAfter := func(node js.INode) bool {
		end := node.Location().End
		i := p.skipSpaceAndComments(end)
		if i < len(p.src) && p.src[i] == ')' {
			return p.isNextLineEmptyAfterIndex(i + 1)
		}
		return p.isNextLineEmpty(end)
	}

	optional := func(b bool) doc.Doc {
		if b {
			return txt("?.")
		}
		return txt("")
	}

	// Collect the parts from the outermost call inward, then reverse them.
	depth := len(p.stack)
	nodes := []chainNode{{node: n, printed: cat(optional(n.Optional), p.callArguments(n.Args.List))}}
	var rec func(e js.IExpr, key string)
	rec = func(e js.IExpr, key string) {
		if g, ok := e.(*js.GroupExpr); ok && !keepParens(g, key) {
			e = unwrapExpr(e)
		}
		switch x := e.(type) {
		case *js.CallExpr:
			if isMemberNode(unwrap(x.X)) || isCallNode(unwrap(x.X)) {
				p.stack = append(p.stack, frame{x, key})
				empty := shouldInsertEmptyLineAfter(x)
				printed := cat(p.withComments(x, cat(optional(x.Optional), p.callArguments(x.Args.List))))
				if empty {
					printed = append(printed, hardline)
				}
				nodes = append(nodes, chainNode{node: x, printed: printed, hasTrailingEmptyLine: empty})
				rec(x.X, "callee")
				return
			}
		case *js.DotExpr, *js.IndexExpr:
			p.stack = append(p.stack, frame{x, key})
			nodes = append(nodes, chainNode{node: x, printed: p.withComments(x, p.memberLookup(x))})
			if d, ok := x.(*js.DotExpr); ok {
				rec(d.X, "object")
			} else {
				rec(x.(*js.IndexExpr).X, "object")
			}
			return
		}
		nodes = append(nodes, chainNode{node: unwrap(e), printed: p.print(e, key)})
	}
	rec(n.X, "callee")
	p.stack = p.stack[:depth]
	for i, j := 0, len(nodes)-1; i < j; i, j = i+1, j-1 {
		nodes[i], nodes[j] = nodes[j], nodes[i]
	}

	// The first group is the head of the chain and the calls and computed lookups right after
	// it: a()()(), this.x.y, a[0]. The other groups are a lookup followed by calls.
	var groups [][]chainNode
	current := []chainNode{nodes[0]}
	i := 1
	for ; i < len(nodes); i++ {
		if isCallNode(nodes[i].node) || isComputedNumber(nodes[i].node) {
			current = append(current, nodes[i])
		} else {
			break
		}
	}
	if !isCallNode(nodes[0].node) {
		for ; i+1 < len(nodes); i++ {
			if isMemberNode(nodes[i].node) && isMemberNode(nodes[i+1].node) {
				current = append(current, nodes[i])
			} else {
				break
			}
		}
	}
	groups = append(groups, current)
	current = nil
	hasSeenCall := false
	for ; i < len(nodes); i++ {
		if hasSeenCall && isMemberNode(nodes[i].node) {
			if isComputedNumber(nodes[i].node) {
				current = append(current, nodes[i])
				continue
			}
			groups = append(groups, current)
			current = nil
			hasSeenCall = false
		}
		if isCallNode(nodes[i].node) {
			hasSeenCall = true
		}
		current = append(current, nodes[i])
		if p.hasComment(nodes[i].node, cTrailing) {
			groups = append(groups, current)
			current = nil
			hasSeenCall = false
		}
	}
	if len(current) > 0 {
		groups = append(groups, current)
	}

	shouldNotWrap := func() bool {
		_, hasComputed := groups[1][0].node.(*js.IndexExpr)
		if len(groups[0]) == 1 {
			if p.hasComment(groups[0][0].node, cTrailing) {
				return false
			}
			switch first := groups[0][0].node.(type) {
			case *js.LiteralExpr:
				return first.TokenType == js.ThisToken
			case *js.Var:
				name := string(first.Data)
				return factoryName.MatchString(name) || isExpressionStatement && len(name) <= p.opts.TabWidth || hasComputed
			}
			return false
		}
		last, ok := groups[0][len(groups[0])-1].node.(*js.DotExpr)
		if !ok {
			return false
		}
		prop, ok := last.Y.(*js.LiteralExpr)
		return ok && (factoryName.MatchString(string(prop.Data)) || hasComputed)
	}
	shouldMerge := len(groups) >= 2 && len(groups[1]) > 0 && !p.hasComment(groups[1][0].node, 0) && shouldNotWrap()

	printGroup := func(g []chainNode) doc.Doc {
		var parts doc.Concat
		for _, c := range g {
			parts = append(parts, c.printed)
		}
		return parts
	}
	printIndentedGroup := func(gs [][]chainNode) doc.Doc {
		if len(gs) == 0 {
			return txt("")
		}
		var docs []doc.Doc
		for _, g := range gs {
			docs = append(docs, printGroup(g))
		}
		return indent(hardline, join(hardline, docs))
	}

	var printedGroups []doc.Doc
	for _, g := range groups {
		printedGroups = append(printedGroups, printGroup(g))
	}
	oneLine := doc.Concat(printedGroups)

	cutoff := 2
	if shouldMerge {
		cutoff = 3
	}
	noTrailingEmptyLine := true
	for _, g := range groups {
		if len(g) > 0 && g[len(g)-1].hasTrailingEmptyLine {
			noTrailingEmptyLine = false
		}
	}
	var flat []chainNode
	for _, g := range groups {
		flat = append(flat, g...)
	}
	nodeHasComment := false
	for i, c := range flat {
		if i > 0 && i < len(flat)-1 && p.hasComment(c.node, cLeading) || i < len(flat)-1 && p.hasComment(c.node, cTrailing) {
			nodeHasComment = true
		}
	}
	if len(groups) > cutoff && len(groups[cutoff]) > 0 && p.hasComment(groups[cutoff][0].node, cLeading) {
		nodeHasComment = true
	}
	if len(groups) <= cutoff && !nodeHasComment && noTrailingEmptyLine {
		if p.isLongCurriedCall() {
			return oneLine
		}
		return group(oneLine)
	}

	mergeIndex := 0
	if shouldMerge {
		mergeIndex = 1
	}
	lastNodeBeforeIndent := groups[mergeIndex][len(groups[mergeIndex])-1].node
	shouldHaveEmptyLineBeforeIndent := !isCallNode(lastNodeBeforeIndent) && shouldInsertEmptyLineAfter(lastNodeBeforeIndent)

	expanded := doc.Concat{printGroup(groups[0])}
	if shouldMerge {
		expanded = append(expanded, printGroup(groups[1]))
	}
	if shouldHaveEmptyLineBeforeIndent {
		expanded = append(expanded, hardline)
	}
	expanded = append(expanded, printIndentedGroup(groups[mergeIndex+1:]))

	var calls []*js.CallExpr
	for _, c := range nodes {
		if call, ok := c.node.(*js.CallExpr); ok {
			calls = append(calls, call)
		}
	}

	lastGroupWillBreakAndOtherCallsHaveFunctionArguments := func() bool {
		lastGroup := groups[len(groups)-1]
		if !isCallNode(lastGroup[len(lastGroup)-1].node) || !doc.WillBreak(printedGroups[len(printedGroups)-1]) {
			return false
		}
		for _, c := range calls[:len(calls)-1] {
			for _, a := range c.Args.List {
				if !a.Rest && isFunctionOrArrow(a.Value) {
					return true
				}
			}
		}
		return false
	}

	complexArgs := false
	if len(calls) > 2 {
		for _, c := range calls {
			for _, a := range c.Args.List {
				if a.Rest || !isSimpleCallArgument(a.Value, 2) {
					complexArgs = true
				}
			}
		}
	}
	earlierGroupBreaks := false
	for _, g := range printedGroups[:len(printedGroups)-1] {
		earlierGroupBreaks = earlierGroupBreaks || doc.WillBreak(g)
	}

	var result doc.Doc
	if nodeHasComment || complexArgs || earlierGroupBreaks || lastGroupWillBreakAndOtherCallsHaveFunctionArguments() {
		result = group(expanded)
	} else {
		var bp doc.Doc = txt("")
		if doc.WillBreak(oneLine) || shouldHaveEmptyLineBeforeIndent {
			bp = doc.BreakParent{}
		}
		result = cat(bp, doc.ConditionalGroup(oneLine, expanded))
	}
	return doc.Label{Name: "member-chain", Contents: result}
}

// skipSpaceAndComments returns the offset of the first character at or after i that is not
// whitespace or part of a comment.
func (p *printer) skipSpaceAndComments(i int) int {
	src := p.src
	for i < len(src) {
		switch {
		case src[i] == ' ' || src[i] == '\t' || src[i] == '\n' || src[i] == '\r':
			i++
		case i+1 < len(src) && src[i] == '/' && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' && src[i] != '\r' {
				i++
			}
		case i+1 < len(src) && src[i] == '/' && src[i+1] == '*':
			j := i + 2
			for j+1 < len(src) && !(src[j] == '*' && src[j+1] == '/') {
				j++
			}
			i = j + 2
		default:
			return i
		}
	}
	return i
}

// isNextLineEmptyAfterIndex reports whether the line after the one containing offset i is
// empty.
func (p *printer) isNextLineEmptyAfterIndex(i int) bool {
	return p.isNextLineEmpty(i)
}
