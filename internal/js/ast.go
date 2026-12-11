package js

import (
	"bytes"
	"strings"
)

// AST is the full ECMAScript abstract syntax tree.
type AST struct {
	BlockStmt // module, spanning the whole source

	// Comments holds every comment in source order, including a leading shebang line.
	// Comments are not part of the tree; the formatter attaches them to nodes by position.
	Comments []Comment
}

func (ast AST) String() string {
	var s strings.Builder
	for i, item := range ast.BlockStmt.List {
		if i != 0 {
			s.WriteString(" ")
		}
		s.WriteString(item.String())
	}
	return s.String()
}

// Var is a use or declaration of an identifier. Every occurrence in the source is its own Var.
type Var struct {
	Loc
	Data []byte
}

func (v Var) String() string {
	return string(v.Data)
}

////////////////////////////////////////////////////////////////

// Loc is the byte range [Start, End) of a node in the source.
type Loc struct {
	Start, End int
}

// Location returns the node's byte range in the source.
func (l Loc) Location() Loc {
	return l
}

// INode is an interface for AST nodes
type INode interface {
	String() string
	Location() Loc
}

// IStmt is a dummy interface for statements.
type IStmt interface {
	INode
	stmtNode()
}

// IBinding is a dummy interface for bindings.
type IBinding interface {
	INode
	bindingNode()
}

// IExpr is a dummy interface for expressions.
type IExpr interface {
	INode
	exprNode()
}

////////////////////////////////////////////////////////////////

// Comment is a line comment (//), block comment (/* */), HTML-like comment (<!-- or -->), or shebang (#!).
// Value is the comment's full source text, including its delimiters.
type Comment struct {
	Loc
	Value []byte
}

func (n Comment) String() string {
	return "Comment(" + string(n.Value) + ")"
}

// BlockStmt is a block statement.
type BlockStmt struct {
	Loc
	List []IStmt
}

func (n BlockStmt) String() string {
	var s strings.Builder
	s.WriteString("Stmt({")
	for _, item := range n.List {
		s.WriteString(" " + item.String())
	}
	return s.String() + " })"
}

// EmptyStmt is an empty statement.
type EmptyStmt struct {
	Loc
}

func (n EmptyStmt) String() string {
	return "Stmt()"
}

// ExprStmt is an expression statement.
type ExprStmt struct {
	Loc
	Value IExpr
}

func (n ExprStmt) String() string {
	val := n.Value.String()
	if val[0] == '(' && val[len(val)-1] == ')' {
		return "Stmt" + n.Value.String()
	}
	return "Stmt(" + n.Value.String() + ")"
}

// IfStmt is an if statement.
type IfStmt struct {
	Loc
	Cond IExpr
	Body IStmt
	Else IStmt // can be nil
}

func (n IfStmt) String() string {
	s := "Stmt(if " + n.Cond.String() + " " + n.Body.String()
	if n.Else != nil {
		s += " else " + n.Else.String()
	}
	return s + ")"
}

// DoWhileStmt is a do-while iteration statement.
type DoWhileStmt struct {
	Loc
	Cond IExpr
	Body IStmt
}

func (n DoWhileStmt) String() string {
	return "Stmt(do " + n.Body.String() + " while " + n.Cond.String() + ")"
}

// WhileStmt is a while iteration statement.
type WhileStmt struct {
	Loc
	Cond IExpr
	Body IStmt
}

func (n WhileStmt) String() string {
	return "Stmt(while " + n.Cond.String() + " " + n.Body.String() + ")"
}

// ForStmt is a regular for iteration statement.
type ForStmt struct {
	Loc
	Init IExpr // can be nil
	Cond IExpr // can be nil
	Post IExpr // can be nil
	Body IStmt
}

func (n ForStmt) String() string {
	s := "Stmt(for"
	if n.Init != nil {
		s += " " + n.Init.String()
	}
	s += " ;"
	if n.Cond != nil {
		s += " " + n.Cond.String()
	}
	s += " ;"
	if n.Post != nil {
		s += " " + n.Post.String()
	}
	return s + " " + n.Body.String() + ")"
}

// ForInStmt is a for-in iteration statement.
type ForInStmt struct {
	Loc
	Init  IExpr
	Value IExpr
	Body  IStmt
}

