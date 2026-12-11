package printer

import (
	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// arrayItem is an element of an array literal or pattern: its node, or nil for a hole.
type arrayItem struct {
	node js.INode
	end  int
	kind string // the ESTree type, for the rule on arrays of objects and arrays
	size int    // the number of elements or properties of an object or array element
}

func (p *printer) array(n *js.ArrayExpr) doc.Doc {
	isPattern := p.isPatternPosition()
	var items []arrayItem
	for i := range n.List {
		el := &n.List[i]
		if el.Value == nil {
			items = append(items, arrayItem{})
			continue
		}
		item := arrayItem{node: el, end: el.Location().End}
		if !el.Spread && !isPattern {
			switch x := unwrap(el.Value).(type) {
			case *js.ObjectExpr:
				item.kind, item.size = "object", len(x.List)
			case *js.ArrayExpr:
				item.kind, item.size = "array", len(x.List)
			}
		}
		items = append(items, item)
	}
	canTrailingComma := true
	if isPattern && len(n.List) > 0 && n.List[len(n.List)-1].Spread {
		canTrailingComma = false // a rest element
	}
	return p.arrayLike(items, canTrailingComma, !isPattern && p.isConciselyPrintedArray(n))
}

// element prints an element of an array literal, which is the node being printed.
func (p *printer) element(el *js.Element) doc.Doc {
	if el.Spread {
		return cat(txt("..."), p.print(el.Value, "argument"))
	}
	return p.print(el.Value, "elements")
}

func (p *printer) bindingArray(n *js.BindingArray) doc.Doc {
	var items []arrayItem
	for i := range n.List {
		el := &n.List[i]
		if el.Binding == nil {
			items = append(items, arrayItem{})
			continue
		}
		items = append(items, arrayItem{node: el, end: el.Location().End})
	}
	if n.Rest != nil {
		items = append(items, arrayItem{node: restElement{n.Rest}, end: n.Rest.Location().End})
	}
	return p.arrayLike(items, n.Rest == nil, false)
}

// restElement is a rest element of an array pattern.
type restElement struct{ js.IBinding }

// arrayLike prints the brackets and elements of an array literal or pattern, as Prettier's
// printArray.
func (p *printer) arrayLike(items []arrayItem, canTrailingComma, concise bool) doc.Doc {
	if len(items) == 0 {
		owner, _ := p.node()
		return group(txt("["), p.danglingInList(owner, nil), txt("]"))
	}
	owner, _ := p.node()
	shouldBreak := len(items) > 1
	for i, item := range items {
		if item.kind == "" || item.size <= 1 || i+1 < len(items) && items[i+1].kind != item.kind {
			shouldBreak = false
			break
		}
	}
	shouldBreak = shouldBreak || p.hasComment(owner, cDangling|cLine)
	id := p.newID()
	var trailingComma doc.Doc = txt("")
	switch {
	case !canTrailingComma:
	case items[len(items)-1].node == nil:
		trailingComma = txt(",") // a trailing hole needs its comma
	case p.opts.TrailingComma == "none":
	case concise:
		trailingComma = doc.IfBreak{Break: txt(","), Flat: txt(""), GroupID: id}
	default:
		trailingComma = ifBreak(txt(","), txt(""))
	}

	printItem := func(item arrayItem) doc.Doc {
		switch n := item.node.(type) {
		case nil:
			return txt("")
		case *js.Element:
			return p.printAs(n, "elements", func() doc.Doc { return p.element(n) })
		case restElement:
			return p.restElement(n.IBinding, "argument")
		}
		return p.print(item.node, "elements")
	}

	var elements doc.Doc
	if concise {
		var parts []doc.Doc
		for i, item := range items {
			last := i == len(items)-1
			if last {
				parts = append(parts, cat(printItem(item), trailingComma))
			} else {
				parts = append(parts, cat(printItem(item), txt(",")))
				switch next := items[i+1].node; {
				case p.isNextLineEmpty(item.end):
					parts = append(parts, cat(hardline, hardline))
				case next != nil && p.hasComment(elementValue(next), cLeading|cLine):
					parts = append(parts, hardline)
				default:
					parts = append(parts, line)
				}
			}
		}
		elements = &doc.Fill{Parts: parts}
	} else {
		var parts doc.Concat
		for i, item := range items {
			if item.node == nil {
				parts = append(parts, txt(""))
			} else {
				parts = append(parts, group(printItem(item)))
			}
			if i < len(items)-1 {
				parts = append(parts, txt(","), line)
				if item.node != nil && p.isNextLineEmpty(item.end) {
					parts = append(parts, softline)
				}
			}
		}
		elements = cat(parts, trailingComma)
	}
	return &doc.Group{
		Contents: cat(txt("["), indent(softline, elements, orEmpty(p.danglingComments(owner, danglingOpts{}))), softline, txt("]")),
		Break:    shouldBreak,
		ID:       id,
	}
}

// isConciselyPrintedArray reports whether an array has only numbers, which are filled into
// lines rather than printed one per line.
func (p *printer) isConciselyPrintedArray(n *js.ArrayExpr) bool {
	if len(n.List) == 0 {
		return false
	}
	for _, el := range n.List {
		if el.Value == nil || el.Spread {
			return false
		}
		e := unwrapExpr(el.Value)
		if u, ok := e.(*js.UnaryExpr); ok && (u.Op == js.PosToken || u.Op == js.NegToken) {
			if p.hasComment(u.X, 0) {
				return false
			}
			e = unwrapExpr(u.X)
		}
		if exprType(e) != "NumericLiteral" {
			return false
		}
		// A line comment after an element, on the same line, cannot be filled.
		if p.hasCommentFn(el.Value, cTrailing|cLine, func(c *comment) bool { return !p.hasNewlineBackward(c.Start) }) {
			return false
		}
	}
	return true
}

// elementValue returns the expression of an array element, which holds its comments.
func elementValue(n js.INode) js.INode {
	if el, ok := n.(*js.Element); ok && !el.Spread {
		return unwrap(el.Value)
	}
	return n
}
