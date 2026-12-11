package printer

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// This file attaches comments to nodes and prints them, as Prettier does (src/main/comments and
// src/language-js/comments). Each comment is attached to one node as a leading, trailing or
// dangling comment, and printed with that node.

// comment is a comment of the source, attached to a node.
type comment struct {
	js.Loc
	value             string // the source text, with delimiters and line breaks as \n
	block             bool   // a /* */ comment
	leading, trailing bool   // neither: a dangling comment, printed by its node
	marker            string // for dangling comments that a node prints in a particular place
	printed           bool
}

// inner returns the text of a block comment without its delimiters, or of a line comment
// without its //.
func (c *comment) inner() string {
	if c.block {
		return c.value[2 : len(c.value)-2]
	}
	return strings.TrimPrefix(c.value, "//")
}

func (c *comment) isIgnore() bool {
	return strings.TrimSpace(c.inner()) == "prettier-ignore"
}

// isTypeCast reports whether c is a Closure Compiler or TypeScript type cast, /** @type {T} */,
// which keeps the parentheses that follow it.
func (c *comment) isTypeCast() bool {
	return c.block && strings.HasPrefix(c.inner(), "*") && typeCastRE.MatchString(c.inner())
}

var typeCastRE = regexp.MustCompile(`@(?:type|satisfies)\b`)

// commentContext is a comment with the nodes around it, as Prettier's decorateComment.
type commentContext struct {
	c                               *comment
	enclosing, preceding, following js.INode
	ancestors                       []js.INode // from the enclosing node up
	placement                       string     // ownLine, endOfLine or remaining
	last                            bool
}

// attachComments attaches the comments of the program to its nodes.
func (p *printer) attachComments(ast *js.AST) {
	p.comments = map[js.INode][]*comment{}
	p.root = &ast.BlockStmt
	p.childCache = map[js.INode][]js.INode{}

	var all []*comment
	for _, jc := range ast.Comments {
		v := strings.ReplaceAll(string(jc.Value), "\r\n", "\n")
		v = strings.ReplaceAll(v, "\r", "\n")
		if strings.HasPrefix(v, "#!") {
			continue // printed before the program
		}
		all = append(all, &comment{Loc: jc.Loc, value: v, block: strings.HasPrefix(v, "/*")})
	}
	p.allComments = all
	if len(all) == 0 {
		return
	}
	p.findTypeCastGroups(all)

	ctxs := make([]*commentContext, len(all))
	for i, c := range all {
		ctx := &commentContext{c: c, last: i == len(all)-1}
		p.decorate(p.root, ctx, nil)
		ctxs[i] = ctx
	}

	var ties []*commentContext
	for i, ctx := range ctxs {
		switch {
		case p.isOwnLineComment(ctxs, i):
			ctx.placement = "ownLine"
		case p.isEndOfLineComment(ctxs, i):
			ctx.placement = "endOfLine"
		default:
			ctx.placement = "remaining"
		}
		c := ctx.c
		switch ctx.placement {
		case "ownLine":
			switch {
			case p.handleOwnLineComment(ctx):
			case ctx.following != nil:
				p.addLeading(ctx.following, c)
			case ctx.preceding != nil:
				p.addTrailing(ctx.preceding, c)
			case ctx.enclosing != nil:
				p.addDangling(ctx.enclosing, c, "")
			default:
				p.addDangling(p.root, c, "")
			}
		case "endOfLine":
			switch {
			case p.handleEndOfLineComment(ctx):
			case ctx.preceding != nil:
				p.addTrailing(ctx.preceding, c)
			case ctx.following != nil:
				p.addLeading(ctx.following, c)
			case ctx.enclosing != nil:
				p.addDangling(ctx.enclosing, c, "")
			default:
				p.addDangling(p.root, c, "")
			}
		default:
			switch {
			case p.handleRemainingComment(ctx):
			case ctx.preceding != nil && ctx.following != nil:
				if n := len(ties); n > 0 && ties[n-1].following != ctx.following {
					ties = p.breakTies(ties)
				}
				ties = append(ties, ctx)
			case ctx.preceding != nil:
				p.addTrailing(ctx.preceding, c)
			case ctx.following != nil:
				p.addLeading(ctx.following, c)
			case ctx.enclosing != nil:
				p.addDangling(ctx.enclosing, c, "")
			default:
				p.addDangling(p.root, c, "")
			}
		}
	}
	p.breakTies(ties)
}