func (n ForInStmt) String() string {
	return "Stmt(for " + n.Init.String() + " in " + n.Value.String() + " " + n.Body.String() + ")"
}

// ForOfStmt is a for-of iteration statement.
type ForOfStmt struct {
	Loc
	Await bool
	Init  IExpr
	Value IExpr
	Body  IStmt
}

func (n ForOfStmt) String() string {
	s := "Stmt(for"
	if n.Await {
		s += " await"
	}
	return s + " " + n.Init.String() + " of " + n.Value.String() + " " + n.Body.String() + ")"
}

// CaseClause is a case clause or default clause for a switch statement.
type CaseClause struct {
	Loc
	TokenType
	Cond IExpr // can be nil
	List []IStmt
}

func (n CaseClause) String() string {
	var s strings.Builder
	s.WriteString(" Clause(" + n.TokenType.String())
	if n.Cond != nil {
		s.WriteString(" " + n.Cond.String())
	}
	for _, item := range n.List {
		s.WriteString(" " + item.String())
	}
	return s.String() + ")"
}

// SwitchStmt is a switch statement.
type SwitchStmt struct {
	Loc
	Init IExpr
	List []CaseClause
}

func (n SwitchStmt) String() string {
	var s strings.Builder
	s.WriteString("Stmt(switch " + n.Init.String())
	for _, clause := range n.List {
		s.WriteString(clause.String())
	}
	return s.String() + ")"
}

// BranchStmt is a continue or break statement.
type BranchStmt struct {
	Loc
	Type  TokenType
	Label *Var // can be nil
}

func (n BranchStmt) String() string {
	s := "Stmt(" + n.Type.String()
	if n.Label != nil {
		s += " " + n.Label.String()
	}
	return s + ")"
}

// ReturnStmt is a return statement.
type ReturnStmt struct {
	Loc
	Value IExpr // can be nil
}

func (n ReturnStmt) String() string {
	s := "Stmt(return"
	if n.Value != nil {
		s += " " + n.Value.String()
	}
	return s + ")"
}

// WithStmt is a with statement.
type WithStmt struct {
	Loc
	Cond IExpr
	Body IStmt
}

func (n WithStmt) String() string {
	return "Stmt(with " + n.Cond.String() + " " + n.Body.String() + ")"
}

// LabelledStmt is a labelled statement.
type LabelledStmt struct {
	Loc
	Label *Var
	Value IStmt
}

func (n LabelledStmt) String() string {
	return "Stmt(" + n.Label.String() + " : " + n.Value.String() + ")"
}

// ThrowStmt is a throw statement.
type ThrowStmt struct {
	Loc
	Value IExpr
}

func (n ThrowStmt) String() string {
	return "Stmt(throw " + n.Value.String() + ")"
}

// TryStmt is a try statement. There is no node for the catch clause: Binding and Catch are its
// parameter and block, and both are nil when there is no catch clause. Binding is also nil for `catch {}`.
type TryStmt struct {
	Loc
	Body    *BlockStmt
	Binding IBinding   // can be nil
	Catch   *BlockStmt // can be nil
	Finally *BlockStmt // can be nil
}

func (n TryStmt) String() string {
	s := "Stmt(try " + n.Body.String()
	if n.Catch != nil {
		s += " catch"
		if n.Binding != nil {
			s += " Binding(" + n.Binding.String() + ")"
		}
		s += " " + n.Catch.String()
	}
	if n.Finally != nil {
		s += " finally " + n.Finally.String()
	}
	return s + ")"
}

// DebuggerStmt is a debugger statement.
type DebuggerStmt struct {
	Loc
}

func (n DebuggerStmt) String() string {
	return "Stmt(debugger)"
}

// Alias is a name space import or import/export specifier for import/export statements.
// The Alias has a range, but its two names do not have ranges of their own.
type Alias struct {
	Loc
	Name    []byte // can be nil
	Binding []byte // can be nil
}

func (alias Alias) String() string {
	s := ""
	if alias.Name != nil {
		s += string(alias.Name) + " as "
	}
	return s + string(alias.Binding)
}

// ImportAttribute is a key and value in the with clause of an import or export statement, such as type: "json".
type ImportAttribute struct {
	Loc
	Key   *LiteralExpr // identifier name or string literal
	Value *LiteralExpr // string literal
}

