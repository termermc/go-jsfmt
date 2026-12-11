package js

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"pkg.termer.net/jsfmt/internal/parse"
	"pkg.termer.net/jsfmt/internal/test"
)

// checkLocs walks the tree and reports nodes whose byte range is empty, falls outside their
// parent, or overlaps or comes before the previous sibling.
func checkLocs(t *testing.T, src string, n INode, parent Loc) {
	t.Helper()
	prevEnd := parent.Start
	for _, child := range Children(n) {
		loc := child.Location()
		name := reflect.TypeOf(child).String()
		if loc.End <= loc.Start {
			t.Errorf("%s has an empty range %v", name, loc)
		} else if loc.Start < parent.Start || parent.End < loc.End {
			t.Errorf("%s %v %q is outside its parent %v %q", name, loc, src[loc.Start:loc.End], parent, src[parent.Start:parent.End])
		} else if loc.Start < prevEnd {
			t.Errorf("%s %v %q overlaps or precedes its previous sibling, which ends at %d", name, loc, src[loc.Start:loc.End], prevEnd)
		} else {
			checkLocs(t, src, child, loc)
		}
		prevEnd = loc.End
	}
}

// TestLocations checks the byte ranges of every node of every valid parser test input.
func TestLocations(t *testing.T) {
	for _, tt := range parseTests {
		t.Run(tt.js, func(t *testing.T) {
			ast, err := Parse(parse.NewInputString(tt.js), Options{})
			test.Error(t, err)
			test.T(t, ast.Loc, Loc{0, len(tt.js)})
			checkLocs(t, tt.js, ast, ast.Loc)
		})
	}
}

// spans lists every node below n in preorder as `Type "source text"`.
func spans(src string, n INode, sb *strings.Builder) {
	for _, child := range Children(n) {
		loc := child.Location()
		name := strings.TrimPrefix(reflect.TypeOf(child).String(), "*js.")
		fmt.Fprintf(sb, "%s %q\n", name, src[loc.Start:loc.End])
		spans(src, child, sb)
	}
}