// findTypeCastGroups finds the parentheses that follow a type cast comment, which are kept.
func (p *printer) findTypeCastGroups(all []*comment) {
	casts := map[int]bool{} // offsets of the ( after a type cast comment
	for _, c := range all {
		if c.isTypeCast() {
			if i := p.skipSpaceAndComments(c.End); i < len(p.src) && p.src[i] == '(' {
				casts[i] = true
			}
		}
	}
	if len(casts) == 0 {
		return
	}
	var walk func(n js.INode)
	walk = func(n js.INode) {
		if g, ok := n.(*js.GroupExpr); ok && casts[g.Start] {
			g.TypeCast = true
		}
		for _, c := range js.Children(n) {
			walk(c)
		}
	}
	walk(p.root)
}

// canAttach reports whether comments can be attached to n. Comments inside other nodes go to
// their children: those nodes are not printed as a unit, or have no counterpart in Prettier's
// syntax tree.
func (p *printer) canAttach(n js.INode) bool {
	switch n := n.(type) {
	case *js.GroupExpr:
		return n.TypeCast
	case *js.Arg:
		return n.Rest // a spread element
	case *js.Element:
		return n.Spread
	case *js.Params, *js.Args, *js.PropertyName, *js.TemplatePart, *js.Field, *js.MethodDecl, *js.EmptyStmt:
		return false
	}
	return true
}

// commentChildren returns the nodes inside n that comments can attach to, in source order.
func (p *printer) commentChildren(n js.INode) []js.INode {
	if c, ok := p.childCache[n]; ok {
		return c
	}
	var out []js.INode
	var add func(c js.INode)
	add = func(c js.INode) {
		if p.canAttach(c) {
			out = append(out, c)
			return
		}
		for _, cc := range js.Children(c) {
			add(cc)
		}
	}
	for _, c := range js.Children(n) {
		add(c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Location().Start < out[j].Location().Start })
	p.childCache[n] = out
	return out
}

// decorate finds the nodes that enclose, precede and follow the comment.
func (p *printer) decorate(n js.INode, ctx *commentContext, ancestors []js.INode) {
	children := p.commentChildren(n)
	c := ctx.c
	var preceding, following js.INode
	left, right := 0, len(children)
	for left < right {
		middle := (left + right) / 2
		child := children[middle]
		loc := child.Location()
		if loc.Start <= c.Start && c.End <= loc.End {
			p.decorate(child, ctx, append([]js.INode{child}, ancestors...))
			return
		}
		if loc.End <= c.Start {
			preceding = child
			left = middle + 1
			continue
		}
		if c.End <= loc.Start {
			following = child
			right = middle
			continue
		}
		break // overlapping ranges: should not happen
	}
	var enclosing js.INode
	if len(ancestors) > 0 {
		enclosing = ancestors[0]
	}
	// Comments in an interpolation of a template literal stay in it.
	if t, ok := enclosing.(*js.TemplateExpr); ok {
		i := templatePartIndex(t, c.Start)
		if preceding != nil && templatePartIndex(t, preceding.Location().Start) != i {
			preceding = nil
		}
		if following != nil && templatePartIndex(t, following.Location().Start) != i {
			following = nil
		}
	}
	ctx.enclosing, ctx.preceding, ctx.following, ctx.ancestors = enclosing, preceding, following, ancestors
}

// templatePartIndex returns the index of the interpolation of t that contains the offset.
func templatePartIndex(t *js.TemplateExpr, offset int) int {
	for i := len(t.List) - 1; i >= 0; i-- {
		if t.List[i].Start <= offset {
			return i
		}
	}
	return -1
}

func (p *printer) isOwnLineComment(ctxs []*commentContext, i int) bool {
	start := ctxs[i].c.Start
	if ctxs[i].preceding != nil {
		// Find the first comment on the same line.
		for j := i - 1; j >= 0; j-- {
			if ctxs[j].preceding != ctxs[i].preceding || !isEmptyNoBreak(p.src[ctxs[j].c.End:start]) {
				break
			}
			start = ctxs[j].c.Start
		}
	}
	return p.hasNewlineBackward(start)
}