func (attr ImportAttribute) String() string {
	return attr.Key.String() + ": " + attr.Value.String()
}

func importAttributesString(attrs []ImportAttribute) string {
	s := "with {"
	for i, attr := range attrs {
		if i != 0 {
			s += " ,"
		}
		s += " " + attr.String()
	}
	return s + " }"
}

// ImportStmt is an import statement.
type ImportStmt struct {
	Loc
	List       []Alias
	Default    *Var              // can be nil
	Module     *LiteralExpr      // string literal
	Attributes []ImportAttribute // nil if there is no with clause
}

func (n ImportStmt) String() string {
	var s strings.Builder
	s.WriteString("Stmt(import")
	if n.Default != nil {
		s.WriteString(" " + n.Default.String())
		if n.List != nil {
			s.WriteString(" ,")
		}
	}
	if len(n.List) == 1 && len(n.List[0].Name) == 1 && n.List[0].Name[0] == '*' {
		s.WriteString(" " + n.List[0].String())
	} else if n.List != nil {
		s.WriteString(" {")
		for i, item := range n.List {
			if i != 0 {
				s.WriteString(" ,")
			}
			if item.Binding != nil {
				s.WriteString(" " + item.String())
			}
		}
		s.WriteString(" }")
	}
	if n.Default != nil || n.List != nil {
		s.WriteString(" from")
	}
	s.WriteString(" " + n.Module.String())
	if n.Attributes != nil {
		s.WriteString(" " + importAttributesString(n.Attributes))
	}
	return s.String() + ")"
}

// ExportStmt is an export statement.
type ExportStmt struct {
	Loc
	List       []Alias
	Module     *LiteralExpr // string literal, can be nil
	Default    bool
	Decl       IExpr
	Attributes []ImportAttribute // nil if there is no with clause
}

func (n ExportStmt) String() string {
	s := "Stmt(export"
	if n.Decl != nil {
		if n.Default {
			s += " default"
		}
		return s + " " + n.Decl.String() + ")"
	} else if len(n.List) == 1 && (len(n.List[0].Name) == 1 && n.List[0].Name[0] == '*' || n.List[0].Name == nil && len(n.List[0].Binding) == 1 && n.List[0].Binding[0] == '*') {
		s += " " + n.List[0].String()
	} else if 0 < len(n.List) {
		s += " {"
		for i, item := range n.List {
			if i != 0 {
				s += " ,"
			}
			if item.Binding != nil {
				s += " " + item.String()
			}
		}
		s += " }"
	}
	if n.Module != nil {
		s += " from " + n.Module.String()
	}
	if n.Attributes != nil {
		s += " " + importAttributesString(n.Attributes)
	}
	return s + ")"
}

// DirectivePrologueStmt is a string literal at the beginning of a function or module (usually "use strict").
type DirectivePrologueStmt struct {
	Loc
	Value []byte
}

func (n DirectivePrologueStmt) String() string {
	return "Stmt(" + string(n.Value) + ")"
}

func (n BlockStmt) stmtNode()             {}
func (n EmptyStmt) stmtNode()             {}
func (n ExprStmt) stmtNode()              {}
func (n IfStmt) stmtNode()                {}
func (n DoWhileStmt) stmtNode()           {}
func (n WhileStmt) stmtNode()             {}
func (n ForStmt) stmtNode()               {}
func (n ForInStmt) stmtNode()             {}
func (n ForOfStmt) stmtNode()             {}
func (n SwitchStmt) stmtNode()            {}
func (n BranchStmt) stmtNode()            {}
func (n ReturnStmt) stmtNode()            {}
func (n WithStmt) stmtNode()              {}
func (n LabelledStmt) stmtNode()          {}
func (n ThrowStmt) stmtNode()             {}
func (n TryStmt) stmtNode()               {}
func (n DebuggerStmt) stmtNode()          {}
func (n ImportStmt) stmtNode()            {}
func (n ExportStmt) stmtNode()            {}
func (n DirectivePrologueStmt) stmtNode() {}

////////////////////////////////////////////////////////////////

// PropertyName is a property name for binding properties, method names, and in object literals.
type PropertyName struct {
	Loc
	Literal  LiteralExpr
	Computed IExpr // can be nil
}

