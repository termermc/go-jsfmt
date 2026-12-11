package printer

import (
	"strings"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// call prints a call expression, as Prettier's printCallExpression.
func (p *printer) call(n *js.CallExpr) doc.Doc {
	args := n.Args.List
	optional := ""
	if n.Optional {
		optional = "?."
	}
	if len(args) == 1 && p.isTemplateOnItsOwnLine(args[0].Value) || p.isSimpleModuleImport(n) || p.isModuleDefinition(n) || p.isTestCall(n) {
		var printed []doc.Doc
		for i := range args {
			printed = append(printed, p.arg(&args[i]))
		}
		return cat(p.print(n.X, "callee"), doc.LineSuffixBoundary{}, txt(optional+"("), join(txt(", "), printed), txt(")"))
	}
	if !isImport(n.X) && isMemberNode(unwrap(n.X)) && !hasKeptParens(n.X, "callee") {
		return p.memberChain(n)
	}
	contents := cat(p.print(n.X, "callee"), doc.LineSuffixBoundary{}, txt(optional), p.callArguments(args))
	if _, ok := unwrap(n.X).(*js.CallExpr); ok || isImport(n.X) {
		return group(contents)
	}
	return contents
}

// hasKeptParens reports whether e, in the field key, is printed with the parentheses written
// in the source.
func hasKeptParens(e js.IExpr, key string) bool {
	g, ok := e.(*js.GroupExpr)
	return ok && keepParens(g, key)
}

func isImport(e js.IExpr) bool {
	l, ok := unwrap(e).(*js.LiteralExpr)
	return ok && l.TokenType == js.ImportToken
}

func isCall(e js.INode) bool {
	switch unwrap(e).(type) {
	case *js.CallExpr, *js.NewExpr:
		return true
	}
	return false
}

// callArgs returns the arguments of a call or new expression.
func callArgs(e js.INode) []js.Arg {
	switch x := unwrap(e).(type) {
	case *js.CallExpr:
		return x.Args.List
	case *js.NewExpr:
		if x.Args != nil {
			return x.Args.List
		}
	}
	return nil
}

func isFunctionOrArrow(e js.IExpr) bool {
	switch unwrap(e).(type) {
	case *js.FuncDecl, *js.ArrowFunc:
		return true
	}
	return false
}

func isStringLiteral(e js.INode) bool {
	l, ok := unwrap(e).(*js.LiteralExpr)
	return ok && l.TokenType == js.StringToken
}

// arg prints an argument, with ... for a spread argument.
func (p *printer) arg(a *js.Arg) doc.Doc {
	if a.Rest {
		return p.printAs(a, "arguments", func() doc.Doc { return cat(txt("..."), p.print(a.Value, "argument")) })
	}
	return p.print(a.Value, "arguments")
}

// isSimpleModuleImport reports whether n is require("a"), require.resolve("a") or
// require.resolve.paths("a").
func (p *printer) isSimpleModuleImport(n *js.CallExpr) bool {
	if n.Optional || len(n.Args.List) != 1 || n.Args.List[0].Rest || !isStringLiteral(n.Args.List[0].Value) {
		return false
	}
	if isImport(n.X) || p.text(n.X.Location()) == "import.meta.resolve" {
		return true
	}
	if !isNameChain(n.X) {
		return false
	}
	switch p.text(n.X.Location()) {
	case "require", "require.resolve", "require.resolve.paths":
		return true
	}
	return false
}

// isModuleDefinition reports whether n is a CommonJS require or an AMD define call.
func (p *printer) isModuleDefinition(n *js.CallExpr) bool {
	v, ok := n.X.(*js.Var)
	if n.Optional || !ok {
		return false
	}
	args := n.Args.List
	kind := func(i int) string { return estreeType(&args[i]) }
	switch string(v.Data) {
	case "require":
		return len(args) == 1 && kind(0) == "StringLiteral" || len(args) > 1
	case "define":
		if _, ok := p.parentOfNode().(*js.ExprStmt); !ok {
			return false
		}
		return len(args) == 1 ||
			len(args) == 2 && kind(0) == "ArrayExpression" ||
			len(args) == 3 && kind(0) == "StringLiteral" && kind(1) == "ArrayExpression"
	}
	return false
}

// parentOfNode returns the parent of the node being printed.
func (p *printer) parentOfNode() js.INode {
	n, _ := p.parent(0)
	return n
}

var testCallCallees = map[string]bool{
	"it": true, "it.only": true, "it.skip": true, "describe": true, "describe.only": true,
	"describe.skip": true, "test": true, "test.only": true, "test.skip": true, "test.fixme": true,
	"test.step": true, "test.describe": true, "test.describe.only": true, "test.describe.skip": true,
	"test.describe.fixme": true, "test.describe.parallel": true, "test.describe.parallel.only": true,
	"test.describe.serial": true, "test.describe.serial.only": true, "skip": true, "xit": true,
	"xdescribe": true, "xtest": true, "fit": true, "fdescribe": true, "ftest": true,
}

// isTestCall reports whether n is a test framework call such as it("does", () => {}), whose
// arguments are kept on one line. The node being printed is n or n's child.
func (p *printer) isTestCall(n *js.CallExpr) bool {
	if n.Optional {
		return false
	}
	args := n.Args.List
	if len(args) == 1 {
		if v, ok := unwrap(n.X).(*js.Var); ok {
			switch string(v.Data) {
			case "beforeEach", "beforeAll", "afterEach", "afterAll":
				c, ok := unwrap(args[0].Value).(*js.CallExpr)
				return ok && !args[0].Rest && isAngularTestWrapper(c)
			}
		}
		return false
	}
	if len(args) != 2 && len(args) != 3 {
		return false
	}
	for _, a := range args {
		if a.Rest {
			return false
		}
	}
	if t := estreeType(&args[0]); t != "TemplateLiteral" && t != "StringLiteral" {
		return false
	}
	if !isNameChain(n.X) || !testCallCallees[p.text(n.X.Location())] {
		return false
	}
	if len(args) == 3 && estreeType(&args[2]) != "NumericLiteral" {
		return false
	}
	if c, ok := unwrap(args[1].Value).(*js.CallExpr); ok && isAngularTestWrapper(c) {
		return true
	}
	if len(args) == 2 {
		return isFunctionOrArrow(args[1].Value)
	}
	switch f := unwrap(args[1].Value).(type) {
	case *js.FuncDecl:
		return paramCount(&f.Params) <= 1
	case *js.ArrowFunc:
		return f.Body != nil && paramCount(&f.Params) <= 1
	}
	return false
}

// isNameChain reports whether e is an identifier or a chain of a.b.c names without parentheses.
func isNameChain(e js.IExpr) bool {
	switch x := e.(type) {
	case *js.Var:
		return true
	case *js.DotExpr:
		_, ok := x.Y.(*js.LiteralExpr)
		return ok && !x.Optional && isNameChain(x.X)
	}
	return false
}

func isAngularTestWrapper(n *js.CallExpr) bool {
	v, ok := unwrap(n.X).(*js.Var)
	if !ok {
		return false
	}
	switch string(v.Data) {
	case "async", "inject", "fakeAsync", "waitForAsync":
		return true
	}
	return false
}

func paramCount(params *js.Params) int {
	n := len(params.List)
	if params.Rest != nil {
		n++
	}
	return n
}

// isTemplateOnItsOwnLine reports whether e is a template literal, possibly tagged, with line
// breaks in its text, that does not start its own line.
func (p *printer) isTemplateOnItsOwnLine(e js.IExpr) bool {
	t, ok := unwrap(e).(*js.TemplateExpr)
	if !ok || !templateHasNewline(t) {
		return false
	}
	i := t.Location().Start
	for i > 0 && (p.src[i-1] == ' ' || p.src[i-1] == '\t') {
		i--
	}
	return i == 0 || p.src[i-1] != '\n' && p.src[i-1] != '\r'
}

// templateHasNewline reports whether a template literal has a line break in its text.
func templateHasNewline(t *js.TemplateExpr) bool {
	for _, part := range t.List {
		if strings.ContainsAny(string(part.Value), "\r\n") {
			return true
		}
	}
	return strings.ContainsAny(string(t.Tail), "\r\n")
}

// argBailout is panicked when a hugged argument cannot be printed hugged, as Prettier's
// ArgExpansionBailout.
type argBailout struct{}

// estreeType returns the ESTree node type of an argument, for the rules that compare the types
// of neighboring arguments.
func estreeType(a *js.Arg) string {
	if a.Rest {
		return "SpreadElement"
	}
	return exprType(a.Value)
}

func exprType(e js.IExpr) string {
	switch x := unwrapExpr(e).(type) {
	case *js.GroupExpr:
		return "ParenthesizedExpression" // a type cast
	case *js.ObjectExpr:
		return "ObjectExpression"
	case *js.ArrayExpr:
		return "ArrayExpression"
	case *js.FuncDecl:
		return "FunctionExpression"
	case *js.ArrowFunc:
		return "ArrowFunctionExpression"
	case *js.ClassDecl:
		return "ClassExpression"
	case *js.Var:
		return "Identifier"
	case *js.TemplateExpr:
		if x.Tag != nil {
			return "TaggedTemplateExpression"
		}
		return "TemplateLiteral"
	case *js.LiteralExpr:
		switch {
		case x.TokenType == js.StringToken:
			return "StringLiteral"
		case isNumberToken(x.TokenType):
			if strings.HasSuffix(string(x.Data), "n") && x.TokenType == js.IntegerToken {
				return "BigIntLiteral"
			}
			return "NumericLiteral"
		case x.TokenType == js.ThisToken:
			return "ThisExpression"
		case x.TokenType == js.RegExpToken:
			return "RegExpLiteral"
		}
		return "Literal"
	case *js.CallExpr:
		return "CallExpression"
	case *js.NewExpr:
		return "NewExpression"
	case *js.DotExpr, *js.IndexExpr:
		return "MemberExpression"
	case *js.CondExpr:
		return "ConditionalExpression"
	case *js.UnaryExpr:
		if x.Op == js.AwaitToken {
			return "AwaitExpression"
		}
		return "UnaryExpression"
	case *js.BinaryExpr:
		if isAssignment(x.Op) {
			return "AssignmentExpression"
		}
		if isLogical(x.Op) {
			return "LogicalExpression"
		}
		return "BinaryExpression"
	case *js.CommaExpr:
		return "SequenceExpression"
	case *js.YieldExpr:
		return "YieldExpression"
	}
	return "Other"
}

// callArguments prints the arguments of the call or new expression being printed, hugging the
// first or last argument when it is a function, object or array literal that can break on
// its own. It follows Prettier's printCallArguments.
func (p *printer) callArguments(args []js.Arg) doc.Doc {
	if len(args) == 0 {
		owner, _ := p.node()
		return group(txt("("), p.danglingInList(owner, nil), txt(")"))
	}
	if p.isReactHookCallWithDepsArray(args) {
		parts := doc.Concat{txt("(")}
		for i := range args {
			if i > 0 {
				parts = append(parts, txt(", "))
			}
			parts = append(parts, p.arg(&args[i]))
		}
		return append(parts, txt(")"))
	}

	anyArgEmptyLine := false
	printed := make([]doc.Doc, len(args))
	for i := range args {
		d := p.arg(&args[i])
		if i < len(args)-1 {
			if p.isNextLineEmpty(args[i].Value.Location().End) {
				anyArgEmptyLine = true
				d = cat(d, txt(","), hardline, hardline)
			} else {
				d = cat(d, txt(","), line)
			}
		}
		printed[i] = d
	}
	var trailingComma doc.Doc = txt("")
	if n, _ := p.node(); p.opts.TrailingComma == "all" && !isImportCall(n) {
		trailingComma = txt(",")
	}
	allArgsBrokenOut := func() doc.Doc {
		return &doc.Group{Contents: cat(txt("("), indent(line, doc.Concat(printed)), trailingComma, line, txt(")")), Break: true}
	}
	if anyArgEmptyLine || isFunctionCompositionArgs(args) {
		return allArgsBrokenOut()
	}

	if p.shouldExpandFirstArg(args) {
		tail := printed[1:]
		for _, d := range tail {
			if doc.WillBreak(d) {
				return allArgsBrokenOut()
			}
		}
		first, ok := p.printExpanded(&args[0], expandFirst)
		if !ok {
			return allArgsBrokenOut()
		}
		if doc.WillBreak(first) {
			return cat(doc.BreakParent{}, doc.ConditionalGroup(
				cat(txt("("), &doc.Group{Contents: first, Break: true}, txt(", "), doc.Concat(tail), txt(")")),
				allArgsBrokenOut(),
			))
		}
		return doc.ConditionalGroup(
			cat(txt("("), first, txt(", "), doc.Concat(tail), txt(")")),
			cat(txt("("), &doc.Group{Contents: first, Break: true}, txt(", "), doc.Concat(tail), txt(")")),
			allArgsBrokenOut(),
		)
	}

	if p.shouldExpandLastArg(args) {
		head := printed[:len(printed)-1]
		for _, d := range head {
			if doc.WillBreak(d) {
				return allArgsBrokenOut()
			}
		}
		last, ok := p.printExpanded(&args[len(args)-1], expandLast)
		if !ok {
			return allArgsBrokenOut()
		}
		if doc.WillBreak(last) {
			return cat(doc.BreakParent{}, doc.ConditionalGroup(
				cat(txt("("), doc.Concat(head), &doc.Group{Contents: last, Break: true}, txt(")")),
				allArgsBrokenOut(),
			))
		}
		return doc.ConditionalGroup(
			cat(txt("("), doc.Concat(head), last, txt(")")),
			cat(txt("("), doc.Concat(head), &doc.Group{Contents: last, Break: true}, txt(")")),
			allArgsBrokenOut(),
		)
	}

	contents := cat(txt("("), indent(softline, doc.Concat(printed)), ifBreak(trailingComma, txt("")), softline, txt(")"))
	if p.isLongCurriedCall() {
		return contents
	}
	shouldBreak := false
	for _, d := range printed {
		shouldBreak = shouldBreak || doc.WillBreak(d)
	}
	return &doc.Group{Contents: contents, Break: shouldBreak}
}

func isImportCall(n js.INode) bool {
	c, ok := n.(*js.CallExpr)
	return ok && isImport(c.X)
}

// isLongCurriedCall reports whether the call being printed is the callee of a call with fewer
// arguments, as in a(b, c)(d).
func (p *printer) isLongCurriedCall() bool {
	n, key := p.node()
	c, ok := n.(*js.CallExpr)
	if !ok || key != "callee" {
		return false
	}
	parent, ok := p.parentOfNode().(*js.CallExpr)
	return ok && len(parent.Args.List) > 0 && len(c.Args.List) > len(parent.Args.List)
}

// The ways a hugged argument is printed.
type expandMode int

const (
	expandNone expandMode = iota
	expandFirst
	expandLast
)

// printExpanded prints a hugged argument. It returns false if the argument cannot be hugged.
func (p *printer) printExpanded(a *js.Arg, mode expandMode) (d doc.Doc, ok bool) {
	savedArg, savedMode, depth := p.expandArg, p.expandMode, len(p.stack)
	defer func() {
		p.expandArg, p.expandMode = savedArg, savedMode
		if r := recover(); r != nil {
			if _, isBailout := r.(argBailout); !isBailout {
				panic(r)
			}
			p.stack = p.stack[:depth]
			d, ok = nil, false
		}
	}()
	p.expandArg, p.expandMode = unwrapExpr(a.Value), mode
	return p.arg(a), true
}

// expanding returns how the node being printed is hugged as a call argument.
func (p *printer) expanding() expandMode {
	n, _ := p.node()
	if p.expandArg != nil && n == js.INode(p.expandArg) {
		return p.expandMode
	}
	return expandNone
}

func (p *printer) isReactHookCallWithDepsArray(args []js.Arg) bool {
	for i := range args {
		if p.hasComment(argNode(&args[i]), 0) {
			return false
		}
	}
	valid := func(i int) bool {
		a, ok := unwrap(args[i].Value).(*js.ArrowFunc)
		return ok && !args[i].Rest && !args[i+1].Rest && paramCount(&a.Params) == 0 && a.Body != nil &&
			estreeType(&args[i+1]) == "ArrayExpression"
	}
	switch len(args) {
	case 2:
		return valid(0)
	case 3:
		return estreeType(&args[0]) == "Identifier" && valid(1)
	}
	return false
}

func isFunctionCompositionArgs(args []js.Arg) bool {
	if len(args) <= 1 {
		return false
	}
	count := 0
	for _, a := range args {
		if !a.Rest && isFunctionOrArrow(a.Value) {
			count++
			if count > 1 {
				return true
			}
		} else if _, isCallExpr := unwrap(a.Value).(*js.CallExpr); !a.Rest && isCallExpr {
			for _, child := range callArgs(a.Value) {
				if !child.Rest && isFunctionOrArrow(child.Value) {
					return true
				}
			}
		}
	}
	return false
}

// couldExpandArg reports whether an argument can be hugged.
func (p *printer) couldExpandArg(a *js.Arg, arrowChainRecursion bool) bool {
	if a.Rest {
		return false
	}
	return p.couldExpand(a.Value, arrowChainRecursion)
}

func (p *printer) couldExpand(e js.IExpr, arrowChainRecursion bool) bool {
	switch x := unwrapExpr(e).(type) {
	case *js.ObjectExpr:
		return len(x.List) > 0 || p.hasComment(x, 0)
	case *js.ArrayExpr:
		return len(x.List) > 0 || p.hasComment(x, 0)
	case *js.FuncDecl:
		return true
	case *js.ArrowFunc:
		if x.Body != nil {
			return true
		}
		switch b := unwrapExpr(x.Expr).(type) {
		case *js.ObjectExpr, *js.ArrayExpr:
			return true
		case *js.ArrowFunc:
			if p.couldExpand(b, true) {
				return true
			}
		case *js.CondExpr:
			return !arrowChainRecursion
		case *js.CallExpr: // not new: Prettier's isCallExpression
			return !arrowChainRecursion
		}
	}
	return false
}

func (p *printer) shouldExpandLastArg(args []js.Arg) bool {
	last := &args[len(args)-1]
	if p.hasComment(argNode(last), cLeading) || p.hasComment(argNode(last), cTrailing) || !p.couldExpandArg(last, false) {
		return false
	}
	if len(args) > 1 {
		pen := &args[len(args)-2]
		if estreeType(pen) == estreeType(last) {
			return false
		}
		if len(args) == 2 && estreeType(pen) == "ArrowFunctionExpression" && estreeType(last) == "ArrayExpression" {
			return false
		}
		if arr, ok := unwrap(last.Value).(*js.ArrayExpr); ok && p.isConciselyPrintedArray(arr) {
			return false
		}
	}
	return true
}

func (p *printer) shouldExpandFirstArg(args []js.Arg) bool {
	if len(args) != 2 || args[0].Rest || p.hasComment(argNode(&args[0]), 0) {
		return false
	}
	switch f := unwrap(args[0].Value).(type) {
	case *js.FuncDecl:
	case *js.ArrowFunc:
		if f.Body == nil {
			return false
		}
	default:
		return false
	}
	switch estreeType(&args[1]) {
	case "FunctionExpression", "ArrowFunctionExpression", "ConditionalExpression":
		return false
	}
	return !args[1].Rest && p.isHopefullyShortCallArgument(args[1].Value) && !p.couldExpandArg(&args[1], false)
}

func (p *printer) isHopefullyShortCallArgument(e js.IExpr) bool {
	e = unwrapExpr(e)
	if isCall(e) && len(callArgs(e)) > 1 {
		return false
	}
	if b, ok := e.(*js.BinaryExpr); ok && !isAssignment(b.Op) {
		return isSimpleCallArgument(b.X, 1) && isSimpleCallArgument(b.Y, 1)
	}
	if exprType(e) == "RegExpLiteral" {
		return true
	}
	return isSimpleCallArgument(e, 2)
}

// isSimpleCallArgument reports whether e is simple enough to not break a call chain, as
// Prettier's isSimpleCallArgument.
func isSimpleCallArgument(e js.IExpr, depth int) bool {
	if depth <= 0 {
		return false
	}
	child := func(c js.IExpr) bool { return isSimpleCallArgument(c, depth-1) }
	switch x := unwrapExpr(e).(type) {
	case *js.LiteralExpr:
		if x.TokenType == js.RegExpToken {
			raw := string(x.Data)
			return doc.StringWidth(raw[1:strings.LastIndexByte(raw, '/')]) <= 5
		}
		return true // literals, this, super
	case *js.Var:
		return true
	case *js.TemplateExpr:
		if x.Tag != nil || templateHasNewline(x) {
			return false
		}
		for _, part := range x.List {
			if !child(part.Expr) {
				return false
			}
		}
		return true
	case *js.ObjectExpr:
		for _, prop := range x.List {
			if prop.Spread || prop.Name != nil && prop.Name.IsComputed() {
				return false
			}
			if _, isMethod := prop.Value.(*js.MethodDecl); isMethod {
				return false
			}
			if !prop.Shorthand && !child(prop.Value) {
				return false
			}
		}
		return true
	case *js.ArrayExpr:
		for _, el := range x.List {
			if el.Value != nil && (el.Spread || !child(el.Value)) {
				return false
			}
		}
		return true
	case *js.CallExpr, *js.NewExpr:
		var callee js.IExpr
		if c, ok := x.(*js.CallExpr); ok {
			callee = c.X
		} else {
			callee = x.(*js.NewExpr).X
		}
		if isImport(callee) || isSimpleCallArgument(callee, depth) {
			args := callArgs(x)
			if len(args) > depth {
				return false
			}
			for _, a := range args {
				if a.Rest || !child(a.Value) {
					return false
				}
			}
			return true
		}
		return false
	case *js.DotExpr:
		return isSimpleCallArgument(x.X, depth) // the property is a name
	case *js.IndexExpr:
		return isSimpleCallArgument(x.X, depth) && isSimpleCallArgument(x.Y, depth)
	case *js.UnaryExpr:
		switch x.Op {
		case js.NotToken, js.NegToken, js.PosToken, js.BitNotToken,
			js.PreIncrToken, js.PreDecrToken, js.PostIncrToken, js.PostDecrToken:
			return isSimpleCallArgument(x.X, depth)
		}
	}
	return false
}

// argNode returns the node of a call argument that holds its comments: the spread element, or
// the expression.
func argNode(a *js.Arg) js.INode {
	if a.Rest {
		return a
	}
	return unwrap(a.Value)
}
