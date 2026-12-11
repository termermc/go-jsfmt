package printer

import (
	"strings"

	"pkg.termer.net/jsfmt/internal/doc"
	"pkg.termer.net/jsfmt/internal/js"
)

// importStmt prints an import declaration, as Prettier's printImportDeclaration.
func (p *printer) importStmt(n *js.ImportStmt) doc.Doc {
	parts := doc.Concat{txt("import")}
	hasSpecifiers := n.Default != nil || len(n.List) > 0 || n.List != nil && p.importHasFrom(n)
	if hasSpecifiers {
		var standalone []doc.Doc
		var grouped []doc.Doc
		if n.Default != nil {
			standalone = append(standalone, p.print(n.Default, "specifiers"))
		}
		for i := range n.List {
			a := &n.List[i]
			if string(a.Name) == "*" {
				standalone = append(standalone, p.printAs(a, "specifiers", func() doc.Doc { return txt("* as " + string(a.Binding)) }))
			} else {
				grouped = append(grouped, p.printAs(a, "specifiers", func() doc.Doc { return p.specifier(*a) }))
			}
		}
		parts = append(parts, p.specifiers(standalone, grouped))
		parts = append(parts, txt(" from"))
	}
	parts = append(parts, txt(" "), p.print(n.Module, "source"), p.importAttributes(n.Module, n.Attributes), p.semi())
	return parts
}

// importHasFrom reports whether an import without specifiers is written import {} from "a".
func (p *printer) importHasFrom(n *js.ImportStmt) bool {
	text := strings.TrimSpace(string(p.src[n.Location().Start:n.Module.Location().Start]))
	return strings.HasSuffix(text, "from")
}

// specifier prints an import or export specifier other than a namespace.
func (p *printer) specifier(a js.Alias) doc.Doc {
	name := func(b []byte) string {
		s := string(b)
		if strings.HasPrefix(s, `"`) || strings.HasPrefix(s, "'") {
			return p.str(s)
		}
		return s
	}
	if a.Name == nil || string(a.Name) == string(a.Binding) {
		return txt(name(a.Binding))
	}
	return txt(name(a.Name) + " as " + name(a.Binding))
}

// specifiers prints the specifiers of an import or export declaration, as Prettier's
// printModuleSpecifiers.
func (p *printer) specifiers(standalone, grouped []doc.Doc) doc.Doc {
	parts := doc.Concat{txt(" "), join(txt(", "), standalone)}
	if len(grouped) == 0 {
		if len(standalone) == 0 {
			parts = append(parts, txt("{}"))
		}
		return parts
	}
	if len(standalone) > 0 {
		parts = append(parts, txt(", "))
	}
	if len(grouped) > 1 || len(standalone) > 0 {
		spacing := softline
		if p.opts.BracketSpacing {
			spacing = line
		}
		var comma doc.Doc = txt("")
		if p.opts.TrailingComma != "none" {
			comma = ifBreak(txt(","), txt(""))
		}
		return append(parts, group(txt("{"), indent(spacing, join(cat(txt(","), line), grouped)), comma, spacing, txt("}")))
	}
	space := ""
	if p.opts.BracketSpacing {
		space = " "
	}
	return append(parts, txt("{"+space), grouped[0], txt(space+"}"))
}

// importAttributes prints the with clause of an import or export declaration.
func (p *printer) importAttributes(module *js.LiteralExpr, attrs []js.ImportAttribute) doc.Doc {
	if attrs == nil {
		return txt("")
	}
	var names []*js.PropertyName
	for i := range attrs {
		names = append(names, &js.PropertyName{Loc: attrs[i].Key.Loc, Literal: *attrs[i].Key})
	}
	var items []objectItem
	for i := range attrs {
		a := &attrs[i]
		d := p.printAs(a, "attributes", func() doc.Doc {
			return cat(p.key(names[i], names, true), txt(": "), p.print(a.Value, "value"))
		})
		items = append(items, objectItem{d, a.Location().End})
	}
	shouldBreak := false
	if len(attrs) > 0 && p.opts.ObjectWrapKeep {
		brace := strings.LastIndexByte(string(p.src[:attrs[0].Location().Start]), '{')
		shouldBreak = brace >= 0 && p.hasNewlineBetween(brace, attrs[0].Location().Start)
	}
	d := p.objectLike(nil, items, true, shouldBreak, false)
	if len(attrs) == 1 && attrKeyIs(attrs[0].Key, "type") {
		d = doc.RemoveLines(d)
	}
	return cat(txt(" with "), d)
}

func attrKeyIs(key *js.LiteralExpr, name string) bool {
	s := string(key.Data)
	if key.TokenType == js.StringToken {
		s = s[1 : len(s)-1]
	}
	return s == name
}

// exportStmt prints an export declaration, as Prettier's printExportDeclaration.
func (p *printer) exportStmt(n *js.ExportStmt) doc.Doc {
	parts := doc.Concat{txt("export")}
	if n.Default {
		parts = append(parts, txt(" default"))
	}
	if d := p.danglingComments(n, danglingOpts{}); d != nil {
		parts = append(parts, txt(" "), d)
		if p.danglingEndsWithLineComment(n) {
			parts = append(parts, hardline)
		}
	}
	if n.Decl != nil {
		parts = append(parts, txt(" "), p.print(n.Decl, "declaration"))
		if n.Default {
			switch n.Decl.(type) {
			case *js.FuncDecl, *js.ClassDecl:
			default:
				parts = append(parts, p.semi())
			}
		}
		return parts
	}
	if len(n.List) == 1 && (string(n.List[0].Name) == "*" || n.List[0].Name == nil && string(n.List[0].Binding) == "*") {
		parts = append(parts, txt(" *"))
		if a := n.List[0]; a.Name != nil {
			parts = append(parts, txt(" as "), p.specifier(js.Alias{Binding: a.Binding}))
		}
	} else {
		var grouped []doc.Doc
		for i := range n.List {
			a := &n.List[i]
			grouped = append(grouped, p.printAs(a, "specifiers", func() doc.Doc { return p.specifier(*a) }))
		}
		parts = append(parts, p.specifiers(nil, grouped))
	}
	if n.Module != nil {
		parts = append(parts, txt(" from "), p.print(n.Module, "source"), p.importAttributes(n.Module, n.Attributes))
	}
	return append(parts, p.semi())
}