func TestLocationText(t *testing.T) {
	var tests = []struct {
		js       string
		expected string
	}{
		{"a = b + c;", `ExprStmt "a = b + c;"
BinaryExpr "a = b + c"
Var "a"
BinaryExpr "b + c"
Var "b"
Var "c"
`},
		{"f(a, ...b)", `ExprStmt "f(a, ...b)"
CallExpr "f(a, ...b)"
Var "f"
Args "(a, ...b)"
Arg "a"
Var "a"
Arg "...b"
Var "b"
`},
		{"x => x", `ExprStmt "x => x"
ArrowFunc "x => x"
Params "x"
BindingElement "x"
Var "x"
Var "x"
`},
		{"async (a = 1, {b}) => { return a }", `ExprStmt "async (a = 1, {b}) => { return a }"
ArrowFunc "async (a = 1, {b}) => { return a }"
Params "(a = 1, {b})"
BindingElement "a = 1"
Var "a"
LiteralExpr "1"
BindingElement "{b}"
BindingObject "{b}"
BindingObjectItem "b"
BindingElement "b"
Var "b"
BlockStmt "{ return a }"
ReturnStmt "return a"
Var "a"
`},
		{"o = {a, 'b': 1, [c]: 2, d() {}, ...e}", `ExprStmt "o = {a, 'b': 1, [c]: 2, d() {}, ...e}"
BinaryExpr "o = {a, 'b': 1, [c]: 2, d() {}, ...e}"
Var "o"
ObjectExpr "{a, 'b': 1, [c]: 2, d() {}, ...e}"
Property "a"
Var "a"
Property "'b': 1"
PropertyName "'b'"
LiteralExpr "'b'"
LiteralExpr "1"
Property "[c]: 2"
PropertyName "[c]"
Var "c"
LiteralExpr "2"
Property "d() {}"
MethodDecl "d() {}"
PropertyName "d"
LiteralExpr "d"
Params "()"
BlockStmt "{}"
Property "...e"
Var "e"
`},
		{"for (const x of y) z();", `ForOfStmt "for (const x of y) z();"
VarDecl "const x"
BindingElement "x"
Var "x"
Var "y"
ExprStmt "z();"
CallExpr "z()"
Var "z"
Args "()"
`},
		{"class A extends B { static #x = 1; get y() { return this.#x } }", `ClassDecl "class A extends B { static #x = 1; get y() { return this.#x } }"
Var "A"
Var "B"
ClassElement "static #x = 1"
Field "static #x = 1"
Var "#x"
LiteralExpr "1"
ClassElement "get y() { return this.#x }"
MethodDecl "get y() { return this.#x }"
PropertyName "y"
LiteralExpr "y"
Params "()"
BlockStmt "{ return this.#x }"
ReturnStmt "return this.#x"
DotExpr "this.#x"
LiteralExpr "this"
Var "#x"
`},
		{"import a, {b as c} from 'm' with {type: 'json'}", `ImportStmt "import a, {b as c} from 'm' with {type: 'json'}"
Var "a"
Alias "b as c"
LiteralExpr "'m'"
ImportAttribute "type: 'json'"
LiteralExpr "type"
LiteralExpr "'json'"
`},
		{"import 'side-effect'", `ImportStmt "import 'side-effect'"
LiteralExpr "'side-effect'"
`},
		{"export * as ns from \"m\"", `ExportStmt "export * as ns from \"m\""
Alias "* as ns"
LiteralExpr "\"m\""
`},
		{"outer: for (;;) { break outer }", `LabelledStmt "outer: for (;;) { break outer }"
Var "outer"
ForStmt "for (;;) { break outer }"
BlockStmt "{ break outer }"
BranchStmt "break outer"
Var "outer"
`},
		{"t = tag`a${b}c${d}e`", `ExprStmt "t = tag` + "`a${b}c${d}e`" + `"
BinaryExpr "t = tag` + "`a${b}c${d}e`" + `"
Var "t"
TemplateExpr "tag` + "`a${b}c${d}e`" + `"
Var "tag"
TemplatePart "` + "`a${b" + `"
Var "b"
TemplatePart "}c${d"
Var "d"
`},
		{"x = /re/g.test(s)", `ExprStmt "x = /re/g.test(s)"
BinaryExpr "x = /re/g.test(s)"
Var "x"
CallExpr "/re/g.test(s)"
DotExpr "/re/g.test"
LiteralExpr "/re/g"
LiteralExpr "test"
Args "(s)"
Arg "s"
Var "s"
`},
		{"(a, b)", `ExprStmt "(a, b)"
GroupExpr "(a, b)"
CommaExpr "a, b"
Var "a"
Var "b"
`},
	}
	for _, tt := range tests {
		t.Run(tt.js, func(t *testing.T) {
			ast, err := Parse(parse.NewInputString(tt.js), Options{})
			test.Error(t, err)
			var sb strings.Builder
			spans(tt.js, ast, &sb)
			test.String(t, sb.String(), tt.expected)
		})
	}
}

func TestComments(t *testing.T) {
	src := "#!/usr/bin/env node\n// line\na = /* block */ b; /*! bang */\n<!-- html\n/**\n * doc\n */\nf()"
	ast, err := Parse(parse.NewInputString(src), Options{})
	test.Error(t, err)
	var got []string
	for _, c := range ast.Comments {
		test.String(t, src[c.Start:c.End], string(c.Value))
		got = append(got, string(c.Value))
	}
	test.T(t, got, []string{"#!/usr/bin/env node", "// line", "/* block */", "/*! bang */", "<!-- html", "/**\n * doc\n */"})
	test.String(t, ast.String(), "Stmt(a=b) Stmt(f())")
}
