// Package printer turns a JavaScript syntax tree into a document for the layout engine in
// internal/doc. Its rules follow Prettier's (src/language-js in github.com/prettier/prettier,
// MIT license), adapted to the syntax tree of internal/js.
package printer

import (
	"bytes"
	"fmt"
	"strings"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// Options are the formatting options that affect printing.
type Options struct {
	PrintWidth       int
	TabWidth         int
	UseTabs          bool
	Newline          string
	SingleQuote      bool
	BracketSpacing   bool
	ObjectWrapKeep   bool // objectWrap: preserve
	Semi             bool
	ArrowParensAvoid bool   // arrowParens: avoid
	TrailingComma    string // "all", "es5" or "none"
	QuoteProps       string // "as-needed", "consistent" or "preserve"
	CuriousTernaries bool   // ternaryStyle: curious
	OperatorAtStart  bool   // operatorPosition: start

	// JSON, if set, prints a JSON document: src holds one parenthesized value, which is
	// printed without the parentheses. It is one of the JSON constants.
	JSON string

	// Alignment is the width of the indentation of the code around a range being formatted.
	// Lines after the first are indented by it; the output starts with a newline and
	// indentation that the caller trims.
	Alignment int
}

// Print formats the program ast, parsed from src. It returns an error if a comment could not
// be placed: a bug in the printer.
func Print(src []byte, ast *js.AST, opts Options) (string, error) {
	out, _, err := PrintCursor(src, ast, opts, -1)
	return out, err
}

// PrintCursor is Print that also maps cursor, a byte offset into src, to the formatted text.
// A negative cursor means none, and maps to -1.
func PrintCursor(src []byte, ast *js.AST, opts Options, cursor int) (string, int, error) {
	p := &printer{src: src, opts: opts}
	rebalanceLogical(ast)
	p.attachComments(ast)
	p.root = &ast.BlockStmt
	// The marks of the cursor are a byte that must not otherwise be in the output.
	if cursor >= 0 && bytes.IndexByte(src, 0) < 0 {
		p.cursorLocation(cursor)
	}
	var d doc.Doc
	if opts.JSON != "" {
		v, err := jsonValue(ast)
		if err != nil {
			return "", -1, err
		}
		if opts.JSON == JSONStringify {
			d = cat(p.stringify(v, false), hardline)
		} else {
			d = cat(p.print(v, ""), hardline)
		}
	} else {
		d = p.program(ast)
	}
	// Between the start or end of the document and a node, the program marks the other end.
	switch {
	case p.afterCursor != nil && p.beforeCursor == nil:
		d = cat(doc.Cursor{}, d)
	case p.beforeCursor != nil && p.afterCursor == nil:
		d = cat(d, doc.Cursor{})
	}
	if opts.Alignment > 0 {
		d = addAlignment(cat(hardline, d), opts.Alignment, opts.TabWidth)
	}
	if missed := p.unprinted(); len(missed) > 0 {
		return "", -1, fmt.Errorf("comment %q at offset %d was not printed", missed[0].Text, missed[0].Offset)
	}
	dopts := doc.Options{Width: opts.PrintWidth, TabWidth: opts.TabWidth, UseTabs: opts.UseTabs, Newline: opts.Newline}
	if cursor < 0 {
		return doc.Print(d, dopts), -1, nil
	}
	out, start, end, ok := doc.PrintCursor(d, dopts)
	return out, p.mapCursor(cursor, out, start, end, ok), nil
}

type printer struct {
	src    []byte
	opts   Options
	stack  []frame
	nextID doc.GroupID

	// rhsLayout is the layout of the assignment whose right side is being printed.
	rhsLayout layout
	rhsNode   js.IExpr
	// expandArg is the call argument being printed hugged, if any, and how.
	expandArg  js.IExpr
	expandMode expandMode

	// Comments: those attached to each node, all of them in source order, and state for
	// attaching them.
	comments    map[js.INode][]*comment
	allComments []*comment
	root        *js.BlockStmt
	childCache  map[js.INode][]js.INode
	ownComments js.INode // a node whose caller prints its comments

	// The node that contains the cursor, or the nodes before and after it.
	cursorNode, beforeCursor, afterCursor js.INode
	stripped                              []byte
}

// frame is a node being printed, with the name of the field it is in, in the terms of ESTree
// that Prettier's rules use: "callee", "object", "left", "right", "test", "argument", and so on.
type frame struct {
	node js.INode
	key  string
}

func (p *printer) newID() doc.GroupID {
	p.nextID++
	return p.nextID
}

// parent returns the n-th ancestor of the node being printed: 0 is its parent.
func (p *printer) parent(n int) (js.INode, string) {
	i := len(p.stack) - 2 - n
	if i < 0 {
		return nil, ""
	}
	return p.stack[i].node, p.stack[i+1].key
}

// node returns the node being printed and its key.
func (p *printer) node() (js.INode, string) {
	f := p.stack[len(p.stack)-1]
	return f.node, f.key
}

// print prints the child n of the node being printed, in the field key. Parentheses written in
// the source are dropped, and added where needed.
func (p *printer) print(n js.INode, key string) doc.Doc {
	if n == nil {
		return nil
	}
	if g, ok := n.(*js.GroupExpr); ok {
		if g.TypeCast {
			// /** @type {T} */ (x): the parentheses are part of the cast.
			p.stack = append(p.stack, frame{g, key})
			var d doc.Doc
			inner := unwrap(g.X)
			_, isObject := inner.(*js.ObjectExpr)
			_, isArray := inner.(*js.ArrayExpr)
			if (isObject || isArray) && !p.hasComment(inner, 0) {
				d = doc.Concat{doc.Text("("), p.print(g.X, "expression"), doc.Text(")")}
			} else {
				d = group(txt("("), indent(softline, p.print(g.X, "expression")), softline, txt(")"))
			}
			d = p.withComments(g, d)
			p.stack = p.stack[:len(p.stack)-1]
			return d
		}
		if keepParens(g, key) {
			p.stack = append(p.stack, frame{g, key})
			d := doc.Concat{doc.Text("("), p.print(g.X, "expression"), doc.Text(")")}
			p.stack = p.stack[:len(p.stack)-1]
			return d
		}
		return p.print(unwrap(g), key)
	}
	p.stack = append(p.stack, frame{n, key})
	var d doc.Doc
	if p.hasComment(n, cIgnore) {
		d = p.ignored(n)
	} else {
		d = p.printNode(n)
		if p.needsParens() {
			d = doc.Concat{doc.Text("("), d, doc.Text(")")}
		}
	}
	d = p.markCursor(n, d)
	if n == p.ownComments {
		p.ownComments = nil
	} else if !p.printsOwnComments(n, key) {
		d = p.withComments(n, d)
	}
	p.stack = p.stack[:len(p.stack)-1]
	return d
}

// printAs prints n with f, for nodes that are not printed with print: with n on the stack, and
// with its comments.
func (p *printer) printAs(n js.INode, key string, f func() doc.Doc) doc.Doc {
	p.stack = append(p.stack, frame{n, key})
	var d doc.Doc
	if p.hasComment(n, cIgnore) {
		d = p.ignored(n)
	} else {
		d = f()
	}
	d = p.markCursor(n, d)
	d = p.withComments(n, d)
	p.stack = p.stack[:len(p.stack)-1]
	return d
}

// ignored prints a node marked with a prettier-ignore comment as written.
func (p *printer) ignored(n js.INode) doc.Doc {
	loc := n.Location()
	for _, c := range p.allComments {
		if c.Start >= loc.Start && c.End <= loc.End {
			c.printed = true
		}
	}
	end, semi := p.contentEnd(n)
	s := strings.ReplaceAll(string(p.src[loc.Start:end]), "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if p.opts.Semi {
		if semi && !p.inForHead() {
			s += ";"
		}
	} else if _, ok := n.(*js.ExprStmt); ok && p.inStatementList() && s != "" && asiHazard(s) {
		s = ";" + s
	}
	return doc.Text(s)
}

// contentEnd returns where a node printed as written ends, without the semicolon that ends a
// statement, and whether it ends with one in Prettier's terms.
func (p *printer) contentEnd(n js.INode) (int, bool) {
	end := n.Location().End
	switch n := n.(type) {
	case *js.IfStmt:
		if n.Else != nil {
			return p.contentEnd(n.Else)
		}
		return p.contentEnd(n.Body)
	case *js.ForStmt:
		return p.contentEnd(n.Body)
	case *js.ForInStmt:
		return p.contentEnd(n.Body)
	case *js.ForOfStmt:
		return p.contentEnd(n.Body)
	case *js.WhileStmt:
		return p.contentEnd(n.Body)
	case *js.WithStmt:
		return p.contentEnd(n.Body)
	case *js.LabelledStmt:
		return p.contentEnd(n.Value)
	case *js.VarDecl:
		if len(n.List) > 0 {
			return n.List[len(n.List)-1].Location().End, true
		}
	case *js.BranchStmt, *js.DebuggerStmt, *js.ExprStmt, *js.DirectivePrologueStmt, *js.ImportStmt,
		*js.ExportStmt, *js.ReturnStmt, *js.ThrowStmt, *js.DoWhileStmt:
		t := p.strippedText()
		if end > 0 && t[end-1] == ';' {
			end--
			for end > n.Location().Start && strings.ContainsRune(" \t\r\n", rune(t[end-1])) {
				end--
			}
		}
		return end, true
	}
	return end, false
}

// inForHead reports whether the node being printed is the initializer of a for loop.
func (p *printer) inForHead() bool {
	switch parent, key := p.parent(0); parent.(type) {
	case *js.ForStmt, *js.ForInStmt, *js.ForOfStmt:
		return key != "body"
	}
	return false
}

// printsOwnComments reports whether the node prints its comments itself.
func (p *printer) printsOwnComments(n js.INode, key string) bool {
	return false
}

// unwrap removes the parentheses around e.
func unwrap(e js.INode) js.INode {
	for {
		g, ok := e.(*js.GroupExpr)
		if !ok || g.TypeCast {
			return e
		}
		e = g.X
	}
}

// unwrapExpr removes the parentheses around e.
func unwrapExpr(e js.IExpr) js.IExpr {
	if e == nil {
		return nil
	}
	return unwrap(e).(js.IExpr)
}

// keepParens reports whether the parentheses of g are needed for their own sake, beyond
// precedence: around an optional chain that continues outside them, as in (a?.b).c, where
// removing them would change the meaning.
func keepParens(g *js.GroupExpr, key string) bool {
	if key != "object" && key != "callee" && key != "tag" {
		return false
	}
	return isOptionalChain(unwrap(g))
}

// isOptionalChain reports whether n is a member access, call or tagged template that has an
// optional part, such as a?.b.c.
func isOptionalChain(n js.INode) bool {
	for {
		switch e := n.(type) {
		case *js.DotExpr:
			if e.Optional {
				return true
			}
			n = e.X
		case *js.IndexExpr:
			if e.Optional {
				return true
			}
			n = e.X
		case *js.CallExpr:
			if e.Optional {
				return true
			}
			n = e.X
		case *js.TemplateExpr:
			if e.Tag == nil {
				return false
			}
			if e.Optional {
				return true
			}
			n = e.Tag
		default:
			return false
		}
	}
}

func (p *printer) semi() doc.Doc {
	if p.opts.Semi {
		return doc.Text(";")
	}
	return doc.Text("")
}

// text returns the source text of the range.
func (p *printer) text(loc js.Loc) string {
	return string(p.src[loc.Start:loc.End])
}

// Shorthands for building documents.
var (
	line     = doc.LineOrSpace
	softline = doc.SoftLine
	hardline = doc.HardLine
)

func txt(s string) doc.Text { return doc.Text(s) }

func cat(docs ...doc.Doc) doc.Concat { return doc.Concat(docs) }

func group(docs ...doc.Doc) *doc.Group { return doc.GroupOf(docs...) }

func indent(docs ...doc.Doc) doc.Indent { return doc.IndentOf(docs...) }

func ifBreak(breakDoc, flatDoc doc.Doc) doc.IfBreak {
	return doc.IfBreak{Break: breakDoc, Flat: flatDoc}
}

func join(sep doc.Doc, docs []doc.Doc) doc.Concat { return doc.Join(sep, docs) }

func align(n int, d doc.Doc) doc.Align { return doc.Align{Kind: doc.AlignWidth, Width: n, Contents: d} }

// rebalanceLogical turns a || (b || c) into (a || b) || c throughout the tree, as Prettier's
// parser does, so that the chain is printed flat with its comments in place. The two mean
// the same.
func rebalanceLogical(n js.INode) {
	if b, ok := n.(*js.BinaryExpr); ok && isLogical(b.Op) {
		for {
			right, ok := unwrap(b.Y).(*js.BinaryExpr)
			if !ok || right.Op != b.Op {
				break
			}
			left := &js.BinaryExpr{Loc: js.Loc{Start: b.X.Location().Start, End: right.X.Location().End}, Op: b.Op, X: b.X, Y: right.X}
			b.X, b.Y = left, right.Y
		}
	}
	for _, c := range js.Children(n) {
		rebalanceLogical(c)
	}
}