func (p *printer) isEndOfLineComment(ctxs []*commentContext, i int) bool {
	end := ctxs[i].c.End
	if ctxs[i].following != nil {
		// Find the last comment on the same line.
		for j := i + 1; j < len(ctxs); j++ {
			if ctxs[j].following != ctxs[i].following || !isEmptyNoBreak(p.src[end:ctxs[j].c.Start]) {
				break
			}
			end = ctxs[j].c.End
		}
	}
	return p.hasNewline(end)
}

func isEmptyNoBreak(b []byte) bool {
	for _, c := range b {
		if c != ' ' && c != '\t' {
			return false
		}
	}
	return true
}

var gapRE = regexp.MustCompile(`^[\s(]*$`)

// breakTies attaches comments between two nodes on the same line: those followed only by
// whitespace and ( before the following node lead it, the others trail the preceding node.
func (p *printer) breakTies(ties []*commentContext) []*commentContext {
	n := len(ties)
	if n == 0 {
		return ties
	}
	preceding, following := ties[0].preceding, ties[0].following
	gapEnd := p.restStart(following)
	first := n
	for ; first > 0; first-- {
		c := ties[first-1].c
		if c.End <= gapEnd && gapRE.Match(p.src[c.End:gapEnd]) {
			gapEnd = c.Start
		} else {
			break
		}
	}
	for i, ctx := range ties {
		if i < first {
			p.addTrailing(preceding, ctx.c)
		} else {
			p.addLeading(following, ctx.c)
		}
	}
	for _, node := range []js.INode{preceding, following} {
		cs := p.comments[node]
		sort.SliceStable(cs, func(i, j int) bool { return cs[i].Start < cs[j].Start })
	}
	return ties[:0]
}

func (p *printer) addLeading(n js.INode, c *comment) bool {
	c.leading, c.trailing = true, false
	p.comments[n] = append(p.comments[n], c)
	return true
}

func (p *printer) addTrailing(n js.INode, c *comment) bool {
	c.leading, c.trailing = false, true
	p.comments[n] = append(p.comments[n], c)
	return true
}

func (p *printer) addDangling(n js.INode, c *comment, marker string) bool {
	c.leading, c.trailing = false, false
	c.marker = marker
	p.comments[n] = append(p.comments[n], c)
	return true
}

// addBlockFirst makes c a leading comment of the first statement of the block, or a dangling
// comment of the block if it is empty.
func (p *printer) addBlockFirst(b *js.BlockStmt, c *comment) bool {
	for _, s := range b.List {
		if _, ok := s.(*js.EmptyStmt); !ok {
			return p.addLeading(s, c)
		}
	}
	return p.addDangling(b, c, "")
}

func (p *printer) addToPossibleBlock(n js.INode, c *comment) bool {
	if b, ok := n.(*js.BlockStmt); ok {
		return p.addBlockFirst(b, c)
	}
	return p.addLeading(n, c)
}

// Text scanning, as Prettier's utilities. Offsets past the source are clamped.

func (p *printer) skipSpaces(i int) int {
	for i < len(p.src) && (p.src[i] == ' ' || p.src[i] == '\t') {
		i++
	}
	return i
}

func (p *printer) skipSpacesBack(i int) int {
	for i >= 0 && i < len(p.src) && (p.src[i] == ' ' || p.src[i] == '\t') {
		i--
	}
	return i
}

func (p *printer) skipNewline(i int) int {
	if i+1 < len(p.src) && p.src[i] == '\r' && p.src[i+1] == '\n' {
		return i + 2
	}
	if i < len(p.src) && (p.src[i] == '\n' || p.src[i] == '\r') {
		return i + 1
	}
	return i
}

func (p *printer) skipNewlineBack(i int) int {
	if i >= 1 && p.src[i] == '\n' && p.src[i-1] == '\r' {
		return i - 2
	}
	if i >= 0 && i < len(p.src) && (p.src[i] == '\n' || p.src[i] == '\r') {
		return i - 1
	}
	return i
}

// hasNewline reports whether only spaces and tabs separate the offset from a line break.
func (p *printer) hasNewline(i int) bool {
	j := p.skipSpaces(i)
	return p.skipNewline(j) != j
}