// IsSet returns true is PropertyName is not nil.
func (n PropertyName) IsSet() bool {
	return n.IsComputed() || n.Literal.TokenType != ErrorToken
}

// IsComputed returns true if PropertyName is computed.
func (n PropertyName) IsComputed() bool {
	return n.Computed != nil
}

// IsIdent returns true if PropertyName equals the given identifier name.
func (n PropertyName) IsIdent(data []byte) bool {
	return !n.IsComputed() && n.Literal.TokenType == IdentifierToken && bytes.Equal(data, n.Literal.Data)
}

func (n PropertyName) String() string {
	if n.Computed != nil {
		val := n.Computed.String()
		if val[0] == '(' {
			return "[" + val[1:len(val)-1] + "]"
		}
		return "[" + val + "]"
	}
	return string(n.Literal.Data)
}

// BindingArray is an array binding pattern.
type BindingArray struct {
	Loc
	List []BindingElement
	Rest IBinding // can be nil
}

func (n BindingArray) String() string {
	var s strings.Builder
	s.WriteString("[")
	for i, item := range n.List {
		if i != 0 {
			s.WriteString(",")
		}
		s.WriteString(" " + item.String())
	}
	if n.Rest != nil {
		if len(n.List) != 0 {
			s.WriteString(",")
		}
		s.WriteString(" ...Binding(" + n.Rest.String() + ")")
	} else if 0 < len(n.List) && n.List[len(n.List)-1].Binding == nil {
		s.WriteString(",")
	}
	return s.String() + " ]"
}

// BindingObjectItem is a binding property.
type BindingObjectItem struct {
	Loc
	Key       *PropertyName // can be nil
	Value     BindingElement
	Shorthand bool // written as `{a}` or `{a = 1}` rather than `{a: a}`
}

func (n BindingObjectItem) String() string {
	s := ""
	if n.Key != nil && !n.Shorthand {
		s += " " + n.Key.String() + ":"
	}
	return s + " " + n.Value.String()
}

// BindingObject is an object binding pattern.
type BindingObject struct {
	Loc
	List []BindingObjectItem
	Rest *Var // can be nil
}

func (n BindingObject) String() string {
	var s strings.Builder
	s.WriteString("{")
	for i, item := range n.List {
		if i != 0 {
			s.WriteString(",")
		}
		s.WriteString(item.String())
	}
	if n.Rest != nil {
		if len(n.List) != 0 {
			s.WriteString(",")
		}
		s.WriteString(" ...Binding(" + string(n.Rest.Data) + ")")
	}
	return s.String() + " }"
}

// BindingElement is a binding element.
type BindingElement struct {
	Loc
	Binding IBinding // can be nil (in case of ellision)
	Default IExpr    // can be nil
}

func (n BindingElement) String() string {
	if n.Binding == nil {
		return "Binding()"
	}
	s := "Binding(" + n.Binding.String()
	if n.Default != nil {
		s += " = " + n.Default.String()
	}
	return s + ")"
}

func (v *Var) bindingNode()          {}
func (n BindingArray) bindingNode()  {}
func (n BindingObject) bindingNode() {}

////////////////////////////////////////////////////////////////

// VarDecl is a variable statement or lexical declaration: var, let, const, using, or await using.
type VarDecl struct {
	Loc
	TokenType      // VarToken, LetToken, ConstToken, or UsingToken
	Await     bool // await using
	List      []BindingElement
}

func (n VarDecl) String() string {
	var s strings.Builder
	s.WriteString("Decl(")
	if n.Await {
		s.WriteString("await ")
	}
	s.WriteString(n.TokenType.String())
	for _, item := range n.List {
		s.WriteString(" " + item.String())
	}
	return s.String() + ")"
}

// Params is a list of parameters for functions, methods, and arrow function.
type Params struct {
	Loc
	List []BindingElement
	Rest IBinding // can be nil
}

func (n Params) String() string {
	var s strings.Builder
	s.WriteString("Params(")
	for i, item := range n.List {
		if i != 0 {
			s.WriteString(", ")
		}
		s.WriteString(item.String())
	}
	if n.Rest != nil {
		if len(n.List) != 0 {
			s.WriteString(", ")
		}
		s.WriteString("...Binding(" + n.Rest.String() + ")")
	}
	return s.String() + ")"
}

// FuncDecl is an (async) (generator) function declaration or expression.
// As a declaration, its range includes a `;` that follows it on the same line, as in `function f() {};`.
type FuncDecl struct {
	Loc
	Async     bool
	Generator bool
	Name      *Var // can be nil
	Params    Params
	Body      BlockStmt
}

func (n FuncDecl) String() string {
	s := "Decl("
	if n.Async {
		s += "async function"
	} else {
		s += "function"
	}
	if n.Generator {
		s += "*"
	}
	if n.Name != nil {
		s += " " + string(n.Name.Data)
	}
	return s + " " + n.Params.String() + " " + n.Body.String() + ")"
}

// ClassElementName is either a private method/field or a property name for a method/field.
type ClassElementName struct {
	PropertyName
	Private *Var // can be nil
}

func (n ClassElementName) String() string {
	if n.Private != nil {
		return n.Private.String()
	} else {
		return n.PropertyName.String()
	}
}

// MethodDecl is a method definition in a class declaration.
type MethodDecl struct {
	Loc
	Static    bool
	Async     bool
	Generator bool
	Get       bool
	Set       bool
	Name      ClassElementName
	Params    Params
	Body      BlockStmt
}

func (n MethodDecl) String() string {
	s := ""
	if n.Static {
		s += " static"
	}
	if n.Async {
		s += " async"
	}
	if n.Generator {
		s += " *"
	}
	if n.Get {
		s += " get"
	}
	if n.Set {
		s += " set"
	}
	s += " " + n.Name.String() + " " + n.Params.String() + " " + n.Body.String()
	return "Method(" + s[1:] + ")"
}

// Field is a field definition in a class declaration.
type Field struct {
	Loc
	Static bool
	Name   ClassElementName
	Init   IExpr // can be nil
}

func (n Field) String() string {
	s := "Field("
	if n.Static {
		s += "static "
	}
	s += n.Name.String()
	if n.Init != nil {
		s += " = " + n.Init.String()
	}
	return s + ")"
}

// ClassElement is a class element that is either a static block, a field definition, or a class method
type ClassElement struct {
	Loc
	StaticBlock *BlockStmt  // can be nil
	Method      *MethodDecl // can be nil
	Field
}

func (n ClassElement) String() string {
	if n.StaticBlock != nil {
		return "Static(" + n.StaticBlock.String() + ")"
	} else if n.Method != nil {
		return n.Method.String()
	}
	return n.Field.String()
}

// ClassDecl is a class declaration or expression.
// As a declaration, its range includes a `;` that follows it on the same line, as in `class A {};`.
type ClassDecl struct {
	Loc
	Name    *Var  // can be nil
	Extends IExpr // can be nil
	List    []ClassElement
}

func (n ClassDecl) String() string {
	var s strings.Builder
	s.WriteString("Decl(class")
	if n.Name != nil {
		s.WriteString(" " + string(n.Name.Data))
	}
	if n.Extends != nil {
		s.WriteString(" extends " + n.Extends.String())
	}
	for _, item := range n.List {
		s.WriteString(" " + item.String())
	}
	return s.String() + ")"
}

func (n VarDecl) stmtNode()   {}
func (n FuncDecl) stmtNode()  {}
func (n ClassDecl) stmtNode() {}

func (n VarDecl) exprNode()    {} // not a real IExpr, used for ForInit and ExportDecl
func (n FuncDecl) exprNode()   {}
func (n ClassDecl) exprNode()  {}
func (n MethodDecl) exprNode() {} // not a real IExpr, used for ObjectExpression PropertyName

////////////////////////////////////////////////////////////////

// LiteralExpr can be this, null, boolean, numeric, string, or regular expression literals.
type LiteralExpr struct {
	Loc
	TokenType
	Data []byte
}

func (n LiteralExpr) String() string {
	return string(n.Data)
}

// Element is an array literal element.
type Element struct {
	Loc
	Value  IExpr // can be nil
	Spread bool
}

func (n Element) String() string {
	s := ""
	if n.Value != nil {
		if n.Spread {
			s += "..."
		}
		s += n.Value.String()
	}
	return s
}

// ArrayExpr is an array literal.
type ArrayExpr struct {
	Loc
	List []Element
}