// hasNewlineBackward reports whether only spaces and tabs separate the offset from a preceding
// line break.
func (p *printer) hasNewlineBackward(i int) bool {
	j := p.skipSpacesBack(i - 1)
	return j >= 0 && p.skipNewlineBack(j) != j
}

// isPreviousLineEmpty reports whether the line before the one at the offset is empty.
func (p *printer) isPreviousLineEmpty(i int) bool {
	j := p.skipSpacesBack(i - 1)
	j = p.skipNewlineBack(j)
	j = p.skipSpacesBack(j)
	k := p.skipNewlineBack(j)
	return j != k
}

// nextChar returns the first character at or after i that is not whitespace or in a comment,
// or 0 at the end of the source.
func (p *printer) nextChar(i int) byte {
	i = p.skipSpaceAndComments(i)
	if i < len(p.src) {
		return p.src[i]
	}
	return 0
}

// strippedText returns the source with comments replaced by spaces.
func (p *printer) strippedText() []byte {
	if p.stripped == nil {
		p.stripped = []byte(string(p.src))
		for _, c := range p.allComments {
			for i := c.Start; i < c.End; i++ {
				if p.stripped[i] != '\n' && p.stripped[i] != '\r' {
					p.stripped[i] = ' '
				}
			}
		}
	}
	return p.stripped
}

// indexAfter returns the offset of the first s in the source without comments, at or after
// start, or -1.
func (p *printer) indexAfter(s string, start int) int {
	t := p.strippedText()
	if start > len(t) {
		return -1
	}
	if i := strings.Index(string(t[start:]), s); i >= 0 {
		return start + i
	}
	return -1
}

// lastIndexBefore returns the offset of the last s in the source without comments that starts
// at or before end, or -1.
func (p *printer) lastIndexBefore(s string, end int) int {
	t := p.strippedText()
	if end+len(s) < len(t) {
		t = t[:end+len(s)]
	}
	return strings.LastIndex(string(t), s)
}

// Comment checks, as Prettier's hasComment and CommentCheckFlags.

type commentFlags int

const (
	cLeading commentFlags = 1 << iota
	cTrailing
	cDangling
	cBlock
	cLine
	cIgnore
	cFirst
	cLast
)