func (n ArrayExpr) String() string {
	var s strings.Builder
	s.WriteString("[")
	for i, item := range n.List {
		if i != 0 {
			s.WriteString(", ")
		}
		if item.Value != nil {
			if item.Spread {
				s.WriteString("...")
			}
			s.WriteString(item.Value.String())
		}
	}
	if 0 < len(n.List) && n.List[len(n.List)-1].Value == nil {
		s.WriteString(",")
	}
	return s.String() + "]"
}

// Property is a property definition in an object literal.
type Property struct {
	Loc
	// either Name or Spread are set. When Spread is set then Value is AssignmentExpression
	// if Init is set then Value is IdentifierReference, otherwise it can also be MethodDefinition
	Name      *PropertyName // can be nil
	Spread    bool
	Value     IExpr // Var, MethodDecl, AssignExpr, or IdentExpr
	Init      IExpr // can be nil
	Shorthand bool  // written as `{a}` or `{a = 1}` rather than `{a: a}`
}

func (n Property) String() string {
	s := ""
	if n.Name != nil && !n.Shorthand {
		s += n.Name.String() + ": "
	} else if n.Spread {
		s += "..."
	}
	s += n.Value.String()
	if n.Init != nil {
		s += " = " + n.Init.String()
	}
	return s
}

// ObjectExpr is an object literal.
type ObjectExpr struct {
	Loc
	List []Property
}

func (n ObjectExpr) String() string {
	var s strings.Builder
	s.WriteString("{")
	for i, item := range n.List {
		if i != 0 {
			s.WriteString(", ")
		}
		s.WriteString(item.String())
	}
	return s.String() + "}"
}

// TemplatePart is a template head or middle.
type TemplatePart struct {
	Loc
	Value []byte
	Expr  IExpr
}

func (n TemplatePart) String() string {
	return string(n.Value) + n.Expr.String()
}

// TemplateExpr is a template literal or member/call expression, super property, or optional chain with template literal.
type TemplateExpr struct {
	Loc
	Tag      IExpr // can be nil
	List     []TemplatePart
	Tail     []byte
	Optional bool
}

func (n TemplateExpr) String() string {
	var s strings.Builder
	if n.Tag != nil {
		s.WriteString(n.Tag.String())
		if n.Optional {
			s.WriteString("?.")
		}
	}
	for _, item := range n.List {
		s.WriteString(item.String())
	}
	return s.String() + string(n.Tail)
}

// GroupExpr is a parenthesized expression.
type GroupExpr struct {
	Loc
	X IExpr

	// TypeCast is set by the formatter on parentheses that follow a type cast comment,
	// /** @type {T} */ (x), which are part of the cast and kept.
	TypeCast bool
}

func (n GroupExpr) String() string {
	return "(" + n.X.String() + ")"
}

// IndexExpr is a member/call expression, super property, or optional chain with an index expression.
type IndexExpr struct {
	Loc
	X        IExpr
	Y        IExpr
	Optional bool
}

func (n IndexExpr) String() string {
	if n.Optional {
		return "(" + n.X.String() + "?.[" + n.Y.String() + "])"
	}
	return "(" + n.X.String() + "[" + n.Y.String() + "])"
}

// DotExpr is a member/call expression, super property, or optional chain with a dot expression.
type DotExpr struct {
	Loc
	X        IExpr
	Y        IExpr // *LiteralExpr (an identifier name) or *Var (a private name)
	Optional bool
}

func (n DotExpr) String() string {
	if n.Optional {
		return "(" + n.X.String() + "?." + n.Y.String() + ")"
	}
	return "(" + n.X.String() + "." + n.Y.String() + ")"
}

// NewTargetExpr is a new target meta property.
type NewTargetExpr struct {
	Loc
}

func (n NewTargetExpr) String() string {
	return "(new.target)"
}

// ImportMetaExpr is a import meta meta property.
type ImportMetaExpr struct {
	Loc
}

func (n ImportMetaExpr) String() string {
	return "(import.meta)"
}

type Arg struct {
	Loc
	Value IExpr
	Rest  bool
}

func (n Arg) String() string {
	s := ""
	if n.Rest {
		s += "..."
	}
	return s + n.Value.String()
}

// Args is a list of arguments as used by new and call expressions.
type Args struct {
	Loc
	List []Arg
}

func (n Args) String() string {
	var s strings.Builder
	s.WriteString("(")
	for i, item := range n.List {
		if i != 0 {
			s.WriteString(", ")
		}
		s.WriteString(item.String())
	}
	return s.String() + ")"
}

// NewExpr is a new expression or new member expression.
type NewExpr struct {
	Loc
	X    IExpr
	Args *Args // can be nil
}

func (n NewExpr) String() string {
	if n.Args != nil {
		return "(new " + n.X.String() + n.Args.String() + ")"
	}
	return "(new " + n.X.String() + ")"
}

// CallExpr is a call expression.
type CallExpr struct {
	Loc
	X        IExpr
	Args     Args
	Optional bool
}

func (n CallExpr) String() string {
	if n.Optional {
		return "(" + n.X.String() + "?." + n.Args.String() + ")"
	}
	return "(" + n.X.String() + n.Args.String() + ")"
}

// UnaryExpr is an update or unary expression.
type UnaryExpr struct {
	Loc
	Op TokenType
	X  IExpr
}

func (n UnaryExpr) String() string {
	if n.Op == PostIncrToken || n.Op == PostDecrToken {
		return "(" + n.X.String() + n.Op.String() + ")"
	} else if IsIdentifierName(n.Op) {
		return "(" + n.Op.String() + " " + n.X.String() + ")"
	}
	return "(" + n.Op.String() + n.X.String() + ")"
}

// BinaryExpr is a binary expression.
type BinaryExpr struct {
	Loc
	Op   TokenType
	X, Y IExpr
}

func (n BinaryExpr) String() string {
	if IsIdentifierName(n.Op) {
		return "(" + n.X.String() + " " + n.Op.String() + " " + n.Y.String() + ")"
	}
	return "(" + n.X.String() + n.Op.String() + n.Y.String() + ")"
}

// CondExpr is a conditional expression.
type CondExpr struct {
	Loc
	Cond, X, Y IExpr
}

func (n CondExpr) String() string {
	return "(" + n.Cond.String() + " ? " + n.X.String() + " : " + n.Y.String() + ")"
}

// YieldExpr is a yield expression.
type YieldExpr struct {
	Loc
	Generator bool
	X         IExpr // can be nil
}

func (n YieldExpr) String() string {
	if n.X == nil {
		return "(yield)"
	}
	s := "(yield"
	if n.Generator {
		s += "*"
	}
	return s + " " + n.X.String() + ")"
}

// ArrowFunc is an (async) arrow function.
type ArrowFunc struct {
	Loc
	Async  bool
	Params Params
	Body   *BlockStmt // nil when the body is an expression
	Expr   IExpr      // the expression body, nil when the body is a block
}

func (n ArrowFunc) String() string {
	s := "("
	if n.Async {
		s += "async "
	}
	if n.Expr != nil {
		return s + n.Params.String() + " => " + n.Expr.String() + ")"
	}
	return s + n.Params.String() + " => " + n.Body.String() + ")"
}

// CommaExpr is a series of comma expressions.
type CommaExpr struct {
	Loc
	List []IExpr
}

func (n CommaExpr) String() string {
	var s strings.Builder
	s.WriteString("(")
	for i, item := range n.List {
		if i != 0 {
			s.WriteString(",")
		}
		s.WriteString(item.String())
	}
	return s.String() + ")"
}

func (v *Var) exprNode()           {}
func (n LiteralExpr) exprNode()    {}
func (n ArrayExpr) exprNode()      {}
func (n ObjectExpr) exprNode()     {}
func (n TemplateExpr) exprNode()   {}
func (n GroupExpr) exprNode()      {}
func (n DotExpr) exprNode()        {}
func (n IndexExpr) exprNode()      {}
func (n NewTargetExpr) exprNode()  {}
func (n ImportMetaExpr) exprNode() {}
func (n NewExpr) exprNode()        {}
func (n CallExpr) exprNode()       {}
func (n UnaryExpr) exprNode()      {}
func (n BinaryExpr) exprNode()     {}
func (n CondExpr) exprNode()       {}
func (n YieldExpr) exprNode()      {}
func (n ArrowFunc) exprNode()      {}
func (n CommaExpr) exprNode()      {}