func (p *printer) getComments(n js.INode, flags commentFlags, fn func(*comment) bool) []*comment {
	if n == nil {
		return nil
	}
	if g, ok := n.(*js.GroupExpr); ok && !g.TypeCast {
		n = unwrap(g)
	}
	all := p.comments[n]
	var out []*comment
	for i, c := range all {
		if flags&cLeading != 0 && !c.leading ||
			flags&cTrailing != 0 && !c.trailing ||
			flags&cDangling != 0 && (c.leading || c.trailing) ||
			flags&cBlock != 0 && !c.block ||
			flags&cLine != 0 && c.block ||
			flags&cFirst != 0 && i != 0 ||
			flags&cLast != 0 && i != len(all)-1 ||
			flags&cIgnore != 0 && !c.isIgnore() ||
			fn != nil && !fn(c) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (p *printer) hasComment(n js.INode, flags commentFlags) bool {
	return len(p.getComments(n, flags, nil)) > 0
}

func (p *printer) hasCommentFn(n js.INode, flags commentFlags, fn func(*comment) bool) bool {
	return len(p.getComments(n, flags, fn)) > 0
}

// hasLeadingOwnLineComment reports whether n has a leading comment followed by a line break.
func (p *printer) hasLeadingOwnLineComment(n js.INode) bool {
	return p.hasCommentFn(n, cLeading, func(c *comment) bool { return p.hasNewline(c.End) })
}

// isLineCommentOrSingleLineBlock reports whether c is a line comment or a block comment on
// one line.
func (p *printer) isSingleLineComment(c *comment) bool {
	return !c.block || !strings.Contains(c.value, "\n")
}

// Printing.

// printComment prints the text of a comment.
func (p *printer) printComment(c *comment) doc.Doc {
	c.printed = true
	if !c.block {
		return txt(strings.TrimRight(c.value, " \t\n\v\f\r\u00a0\ufeff"))
	}
	if lines := indentableLines(c.inner()); lines != nil {
		isJSDoc := len(c.inner()) > 1 && c.inner()[0] == '*' && c.inner()[1] != '*'
		parts := doc.Concat{txt("/")}
		for i, l := range lines {
			switch {
			case i == 0:
				parts = append(parts, txt(strings.TrimRight(l, " \t")), hardline)
			case i == len(lines)-1:
				parts = append(parts, txt(" "+l))
			default:
				trimmed := strings.TrimRight(l, " \t")
				if isJSDoc && trimmed != "*" && strings.HasSuffix(l, "  ") {
					parts = append(parts, txt(" "+trimmed), txt("  "), doc.Align{Kind: doc.AlignRoot, Contents: doc.LiteralLine})
				} else {
					parts = append(parts, txt(" "+trimmed), hardline)
				}
			}
		}
		return append(parts, txt("/"))
	}
	return literalText(c.value)
}

// literalText prints text that may contain line breaks, which keep the indentation they have.
func literalText(s string) doc.Doc {
	if !strings.Contains(s, "\n") {
		return txt(s)
	}
	lines := strings.Split(s, "\n")
	parts := make([]doc.Doc, len(lines))
	for i, l := range lines {
		parts[i] = txt(l)
	}
	return join(doc.LiteralLine, parts)
}

// indentableLines returns the lines of a block comment whose lines all start with *, trimmed
// at the start, or nil for other comments.
func indentableLines(inner string) []string {
	if !strings.Contains(inner, "\n") {
		return nil
	}
	var lines []string
	for _, l := range strings.Split("*"+inner+"*", "\n") {
		l = strings.TrimLeft(l, " \t\v\f\r\u00a0\ufeff")
		if !strings.HasPrefix(l, "*") {
			return nil
		}
		lines = append(lines, l)
	}
	return lines
}

func (p *printer) printLeadingComment(c *comment) doc.Doc {
	parts := doc.Concat{p.printComment(c)}
	if c.block {
		var lineBreak doc.Doc = txt(" ")
		if p.hasNewline(c.End) {
			if p.hasNewlineBackward(c.Start) {
				lineBreak = hardline
			} else {
				lineBreak = line
			}
		}
		parts = append(parts, lineBreak)
	} else {
		parts = append(parts, hardline)
	}
	if i := p.skipNewline(p.skipSpaces(c.End)); p.hasNewline(i) {
		parts = append(parts, hardline)
	}
	return parts
}

type trailingState struct {
	isBlock, hasLineSuffix bool
}

func (p *printer) printTrailingComment(c *comment, prev *trailingState) (doc.Doc, *trailingState) {
	printed := p.printComment(c)
	if prev != nil && prev.hasLineSuffix && !prev.isBlock || p.hasNewlineBackward(c.Start) {
		// A comment on its own line after the node, such as the last one in a block.
		var blank doc.Doc = txt("")
		if p.isPreviousLineEmpty(c.Start) {
			blank = hardline
		}
		return doc.LineSuffix{Contents: cat(hardline, blank, printed)}, &trailingState{c.block, true}
	}
	if !c.block || prev != nil && prev.hasLineSuffix {
		return cat(doc.LineSuffix{Contents: cat(txt(" "), printed)}, doc.BreakParent{}), &trailingState{c.block, true}
	}
	return cat(txt(" "), printed), &trailingState{c.block, false}
}

// leadingComments prints the leading comments of n that are not printed yet.
func (p *printer) leadingComments(n js.INode, fn func(*comment) bool) doc.Doc {
	var parts doc.Concat
	for _, c := range p.getComments(n, cLeading, fn) {
		parts = append(parts, p.printLeadingComment(c))
	}
	if parts == nil {
		return nil
	}
	return parts
}

// trailingComments prints the trailing comments of n.
func (p *printer) trailingComments(n js.INode, fn func(*comment) bool) doc.Doc {
	var parts doc.Concat
	var state *trailingState
	for _, c := range p.getComments(n, cTrailing, nil) {
		var d doc.Doc
		d, state = p.printTrailingComment(c, state)
		if fn == nil || fn(c) {
			parts = append(parts, d)
		}
	}
	if parts == nil {
		return nil
	}
	return parts
}

// withComments adds the leading and trailing comments of n around its printed document d,
// keeping the label of d.
func (p *printer) withComments(n js.INode, d doc.Doc) doc.Doc {
	if len(p.comments[n]) == 0 {
		return d
	}
	leading := p.leadingComments(n, nil)
	trailing := p.trailingComments(n, nil)
	if leading == nil && trailing == nil {
		return d
	}
	wrap := func(d doc.Doc) doc.Doc {
		return cat(orEmpty(leading), d, orEmpty(trailing))
	}
	if l, ok := d.(doc.Label); ok {
		return doc.Label{Name: l.Name, Contents: wrap(l.Contents)}
	}
	return wrap(d)
}

func orEmpty(d doc.Doc) doc.Doc {
	if d == nil {
		return txt("")
	}
	return d
}

// danglingOpts are the options of danglingComments.
type danglingOpts struct {
	marker string
	indent bool
	filter func(*comment) bool
	sep    doc.Doc // nil: a line break, two after a blank line
}

// danglingComments prints the dangling comments of n, or returns nil if there are none.
func (p *printer) danglingComments(n js.INode, o danglingOpts) doc.Doc {
	var parts doc.Concat
	for _, c := range p.getComments(n, cDangling, o.filter) {
		if c.marker != o.marker {
			continue
		}
		if len(parts) > 0 {
			switch {
			case o.sep != nil:
				parts = append(parts, o.sep)
			case p.isPreviousLineEmpty(c.Start):
				parts = append(parts, hardline, hardline)
			default:
				parts = append(parts, hardline)
			}
		}
		parts = append(parts, p.printComment(c))
	}
	if parts == nil {
		return nil
	}
	if o.indent {
		return indent(hardline, parts)
	}
	return parts
}

func (p *printer) hasDangling(n js.INode, marker string) bool {
	return p.hasCommentFn(n, cDangling, func(c *comment) bool { return c.marker == marker })
}

// UnprintedComment is a comment that the printer did not print: a bug in the printer.
type UnprintedComment struct {
	Offset int
	Text   string
}

// unprinted returns the comments that were not printed.
func (p *printer) unprinted() []UnprintedComment {
	var out []UnprintedComment
	for _, c := range p.allComments {
		if !c.printed {
			kind := "nothing"
			for n, cs := range p.comments {
				for _, x := range cs {
					if x == c {
						kind = fmt.Sprintf("%T (leading %v, trailing %v, marker %q)", n, c.leading, c.trailing, c.marker)
					}
				}
			}
			out = append(out, UnprintedComment{c.Start, c.value + " on " + kind})
		}
	}
	return out
}

// danglingInList prints the dangling comments of an empty list, such as () or {}, as Prettier's
// printDanglingCommentsInList, or returns an empty text.
func (p *printer) danglingInList(n js.INode, filter func(*comment) bool) doc.Doc {
	if n == nil {
		return txt("")
	}
	d := p.danglingComments(n, danglingOpts{filter: filter})
	if d == nil {
		return txt("")
	}
	var end doc.Doc = softline
	if p.hasCommentFn(n, cDangling|cLine, filter) {
		end = hardline
	}
	return cat(indent(softline, d), end)
}

// danglingEndsWithLineComment reports whether the last dangling comment of n is a line comment.
func (p *printer) danglingEndsWithLineComment(n js.INode) bool {
	d := p.getComments(n, cDangling, nil)
	return len(d) > 0 && !d[len(d)-1].block
}

// restElement prints a rest element, ...x, with the comments of x around the whole: Prettier's
// syntax tree has a node for the rest element, which holds them.
func (p *printer) restElement(b js.IBinding, key string) doc.Doc {
	n := js.INode(b)
	if len(p.comments[n]) == 0 {
		return cat(txt("..."), p.print(b, key))
	}
	p.ownComments = n
	return p.withComments(n, cat(txt("..."), p.print(b, key)))
}

// restStart returns the offset of the ... before a node, if only whitespace separates them, or
// the start of the node. Rest elements start there.
func (p *printer) restStart(n js.INode) int {
	start := n.Location().Start
	i := start
	for i > 0 && (p.src[i-1] == ' ' || p.src[i-1] == '\t' || p.src[i-1] == '\n' || p.src[i-1] == '\r') {
		i--
	}
	if i >= 3 && string(p.src[i-3:i]) == "..." {
		return i - 3
	}
	return start
}
