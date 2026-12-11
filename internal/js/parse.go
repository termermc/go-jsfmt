package js

import (
	"errors"
	"fmt"
	"io"

	"pkg.termer.net/jsfmt/internal/parse"
	"pkg.termer.net/jsfmt/internal/parse/buffer"
)

var NestedStmtLimit = 1000
var NestedExprLimit = 1000

type Options struct {
	Inline bool
}

// Parser is the state for the parser.
type Parser struct {
	l   *Lexer
	o   Options
	err error

	data                           []byte
	tt                             TokenType
	start, end                     int // byte range of the current token
	prevEnd                        int // end of the previous significant token
	prevLT                         bool
	in, await, yield, deflt, retrn bool
	assumeArrowFunc                bool
	allowDirectivePrologue         bool
	comments                       []Comment

	stmtLevel int
	exprLevel int
}

// Parse returns a JS AST tree of.
func Parse(r *parse.Input, o Options) (*AST, error) {
	ast := &AST{}
	p := &Parser{
		l:     NewLexer(r),
		o:     o,
		tt:    WhitespaceToken, // trick so that next() works
		in:    true,
		await: true,
		retrn: true, // allow return outside functions, as in CommonJS modules
	}

	if o.Inline {
		p.next()
		p.retrn = true
		p.allowDirectivePrologue = true
		for {
			if p.tt == ErrorToken {
				break
			}
			ast.BlockStmt.List = append(ast.BlockStmt.List, p.parseStmt(true))
		}
	} else {
		// catch shebang in first line, after a byte order mark if there is one
		bom := 0
		if r.Peek(0) == 0xEF && r.Peek(1) == 0xBB && r.Peek(2) == 0xBF {
			bom = 3
		}
		if r.Peek(bom) == '#' && r.Peek(bom+1) == '!' {
			r.Move(bom + 2)
			p.l.consumeSingleLineComment() // consume till end-of-line
			shebang := r.Shift()
			p.comments = append(p.comments, Comment{Loc: Loc{bom, len(shebang)}, Value: shebang[bom:]})
		}

		// parse JS module
		p.next()
		ast.BlockStmt = p.parseModule()
	}
	ast.BlockStmt.Loc = Loc{0, r.Len()}
	ast.Comments = p.comments

	if p.err != nil {
		offset := p.l.r.Offset() - len(p.data)
		return nil, parse.NewError(buffer.NewReader(p.l.r.Bytes()), offset, p.err.Error())
	} else if p.l.Err() != nil && p.l.Err() != io.EOF {
		return nil, p.l.Err()
	}
	return ast, nil
}

////////////////////////////////////////////////////////////////

func (p *Parser) next() {
	p.prevEnd = p.end
	p.prevLT = false
	p.tt, p.data = p.l.Next()
Loop:
	for {
		switch p.tt {
		case WhitespaceToken:
			// no-op
		case LineTerminatorToken:
			p.prevLT = true
		case CommentToken, CommentLineTerminatorToken:
			end := p.l.r.Offset()
			p.comments = append(p.comments, Comment{Loc: Loc{end - len(p.data), end}, Value: p.data})
			if p.tt == CommentLineTerminatorToken {
				p.prevLT = true
			}
		default:
			break Loop
		}
		p.tt, p.data = p.l.Next()
	}
	p.setTokenLoc()
}

// setTokenLoc sets the byte range of the current token, which ends at the lexer's position.
func (p *Parser) setTokenLoc() {
	p.end = p.l.r.Offset()
	p.start = p.end - len(p.data)
}

// tokLoc returns the byte range of the current token.
func (p *Parser) tokLoc() Loc {
	return Loc{p.start, p.end}
}

// tokVar returns the current token as an identifier node.
func (p *Parser) tokVar() *Var {
	return &Var{Loc: p.tokLoc(), Data: p.data}
}

// tokLit returns the current token as a literal node. Identifier names, including keywords, get IdentifierToken.
func (p *Parser) tokLit() *LiteralExpr {
	tt := p.tt
	if IsIdentifierName(tt) {
		tt = IdentifierToken
	}
	return &LiteralExpr{Loc: p.tokLoc(), TokenType: tt, Data: p.data}
}

// loc returns the byte range from start to the end of the last consumed token.
func (p *Parser) loc(start int) Loc {
	return Loc{start, p.prevEnd}
}

// locSetter is implemented by pointers to every node, through the embedded Loc.
type locSetter interface {
	setLoc(Loc)
}

func (l *Loc) setLoc(loc Loc) {
	*l = loc
}

// setLoc sets the byte range of node n from start to the end of the last consumed token.
func (p *Parser) setLoc(n INode, start int) {
	if s, ok := n.(locSetter); ok {
		s.setLoc(p.loc(start))
	}
}

func (p *Parser) failMessage(msg string, args ...interface{}) {
	if p.err == nil {
		p.err = fmt.Errorf(msg, args...)
		p.tt = ErrorToken
	}
}

func (p *Parser) fail(in string, expected ...TokenType) {
	if p.err == nil {
		msg := "unexpected"
		if 0 < len(expected) {
			msg = "expected"
			for i, tt := range expected[:len(expected)-1] {
				if 0 < i {
					msg += ","
				}
				msg += " " + tt.String() + ""
			}
			if 2 < len(expected) {
				msg += ", or"
			} else if 1 < len(expected) {
				msg += " or"
			}
			msg += " " + expected[len(expected)-1].String() + " instead of"
		}

		if p.tt == ErrorToken {
			if p.l.Err() == io.EOF {
				msg += " EOF"
			} else if lexerErr, ok := p.l.Err().(*parse.Error); ok {
				msg = lexerErr.Message
			} else {
				// does not happen
			}
		} else {
			msg += " " + string(p.data) + ""
		}
		if in != "" {
			msg += " in " + in
		}

		p.err = errors.New(msg)
		p.tt = ErrorToken
	}
}

func (p *Parser) consume(in string, tt TokenType) bool {
	if p.tt != tt {
		p.fail(in, tt)
		return false
	}
	p.next()
	return true
}

func (p *Parser) parseModule() (module BlockStmt) {
	p.allowDirectivePrologue = true
	for {
		start := p.start
		switch p.tt {
		case ErrorToken:
			return
		case ImportToken:
			p.next()
			if p.tt == OpenParenToken {
				// could be an import call expression
				left := &LiteralExpr{Loc: p.loc(start), TokenType: ImportToken, Data: []byte("import")}
				p.exprLevel++
				stmt := &ExprStmt{Value: p.parseExpressionSuffix(left, OpExpr, OpCall)}
				p.exprLevel--
				if !p.prevLT && p.tt == SemicolonToken {
					p.next()
				}
				stmt.Loc = p.loc(start)
				module.List = append(module.List, stmt)
			} else if p.tt == DotToken {
				p.next()
				if !p.consume("import.meta expression", MetaToken) {
					return
				}
				left := &ImportMetaExpr{Loc: p.loc(start)}
				p.exprLevel++
				stmt := &ExprStmt{Value: p.parseExpressionSuffix(left, OpExpr, OpMember)}
				p.exprLevel--
				if !p.prevLT && p.tt == SemicolonToken {
					p.next()
				}
				stmt.Loc = p.loc(start)
				module.List = append(module.List, stmt)
			} else {
				importStmt := p.parseImportStmt()
				importStmt.Loc = p.loc(start)
				module.List = append(module.List, &importStmt)
			}
		case ExportToken:
			exportStmt := p.parseExportStmt()
			exportStmt.Loc = p.loc(start)
			module.List = append(module.List, &exportStmt)
		default:
			module.List = append(module.List, p.parseStmt(true))
		}
	}
}

func (p *Parser) parseStmt(allowDeclaration bool) (stmt IStmt) {
	p.stmtLevel++
	if NestedStmtLimit < p.stmtLevel {
		p.failMessage("too many nested statements")
		return nil
	}

	allowDirectivePrologue := p.allowDirectivePrologue
	p.allowDirectivePrologue = false

	start := p.start
	switch tt := p.tt; tt {
	case OpenBraceToken:
		stmt = p.parseBlockStmt("block statement")
	case ConstToken, VarToken:
		if !allowDeclaration && tt == ConstToken {
			p.fail("statement")
			return
		}
		p.next()
		varDecl := p.parseVarDecl(tt, start)
		stmt = varDecl
		if !p.prevLT && p.tt != SemicolonToken && p.tt != CloseBraceToken && p.tt != ErrorToken {
			if tt == ConstToken {
				p.fail("const declaration")
			} else {
				p.fail("var statement")
			}
			return
		}
	case LetToken:
		let, letLoc := p.data, p.tokLoc()
		p.next()
		if allowDeclaration && (IsIdentifier(p.tt) || p.tt == YieldToken || p.tt == AwaitToken || p.tt == OpenBracketToken || p.tt == OpenBraceToken) {
			stmt = p.parseVarDecl(tt, start)
			if !p.prevLT && p.tt != SemicolonToken && p.tt != CloseBraceToken && p.tt != ErrorToken {
				p.fail("let declaration")
				return
			}
		} else if p.tt == OpenBracketToken {
			p.failMessage("unexpected let [ in single-statement context")
			return
		} else {
			// expression
			stmt = &ExprStmt{Value: p.parseIdentifierExpression(OpExpr, let, letLoc)}
			if !p.prevLT && p.tt != SemicolonToken && p.tt != CloseBraceToken && p.tt != ErrorToken {
				p.fail("expression")
				return
			}
		}
	case IfToken:
		p.next()
		if !p.consume("if statement", OpenParenToken) {
			return
		}
		cond := p.parseExpression(OpExpr)
		if !p.consume("if statement", CloseParenToken) {
			return
		}
		body := p.parseStmt(false)

		var elseBody IStmt
		if p.tt == ElseToken {
			p.next()
			elseBody = p.parseStmt(false)
		}
		stmt = &IfStmt{Cond: cond, Body: body, Else: elseBody}
	case ContinueToken, BreakToken:
		tt := p.tt
		p.next()
		var label *Var
		if !p.prevLT && p.isIdentifierReference(p.tt) {
			label = p.tokVar()
			p.next()
		}
		stmt = &BranchStmt{Type: tt, Label: label}
	case WithToken:
		p.next()
		if !p.consume("with statement", OpenParenToken) {
			return
		}
		cond := p.parseExpression(OpExpr)
		if !p.consume("with statement", CloseParenToken) {
			return
		}
		stmt = &WithStmt{Cond: cond, Body: p.parseStmt(false)}
	case DoToken:
		stmt = &DoWhileStmt{}
		p.next()
		body := p.parseStmt(false)
		if !p.consume("do-while statement", WhileToken) {
			return
		}
		if !p.consume("do-while statement", OpenParenToken) {
			return
		}
		stmt = &DoWhileStmt{Cond: p.parseExpression(OpExpr), Body: body}
		if !p.consume("do-while statement", CloseParenToken) {
			return
		}
	case WhileToken:
		p.next()
		if !p.consume("while statement", OpenParenToken) {
			return
		}
		cond := p.parseExpression(OpExpr)
		if !p.consume("while statement", CloseParenToken) {
			return
		}
		stmt = &WhileStmt{Cond: cond, Body: p.parseStmt(false)}
	case ForToken:
		p.next()
		await := p.await && p.tt == AwaitToken
		if await {
			p.next()
		}
		if !p.consume("for statement", OpenParenToken) {
			return
		}

		var init IExpr
		p.in = false
		declStart := p.start
		var usingDecl, awaitUsing bool
		if p.tt == UsingToken || p.tt == AwaitToken && p.await {
			// using or await using declaration, or an expression starting with using or await
			isAwait := p.tt == AwaitToken
			if isAwait {
				p.next()
			}
			if p.tt == UsingToken && (!isAwait || !p.prevLT) {
				using, usingLoc := p.data, p.tokLoc()
				p.next()
				if p.atUsingBinding() && p.tt != OfToken {
					usingDecl, awaitUsing = true, isAwait
				} else if isAwait {
					init = p.parseAwaitRest(declStart, OpExpr, using, usingLoc)
				} else if await {
					init = p.parseIdentifierExpression(OpLHS, using, usingLoc)
				} else {
					init = p.parseIdentifierExpression(OpExpr, using, usingLoc)
				}
			} else {
				init = p.parseAwaitRest(declStart, OpExpr, nil, Loc{})
			}
		}
		if usingDecl || p.tt == VarToken || p.tt == LetToken || p.tt == ConstToken {
			tt := UsingToken
			if !usingDecl {
				tt = p.tt
				p.next()
			}
			varDecl := p.parseVarDecl(tt, declStart)
			varDecl.Await = awaitUsing
			if p.err != nil {
				return
			} else if p.tt != SemicolonToken && (1 < len(varDecl.List) || varDecl.List[0].Default != nil) {
				p.fail("for statement")
				return
			} else if p.tt == SemicolonToken && varDecl.List[0].Default == nil {
				// all but the first item were already verified
				if _, ok := varDecl.List[0].Binding.(*Var); !ok {
					p.fail("for statement")
					return
				}
			}
			init = varDecl
		} else if init != nil {
			// already parsed an expression starting with using or await
		} else if await {
			init = p.parseExpression(OpLHS)
		} else if p.tt != SemicolonToken {
			init = p.parseExpression(OpExpr)
		}
		p.in = true

		isLHSExpr := isLHSExpr(init)
		if isLHSExpr && p.tt == InToken {
			if await || usingDecl {
				p.fail("for statement", OfToken)
				return
			}
			p.next()
			value := p.parseExpression(OpExpr)
			if !p.consume("for statement", CloseParenToken) {
				return
			}
			stmt = &ForInStmt{Init: init, Value: value, Body: p.parseStmt(false)}
		} else if isLHSExpr && p.tt == OfToken {
			p.next()
			value := p.parseExpression(OpAssign)
			if !p.consume("for statement", CloseParenToken) {
				return
			}
			stmt = &ForOfStmt{Await: await, Init: init, Value: value, Body: p.parseStmt(false)}
		} else if p.tt == SemicolonToken {
			var cond, post IExpr
			if await {
				p.fail("for statement", OfToken)
				return
			}
			p.next()
			if p.tt != SemicolonToken {
				cond = p.parseExpression(OpExpr)
			}
			if !p.consume("for statement", SemicolonToken) {
				return
			}
			if p.tt != CloseParenToken {
				post = p.parseExpression(OpExpr)
			}
			if !p.consume("for statement", CloseParenToken) {
				return
			}
			stmt = &ForStmt{Init: init, Cond: cond, Post: post, Body: p.parseStmt(false)}
		} else if isLHSExpr {
			p.fail("for statement", InToken, OfToken, SemicolonToken)
			return
		} else {
			p.fail("for statement", SemicolonToken)
			return
		}
	case SwitchToken:
		p.next()
		if !p.consume("switch statement", OpenParenToken) {
			return
		}
		init := p.parseExpression(OpExpr)
		if !p.consume("switch statement", CloseParenToken) {
			return
		}

		// case block
		if !p.consume("switch statement", OpenBraceToken) {
			return
		}

		switchStmt := &SwitchStmt{Init: init}
		for {
			if p.tt == ErrorToken {
				p.fail("switch statement")
				return
			} else if p.tt == CloseBraceToken {
				p.next()
				break
			}

			clauseStart := p.start
			clause := p.tt
			var list IExpr
			if p.tt == CaseToken {
				p.next()
				list = p.parseExpression(OpExpr)
			} else if p.tt == DefaultToken {
				p.next()
			} else {
				p.fail("switch statement", CaseToken, DefaultToken)
				return
			}
			if !p.consume("switch statement", ColonToken) {
				return
			}

			var stmts []IStmt
			for p.tt != CaseToken && p.tt != DefaultToken && p.tt != CloseBraceToken && p.tt != ErrorToken {
				stmts = append(stmts, p.parseStmt(true))
			}
			switchStmt.List = append(switchStmt.List, CaseClause{Loc: p.loc(clauseStart), TokenType: clause, Cond: list, List: stmts})
		}
		stmt = switchStmt
	case FunctionToken:
		if !allowDeclaration {
			p.fail("statement")
			return
		}
		stmt = p.parseFunc(false, false, start)
	case AsyncToken: // async function
		async, asyncLoc := p.data, p.tokLoc()
		p.next()
		if p.tt == FunctionToken && !p.prevLT {
			if !allowDeclaration {
				p.fail("statement")
				return
			}
			stmt = p.parseFunc(true, false, start)
		} else {
			// expression
			stmt = &ExprStmt{Value: p.parseAsyncExpression(OpExpr, async, asyncLoc)}
			if !p.prevLT && p.tt != SemicolonToken && p.tt != CloseBraceToken && p.tt != ErrorToken {
				p.fail("expression")
				return
			}
		}
	case ClassToken:
		if !allowDeclaration {
			p.fail("statement")
			return
		}
		stmt = p.parseAnyClass(false, start)
	case ThrowToken:
		p.next()
		if p.prevLT {
			p.failMessage("unexpected newline in throw statement")
			return
		}
		stmt = &ThrowStmt{Value: p.parseExpression(OpExpr)}
	case TryToken:
		p.next()
		body := p.parseBlockStmt("try statement")
		var binding IBinding
		var catch, finally *BlockStmt
		if p.tt == CatchToken {
			p.next()
			if p.tt == OpenParenToken {
				p.next()
				binding = p.parseBinding()
				if !p.consume("try-catch statement", CloseParenToken) {
					return
				}
			}
			catch = p.parseBlockStmt("try-catch statement")
		} else if p.tt != FinallyToken {
			p.fail("try statement", CatchToken, FinallyToken)
			return
		}
		if p.tt == FinallyToken {
			p.next()
			finally = p.parseBlockStmt("try-finally statement")
		}
		stmt = &TryStmt{Body: body, Binding: binding, Catch: catch, Finally: finally}
	case DebuggerToken:
		stmt = &DebuggerStmt{}
		p.next()
	case SemicolonToken:
		stmt = &EmptyStmt{}
		p.next()
	case ErrorToken:
		stmt = &EmptyStmt{}
		return
	default:
		if p.tt == AwaitToken && p.await {
			// await expression or await using declaration
			awaitStart := p.start
			p.next()
			if p.tt == UsingToken && !p.prevLT {
				using, usingLoc := p.data, p.tokLoc()
				p.next()
				if allowDeclaration && p.atUsingBinding() {
					varDecl := p.parseVarDecl(UsingToken, start)
					varDecl.Await = true
					stmt = varDecl
					if !p.prevLT && p.tt != SemicolonToken && p.tt != CloseBraceToken && p.tt != ErrorToken {
						p.fail("using declaration")
						return
					}
					break
				}
				stmt = &ExprStmt{Value: p.parseAwaitRest(awaitStart, OpExpr, using, usingLoc)}
			} else {
				stmt = &ExprStmt{Value: p.parseAwaitRest(awaitStart, OpExpr, nil, Loc{})}
			}
			if !p.prevLT && p.tt != SemicolonToken && p.tt != CloseBraceToken && p.tt != ErrorToken {
				p.fail("expression")
				return
			}
		} else if p.retrn && p.tt == ReturnToken {
			p.next()
			var value IExpr
			if !p.prevLT && p.tt != SemicolonToken && p.tt != CloseBraceToken && p.tt != ErrorToken {
				value = p.parseExpression(OpExpr)
			}
			stmt = &ReturnStmt{Value: value}
		} else if p.isIdentifierReference(p.tt) {
			// LabelledStatement, Expression, or using declaration
			labelTT, label, labelLoc := p.tt, p.data, p.tokLoc()
			p.next()
			if labelTT == UsingToken && allowDeclaration && p.atUsingBinding() {
				stmt = p.parseVarDecl(UsingToken, start)
				if !p.prevLT && p.tt != SemicolonToken && p.tt != CloseBraceToken && p.tt != ErrorToken {
					p.fail("using declaration")
					return
				}
			} else if p.tt == ColonToken {
				p.next()
				prevDeflt := p.deflt
				if p.tt == FunctionToken {
					p.deflt = false
				}
				stmt = &LabelledStmt{Label: &Var{Loc: labelLoc, Data: label}, Value: p.parseStmt(true)} // allows illegal async function, generator function, let, const, or class declarations
				p.deflt = prevDeflt
			} else {
				// expression
				stmt = &ExprStmt{Value: p.parseIdentifierExpression(OpExpr, label, labelLoc)}
				if !p.prevLT && p.tt != SemicolonToken && p.tt != CloseBraceToken && p.tt != ErrorToken {
					p.fail("expression")
					return
				}
			}
		} else {
			// expression
			stmt = &ExprStmt{Value: p.parseExpression(OpExpr)}
			if !p.prevLT && p.tt != SemicolonToken && p.tt != CloseBraceToken && p.tt != ErrorToken {
				p.fail("expression")
				return
			} else if lit, ok := stmt.(*ExprStmt).Value.(*LiteralExpr); ok && allowDirectivePrologue && lit.TokenType == StringToken {
				// a string literal statement at the start of a body is a directive, such as "use strict"
				stmt = &DirectivePrologueStmt{Value: lit.Data}
				p.allowDirectivePrologue = true
			}
		}
	}
	if p.tt == SemicolonToken && (!p.prevLT || endsWithSemicolon(stmt)) {
		p.next()
	}
	p.setLoc(stmt, start)
	p.stmtLevel--
	return
}

// endsWithSemicolon returns true for statements that are terminated by a semicolon. ASI only inserts a semicolon when the next token is not allowed, so a semicolon after a line terminator still ends these statements and is not an empty statement.
func endsWithSemicolon(stmt IStmt) bool {
	switch stmt.(type) {
	case *ExprStmt, *VarDecl, *DoWhileStmt, *BranchStmt, *ReturnStmt, *ThrowStmt, *DebuggerStmt, *DirectivePrologueStmt:
		return true
	}
	return false
}

func (p *Parser) parseStmtList(in string) (list []IStmt) {
	if !p.consume(in, OpenBraceToken) {
		return
	}
	for {
		if p.tt == ErrorToken {
			p.fail("")
			return
		} else if p.tt == CloseBraceToken {
			p.next()
			break
		}
		list = append(list, p.parseStmt(true))
	}
	return
}

// parseBody parses a block, such as a function body, and returns it as a value.
func (p *Parser) parseBody(in string) BlockStmt {
	start := p.start
	list := p.parseStmtList(in)
	return BlockStmt{Loc: p.loc(start), List: list}
}

func (p *Parser) parseBlockStmt(in string) *BlockStmt {
	body := p.parseBody(in)
	return &body
}

// parseAlias parses an import or export specifier: `name` or `name as binding`. An import specifier's
// binding must be an identifier, an export specifier's may be any identifier name or a string literal.
func (p *Parser) parseAlias(isImport bool) (alias Alias, ok bool) {
	start := p.start
	tt := p.tt
	alias.Binding = p.data
	p.next()
	if p.tt == AsToken {
		p.next()
		if isImport && !IsIdentifier(p.tt) && p.tt != YieldToken {
			p.fail("import statement", IdentifierToken)
			return
		} else if !isImport && !IsIdentifierName(p.tt) && p.tt != StringToken {
			p.fail("export statement", IdentifierToken, StringToken)
			return
		}
		alias.Name = alias.Binding
		alias.Binding = p.data
		p.next()
	} else if isImport && (!IsIdentifier(tt) && tt != YieldToken || tt == StringToken) {
		p.fail("import statement", IdentifierToken, StringToken)
		return
	}
	alias.Loc = p.loc(start)
	return alias, true
}

func (p *Parser) parseImportStmt() (importStmt ImportStmt) {
	// assume we're passed import
	if p.tt == StringToken {
		importStmt.Module = p.tokLit()
		p.next()
	} else {
		expectClause := true
		if IsIdentifier(p.tt) || p.tt == YieldToken {
			importStmt.Default = p.tokVar()
			p.next()
			expectClause = p.tt == CommaToken
			if expectClause {
				p.next()
			}
		}
		if expectClause && p.tt == MulToken {
			start := p.start
			star := p.data
			p.next()
			if !p.consume("import statement", AsToken) {
				return
			}
			if !IsIdentifier(p.tt) && p.tt != YieldToken {
				p.fail("import statement", IdentifierToken)
				return
			}
			binding := p.data
			p.next()
			importStmt.List = []Alias{{Loc: p.loc(start), Name: star, Binding: binding}}
		} else if expectClause && p.tt == OpenBraceToken {
			p.next()
			importStmt.List = []Alias{}
			for IsIdentifierName(p.tt) || p.tt == StringToken {
				alias, ok := p.parseAlias(true)
				if !ok {
					return
				}
				importStmt.List = append(importStmt.List, alias)
				if p.tt == CommaToken {
					p.next()
				} else {
					break
				}
			}
			if !p.consume("import statement", CloseBraceToken) {
				return
			}
		} else if expectClause && importStmt.Default != nil {
			p.fail("import statement", MulToken, OpenBraceToken)
			return
		} else if importStmt.Default == nil {
			p.fail("import statement", StringToken, IdentifierToken, MulToken, OpenBraceToken)
			return
		}

		if !p.consume("import statement", FromToken) {
			return
		}
		if p.tt != StringToken {
			p.fail("import statement", StringToken)
			return
		}
		importStmt.Module = p.tokLit()
		p.next()
	}
	if p.tt == WithToken {
		if importStmt.Attributes = p.parseWithClause("import statement"); importStmt.Attributes == nil {
			return
		}
	}
	if p.tt == SemicolonToken {
		p.next()
	}
	return
}

// parseWithClause parses the import attributes of an import or export statement, it returns nil on error
func (p *Parser) parseWithClause(in string) []ImportAttribute {
	// assume we're at with
	p.next()
	if !p.consume(in, OpenBraceToken) {
		return nil
	}
	attrs := []ImportAttribute{}
	for p.tt != CloseBraceToken {
		if !IsIdentifierName(p.tt) && p.tt != StringToken {
			p.fail(in, IdentifierToken, StringToken, CloseBraceToken)
			return nil
		}
		start := p.start
		key := p.tokLit()
		p.next()
		if !p.consume(in, ColonToken) {
			return nil
		} else if p.tt != StringToken {
			p.fail(in, StringToken)
			return nil
		}
		value := p.tokLit()
		p.next()
		attrs = append(attrs, ImportAttribute{Loc: p.loc(start), Key: key, Value: value})
		if p.tt == CommaToken {
			p.next()
		} else if p.tt != CloseBraceToken {
			p.fail(in, CommaToken, CloseBraceToken)
			return nil
		}
	}
	p.next()
	return attrs
}

func (p *Parser) parseExportStmt() (exportStmt ExportStmt) {
	// assume we're at export
	p.next()
	prevYield, prevAwait, prevDeflt := p.yield, p.await, p.deflt
	p.yield, p.await, p.deflt = false, true, true
	if p.tt == MulToken || p.tt == OpenBraceToken {
		if p.tt == MulToken {
			start := p.start
			star := p.data
			p.next()
			if p.tt == AsToken {
				p.next()
				if !IsIdentifierName(p.tt) && p.tt != StringToken {
					p.fail("export statement", IdentifierToken, StringToken)
					return
				}
				binding := p.data
				p.next()
				exportStmt.List = []Alias{{Loc: p.loc(start), Name: star, Binding: binding}}
			} else {
				exportStmt.List = []Alias{{Loc: p.loc(start), Binding: star}}
			}
			if p.tt != FromToken {
				p.fail("export statement", FromToken)
				return
			}
		} else {
			p.next()
			for IsIdentifierName(p.tt) || p.tt == StringToken {
				alias, ok := p.parseAlias(false)
				if !ok {
					return
				}
				exportStmt.List = append(exportStmt.List, alias)
				if p.tt == CommaToken {
					p.next()
				} else {
					break
				}
			}
			if !p.consume("export statement", CloseBraceToken) {
				return
			}
		}
		if p.tt == FromToken {
			p.next()
			if p.tt != StringToken {
				p.fail("export statement", StringToken)
				return
			}
			exportStmt.Module = p.tokLit()
			p.next()
			if p.tt == WithToken {
				if exportStmt.Attributes = p.parseWithClause("export statement"); exportStmt.Attributes == nil {
					return
				}
			}
		}
	} else if p.tt == VarToken || p.tt == ConstToken || p.tt == LetToken {
		tt, start := p.tt, p.start
		p.next()
		exportStmt.Decl = p.parseVarDecl(tt, start)
	} else if p.tt == FunctionToken {
		exportStmt.Decl = p.parseFunc(false, false, p.start)
	} else if p.tt == AsyncToken { // async function
		start := p.start
		p.next()
		if p.tt != FunctionToken || p.prevLT {
			p.fail("export statement", FunctionToken)
			return
		}
		exportStmt.Decl = p.parseFunc(true, false, start)
	} else if p.tt == ClassToken {
		exportStmt.Decl = p.parseAnyClass(false, p.start)
	} else if p.tt == DefaultToken {
		exportStmt.Default = true
		p.next()
		if p.tt == FunctionToken {
			// hoistable declaration
			exportStmt.Decl = p.parseFunc(false, false, p.start)
		} else if p.tt == AsyncToken { // async function or async arrow function
			async, asyncLoc := p.data, p.tokLoc()
			p.next()
			if p.tt == FunctionToken && !p.prevLT {
				// hoistable declaration
				exportStmt.Decl = p.parseFunc(true, false, asyncLoc.Start)
			} else {
				// expression
				exportStmt.Decl = p.parseAsyncExpression(OpAssign, async, asyncLoc)
			}
		} else if p.tt == ClassToken {
			exportStmt.Decl = p.parseAnyClass(false, p.start)
		} else {
			exportStmt.Decl = p.parseExpression(OpAssign)
		}
	} else {
		p.fail("export statement", MulToken, OpenBraceToken, VarToken, LetToken, ConstToken, FunctionToken, AsyncToken, ClassToken, DefaultToken)
		return
	}
	if p.tt == SemicolonToken {
		// The semicolon ends the declaration, as it does a declaration statement.
		if v, ok := exportStmt.Decl.(*VarDecl); ok {
			v.Loc.End = p.tokLoc().End
		}
		p.next()
	}
	p.yield, p.await, p.deflt = prevYield, prevAwait, prevDeflt
	return
}

// parseVarDecl parses the declarations after var, let or const, where start is the start of that keyword.
func (p *Parser) parseVarDecl(tt TokenType, start int) (varDecl *VarDecl) {
	// assume we're past var, let or const
	varDecl = &VarDecl{TokenType: tt}
	defer func() { varDecl.Loc = p.loc(start) }()
	for {
		// binding element, var declaration in for-in or for-of can never have a default
		elemStart := p.start
		var bindingElement BindingElement
		bindingElement.Binding = p.parseBinding()
		if p.tt == EqToken {
			p.next()
			bindingElement.Default = p.parseExpression(OpAssign)
		} else if _, ok := bindingElement.Binding.(*Var); !ok && (p.in || 0 < len(varDecl.List)) {
			p.fail("var statement", EqToken)
			return
		} else if tt == ConstToken && (p.in || !p.in && p.tt != OfToken && p.tt != InToken) {
			p.fail("const statement", EqToken)
		} else if tt == UsingToken && (p.in || !p.in && p.tt != OfToken) {
			p.fail("using declaration", EqToken)
		}
		bindingElement.Loc = p.loc(elemStart)

		varDecl.List = append(varDecl.List, bindingElement)
		if p.tt == CommaToken {
			p.next()
		} else {
			break
		}
	}
	return
}

// atUsingBinding reports whether the current token, which follows `using`, starts the bindings of a
// using declaration: an identifier on the same line. Otherwise `using` is an identifier, as in `using(x)`.
func (p *Parser) atUsingBinding() bool {
	return !p.prevLT && p.isIdentifierReference(p.tt)
}

// parseAwaitRest parses the rest of an await expression whose await keyword at awaitStart has been
// consumed. If using is not nil, the identifier using at usingLoc has been consumed as its operand.
func (p *Parser) parseAwaitRest(awaitStart int, prec OpPrec, using []byte, usingLoc Loc) IExpr {
	var x IExpr
	if using != nil {
		x = p.parseExpressionSuffix(&Var{Loc: usingLoc, Data: using}, OpUnary, OpPrimary)
	} else {
		x = p.parseExpression(OpUnary)
	}
	left := &UnaryExpr{Loc: p.loc(awaitStart), Op: AwaitToken, X: x}
	return p.parseExpressionSuffix(left, prec, OpUnary)
}

func (p *Parser) parseFuncParams(in string) (params Params) {
	// FormalParameters
	start := p.start
	defer func() { params.Loc = p.loc(start) }()
	if !p.consume(in, OpenParenToken) {
		return
	}

	for p.tt != CloseParenToken && p.tt != ErrorToken {
		if p.tt == EllipsisToken {
			// binding rest element
			p.next()
			params.Rest = p.parseBinding()
			p.consume(in, CloseParenToken)
			return
		}
		params.List = append(params.List, p.parseBindingElement())
		if p.tt != CommaToken {
			break
		}
		p.next()
	}
	if p.tt != CloseParenToken {
		p.fail(in)
		return
	}
	p.next()
	return
}

// parseFunc parses a function declaration or expression, where start is the start of the function or async keyword.
func (p *Parser) parseFunc(async, expr bool, start int) (funcDecl *FuncDecl) {
	// assume we're at function
	p.next()
	funcDecl = &FuncDecl{}
	funcDecl.Async = async
	funcDecl.Generator = p.tt == MulToken
	if funcDecl.Generator {
		p.next()
	}
	if expr && (IsIdentifier(p.tt) || p.tt == YieldToken || p.tt == AwaitToken) || !expr && p.isIdentifierReference(p.tt) {
		funcDecl.Name = &Var{Loc: p.tokLoc(), Data: p.data}
		p.next()
	} else if !expr && !p.deflt {
		p.fail("function declaration", IdentifierToken)
		return
	} else if p.tt != OpenParenToken {
		p.fail("function declaration", IdentifierToken, OpenParenToken)
		return
	}
	prevAwait, prevYield, prevRetrn := p.await, p.yield, p.retrn
	p.await, p.yield, p.retrn = funcDecl.Async, funcDecl.Generator, true

	funcDecl.Params = p.parseFuncParams("function declaration")

	prevAllowDirectivePrologue := p.allowDirectivePrologue
	p.allowDirectivePrologue = true
	funcDecl.Body = p.parseBody("function declaration")
	p.allowDirectivePrologue = prevAllowDirectivePrologue

	p.await, p.yield, p.retrn = prevAwait, prevYield, prevRetrn
	funcDecl.Loc = p.loc(start)
	return
}

// parseAnyClass parses a class declaration or expression, where start is the start of the class keyword.
func (p *Parser) parseAnyClass(expr bool, start int) (classDecl *ClassDecl) {
	// assume we're at class
	p.next()
	classDecl = &ClassDecl{}
	defer func() { classDecl.Loc = p.loc(start) }()
	if IsIdentifier(p.tt) || p.tt == YieldToken || p.tt == AwaitToken {
		classDecl.Name = &Var{Loc: p.tokLoc(), Data: p.data}
		p.next()
	} else if !expr && !p.deflt {
		p.fail("class declaration", IdentifierToken)
		return
	}
	if p.tt == ExtendsToken {
		p.next()
		classDecl.Extends = p.parseExpression(OpLHS)
	}

	if !p.consume("class declaration", OpenBraceToken) {
		return
	}
	for {
		if p.tt == ErrorToken {
			p.fail("class declaration")
			return
		} else if p.tt == SemicolonToken {
			p.next()
			continue
		} else if p.tt == CloseBraceToken {
			p.next()
			break
		}

		classDecl.List = append(classDecl.List, p.parseClassElement())
	}
	return
}

func (p *Parser) parseClassElement() (elem ClassElement) {
	start := p.start
	defer func() { elem.Loc = p.loc(start) }()

	method := &MethodDecl{}
	var data []byte // either static, async, get, or set
	var dataLoc Loc
	if p.tt == StaticToken {
		method.Static = true
		data, dataLoc = p.data, p.tokLoc()
		p.next()
		if p.tt == OpenBraceToken {
			prevYield, prevAwait, prevRetrn := p.yield, p.await, p.retrn
			p.yield, p.await, p.retrn = false, true, false
			elem.StaticBlock = p.parseBlockStmt("class static block")
			p.yield, p.await, p.retrn = prevYield, prevAwait, prevRetrn
			return
		}
	}
	if p.tt == MulToken {
		method.Generator = true
		p.next()
	} else if p.tt == AsyncToken {
		data, dataLoc = p.data, p.tokLoc()
		p.next()
		if !p.prevLT {
			method.Async = true
			if p.tt == MulToken {
				method.Generator = true
				data = nil
				p.next()
			}
		}
	} else if p.tt == GetToken {
		method.Get = true
		data, dataLoc = p.data, p.tokLoc()
		p.next()
	} else if p.tt == SetToken {
		method.Set = true
		data, dataLoc = p.data, p.tokLoc()
		p.next()
	}

	isField := false
	if data != nil && p.tt == OpenParenToken {
		// (static) method name is: static, async, get, or set
		method.Name.PropertyName = PropertyName{Loc: dataLoc, Literal: LiteralExpr{Loc: dataLoc, TokenType: IdentifierToken, Data: data}}
		if method.Async || method.Get || method.Set {
			method.Async = false
			method.Get = false
			method.Set = false
		} else {
			method.Static = false
		}
	} else if data != nil && (p.tt == EqToken || p.tt == SemicolonToken || p.tt == CloseBraceToken) {
		// (static) field name is: static, async, get, or set
		method.Name.PropertyName = PropertyName{Loc: dataLoc, Literal: LiteralExpr{Loc: dataLoc, TokenType: IdentifierToken, Data: data}}
		if !method.Async && !method.Get && !method.Set {
			method.Static = false
		}
		isField = true
	} else {
		if p.tt == PrivateIdentifierToken {
			method.Name.Private = &Var{Loc: p.tokLoc(), Data: p.data}
			method.Name.PropertyName.Loc = p.tokLoc()
			p.next()
		} else {
			method.Name.PropertyName = p.parsePropertyName("method or field definition")
		}
		if (data == nil || method.Static) && p.tt != OpenParenToken {
			isField = true
		}
	}

	if isField {
		var init IExpr
		if p.tt == EqToken {
			p.next()
			init = p.parseExpression(OpAssign)
		}
		elem.Field = Field{Loc: p.loc(start), Static: method.Static, Name: method.Name, Init: init}
		return
	}

	prevAwait, prevYield, prevRetrn := p.await, p.yield, p.retrn
	p.await, p.yield, p.retrn = method.Async, method.Generator, true

	method.Params = p.parseFuncParams("method definition")

	prevAllowDirectivePrologue := p.allowDirectivePrologue
	p.allowDirectivePrologue = true
	method.Body = p.parseBody("method function")
	p.allowDirectivePrologue = prevAllowDirectivePrologue

	p.await, p.yield, p.retrn = prevAwait, prevYield, prevRetrn
	method.Loc = p.loc(start)
	elem.Method = method
	return
}

func (p *Parser) parsePropertyName(in string) (propertyName PropertyName) {
	start := p.start
	if IsIdentifierName(p.tt) {
		propertyName.Literal = LiteralExpr{Loc: p.tokLoc(), TokenType: IdentifierToken, Data: p.data}
		p.next()
	} else if p.tt == StringToken || IsNumeric(p.tt) {
		// string and numeric keys are kept as written, quotes included
		propertyName.Literal = LiteralExpr{Loc: p.tokLoc(), TokenType: p.tt, Data: p.data}
		p.next()
	} else if p.tt == OpenBracketToken {
		p.next()
		propertyName.Computed = p.parseExpression(OpAssign)
		if !p.consume(in, CloseBracketToken) {
			return
		}
	} else {
		p.fail(in, IdentifierToken, StringToken, NumericToken, OpenBracketToken)
		return
	}
	propertyName.Loc = p.loc(start)
	return
}

func (p *Parser) parseBindingElement() (bindingElement BindingElement) {
	// BindingElement
	start := p.start
	bindingElement.Binding = p.parseBinding()
	if p.tt == EqToken {
		p.next()
		bindingElement.Default = p.parseExpression(OpAssign)
	}
	bindingElement.Loc = p.loc(start)
	return
}

func (p *Parser) parseBinding() (binding IBinding) {
	// BindingIdentifier, BindingPattern
	start := p.start
	if p.isIdentifierReference(p.tt) {
		binding = &Var{Loc: p.tokLoc(), Data: p.data}
		p.next()
	} else if p.tt == OpenBracketToken {
		p.next()
		array := BindingArray{}
		if p.tt == CommaToken {
			array.List = append(array.List, BindingElement{Loc: Loc{p.start, p.start}})
		}
		last := 0
		for p.tt != CloseBracketToken {
			// elision
			for p.tt == CommaToken {
				p.next()
				if p.tt == CommaToken {
					array.List = append(array.List, BindingElement{Loc: Loc{p.start, p.start}})
				}
			}
			// binding rest element
			if p.tt == EllipsisToken {
				p.next()
				array.Rest = p.parseBinding()
				if p.tt != CloseBracketToken {
					p.fail("array binding pattern", CloseBracketToken)
					return
				}
				break
			} else if p.tt == CloseBracketToken {
				array.List = array.List[:last]
				break
			}

			array.List = append(array.List, p.parseBindingElement())
			last = len(array.List)

			if p.tt != CommaToken && p.tt != CloseBracketToken {
				p.fail("array binding pattern", CommaToken, CloseBracketToken)
				return
			}
		}
		p.next() // always CloseBracketToken
		array.Loc = p.loc(start)
		binding = &array
	} else if p.tt == OpenBraceToken {
		p.next()
		object := BindingObject{}
		for p.tt != CloseBraceToken {
			// binding rest property
			if p.tt == EllipsisToken {
				p.next()
				if !p.isIdentifierReference(p.tt) {
					p.fail("object binding pattern", IdentifierToken)
					return
				}
				object.Rest = &Var{Loc: p.tokLoc(), Data: p.data}
				p.next()
				if p.tt != CloseBraceToken {
					p.fail("object binding pattern", CloseBraceToken)
					return
				}
				break
			}

			itemStart := p.start
			item := BindingObjectItem{}
			if p.isIdentifierReference(p.tt) {
				name, nameLoc := p.data, p.tokLoc()
				item.Key = &PropertyName{Loc: nameLoc, Literal: LiteralExpr{Loc: nameLoc, TokenType: IdentifierToken, Data: name}}
				p.next()
				if p.tt == ColonToken {
					// property name + : + binding element
					p.next()
					item.Value = p.parseBindingElement()
				} else {
					// single name binding
					item.Shorthand = true
					item.Value.Binding = &Var{Loc: nameLoc, Data: name}
					if p.tt == EqToken {
						p.next()
						item.Value.Default = p.parseExpression(OpAssign)
					}
					item.Value.Loc = p.loc(itemStart)
				}
			} else {
				propertyName := p.parsePropertyName("object binding pattern")
				item.Key = &propertyName
				if !p.consume("object binding pattern", ColonToken) {
					return
				}
				item.Value = p.parseBindingElement()
			}
			item.Loc = p.loc(itemStart)
			object.List = append(object.List, item)

			if p.tt == CommaToken {
				p.next()
			} else if p.tt != CloseBraceToken {
				p.fail("object binding pattern", CommaToken, CloseBraceToken)
				return
			}
		}
		p.next() // always CloseBracketToken
		object.Loc = p.loc(start)
		binding = &object
	} else {
		p.fail("binding")
		return
	}
	return
}

func (p *Parser) parseArrayLiteral() (array ArrayExpr) {
	// assume we're on [
	start := p.start
	defer func() { array.Loc = p.loc(start) }()
	p.next()
	prevComma := true
	for {
		if p.tt == ErrorToken {
			p.fail("expression")
			return
		} else if p.tt == CloseBracketToken {
			p.next()
			break
		} else if p.tt == CommaToken {
			if prevComma {
				array.List = append(array.List, Element{Loc: Loc{p.start, p.start}})
			}
			prevComma = true
			p.next()
		} else {
			elemStart := p.start
			spread := p.tt == EllipsisToken
			if spread {
				p.next()
			}
			value := p.parseAssignExprOrParam()
			array.List = append(array.List, Element{Loc: p.loc(elemStart), Value: value, Spread: spread})
			prevComma = false
			if spread && p.tt != CloseBracketToken {
				p.assumeArrowFunc = false
			}
		}
	}
	return
}

func (p *Parser) parseObjectLiteral() (object ObjectExpr) {
	// assume we're on {
	start := p.start
	defer func() { object.Loc = p.loc(start) }()
	p.next()
	for {
		if p.tt == ErrorToken {
			p.fail("object literal", CloseBraceToken)
			return
		} else if p.tt == CloseBraceToken {
			p.next()
			break
		}

		propStart := p.start
		property := Property{}
		if p.tt == EllipsisToken {
			p.next()
			property.Spread = true
			property.Value = p.parseAssignExprOrParam()
			if _, isIdent := property.Value.(*Var); !isIdent || p.tt != CloseBraceToken {
				p.assumeArrowFunc = false
			}
		} else {
			// try to parse as MethodDefinition, otherwise fall back to PropertyName:AssignExpr or IdentifierReference
			var data []byte
			var dataLoc Loc
			method := MethodDecl{}
			if p.tt == MulToken {
				p.next()
				method.Generator = true
			} else if p.tt == AsyncToken {
				data, dataLoc = p.data, p.tokLoc()
				p.next()
				if !p.prevLT {
					method.Async = true
					if p.tt == MulToken {
						p.next()
						method.Generator = true
						data = nil
					}
				} else {
					method.Name.PropertyName = PropertyName{Loc: dataLoc, Literal: LiteralExpr{Loc: dataLoc, TokenType: IdentifierToken, Data: data}}
					data = nil
				}
			} else if p.tt == GetToken {
				data, dataLoc = p.data, p.tokLoc()
				p.next()
				method.Get = true
			} else if p.tt == SetToken {
				data, dataLoc = p.data, p.tokLoc()
				p.next()
				method.Set = true
			}

			// PropertyName
			if data != nil && !method.Generator && (p.tt == EqToken || p.tt == CommaToken || p.tt == CloseBraceToken || p.tt == ColonToken || p.tt == OpenParenToken) {
				method.Name.PropertyName = PropertyName{Loc: dataLoc, Literal: LiteralExpr{Loc: dataLoc, TokenType: IdentifierToken, Data: data}}
				method.Async = false
				method.Get = false
				method.Set = false
			} else if !method.Name.IsSet() { // did not parse async [LT]
				method.Name.PropertyName = p.parsePropertyName("object literal")
				if !method.Name.IsSet() {
					return
				}
			}

			if p.tt == OpenParenToken {
				// MethodDefinition
				prevAwait, prevYield, prevRetrn := p.await, p.yield, p.retrn
				p.await, p.yield, p.retrn = method.Async, method.Generator, true
				p.assumeArrowFunc = false

				method.Params = p.parseFuncParams("method definition")
				method.Body = p.parseBody("method definition")

				p.await, p.yield, p.retrn = prevAwait, prevYield, prevRetrn
				method.Loc = p.loc(propStart)
				property.Value = &method
			} else if p.tt == ColonToken {
				// PropertyName : AssignmentExpression
				p.next()
				property.Name = &method.Name.PropertyName
				property.Value = p.parseAssignExprOrParam()
			} else if method.Name.IsComputed() || !p.isIdentifierReference(method.Name.Literal.TokenType) {
				p.fail("object literal", ColonToken, OpenParenToken)
				return
			} else {
				// IdentifierReference (= AssignmentExpression)?
				property.Name = &method.Name.PropertyName
				property.Value = &Var{Loc: method.Name.Literal.Loc, Data: method.Name.Literal.Data}
				property.Shorthand = true
				if p.tt == EqToken {
					p.next()
					prevAssumeArrowFunc := p.assumeArrowFunc
					p.assumeArrowFunc = false
					property.Init = p.parseExpression(OpAssign)
					p.assumeArrowFunc = prevAssumeArrowFunc
				}
			}
		}
		property.Loc = p.loc(propStart)
		object.List = append(object.List, property)
		if p.tt == CommaToken {
			p.next()
		} else if p.tt != CloseBraceToken {
			p.fail("object literal")
			return
		}
	}
	return
}

func (p *Parser) parseTemplateLiteral() (template TemplateExpr) {
	// assume we're on 'Template' or 'TemplateStart'
	start := p.start
	for p.tt == TemplateStartToken || p.tt == TemplateMiddleToken {
		partStart := p.start
		tpl := p.data
		p.next()
		expr := p.parseExpression(OpExpr)
		template.List = append(template.List, TemplatePart{Loc: p.loc(partStart), Value: tpl, Expr: expr})
	}
	if p.tt != TemplateToken && p.tt != TemplateEndToken {
		p.fail("template literal", TemplateToken)
		return
	}
	template.Tail = p.data
	p.next() // TemplateEndToken
	template.Loc = p.loc(start)
	return
}

func (p *Parser) parseArguments() (args Args) {
	// assume we're on (
	start := p.start
	defer func() { args.Loc = p.loc(start) }()
	p.next()
	args.List = make([]Arg, 0, 4)
	for p.tt != CloseParenToken && p.tt != ErrorToken {
		argStart := p.start
		rest := p.tt == EllipsisToken
		if rest {
			p.next()
		}
		value := p.parseExpression(OpAssign)
		args.List = append(args.List, Arg{Loc: p.loc(argStart), Value: value, Rest: rest})
		if p.tt != CloseParenToken {
			if p.tt != CommaToken {
				p.fail("arguments", CommaToken, CloseParenToken)
				return
			} else {
				p.next() // CommaToken
			}
		}
	}
	p.consume("arguments", CloseParenToken)
	return
}

// parseAsyncArrowFunc parses `async x => ...` or `async (x) => ...`, where start is the start of the async keyword.
func (p *Parser) parseAsyncArrowFunc(start int) (arrowFunc *ArrowFunc) {
	// expect we're at Identifier or Yield or (
	arrowFunc = &ArrowFunc{}
	prevAwait, prevYield := p.await, p.yield
	p.await, p.yield = true, false

	if IsIdentifier(p.tt) || !prevYield && p.tt == YieldToken {
		loc := p.tokLoc()
		arrowFunc.Params = Params{Loc: loc, List: []BindingElement{{Loc: loc, Binding: &Var{Loc: loc, Data: p.data}}}}
		p.next()
	} else {
		arrowFunc.Params = p.parseFuncParams("arrow function")
		// CallExpression of 'async(params)' already handled
	}

	arrowFunc.Async = true
	arrowFunc.Body, arrowFunc.Expr = p.parseArrowFuncBody()

	p.await, p.yield = prevAwait, prevYield
	arrowFunc.Loc = p.loc(start)
	return
}

func (p *Parser) parseIdentifierArrowFunc(v *Var) (arrowFunc *ArrowFunc) {
	// expect we're at =>
	arrowFunc = &ArrowFunc{}
	prevAwait, prevYield := p.await, p.yield
	p.await, p.yield = false, false

	arrowFunc.Params = Params{Loc: v.Loc, List: []BindingElement{{Loc: v.Loc, Binding: v}}}
	arrowFunc.Body, arrowFunc.Expr = p.parseArrowFuncBody()

	p.await, p.yield = prevAwait, prevYield
	arrowFunc.Loc = p.loc(v.Start)
	return
}

// parseArrowFuncBody parses the body after =>, which is either a block or an expression.
func (p *Parser) parseArrowFuncBody() (body *BlockStmt, expr IExpr) {
	// expect we're at arrow
	if p.tt != ArrowToken {
		p.fail("arrow function", ArrowToken)
		return
	} else if p.prevLT {
		p.fail("expression")
		return
	}
	p.next()

	if p.tt == OpenBraceToken {
		prevIn, prevRetrn := p.in, p.retrn
		p.in, p.retrn = true, true

		prevAllowDirectivePrologue := p.allowDirectivePrologue
		p.allowDirectivePrologue = true
		body = p.parseBlockStmt("arrow function")
		p.allowDirectivePrologue = prevAllowDirectivePrologue

		p.in, p.retrn = prevIn, prevRetrn
	} else {
		expr = p.parseExpression(OpAssign)
	}
	return
}

// parseIdentifierExpression parses an expression that starts with the already consumed identifier ident at loc.
func (p *Parser) parseIdentifierExpression(prec OpPrec, ident []byte, loc Loc) IExpr {
	return p.parseExpressionSuffix(&Var{Loc: loc, Data: ident}, prec, OpPrimary)
}

// parseAsyncExpression parses an expression that starts with the already consumed async keyword at asyncLoc.
func (p *Parser) parseAsyncExpression(prec OpPrec, async []byte, asyncLoc Loc) IExpr {
	// IdentifierReference, AsyncFunctionExpression, AsyncGeneratorExpression
	// CoverCallExpressionAndAsyncArrowHead, AsyncArrowFunction
	// assume we're at a token after async
	var left IExpr
	precLeft := OpPrimary
	if !p.prevLT && p.tt == FunctionToken {
		// primary expression
		prevIn := p.in
		p.in = true
		left = p.parseFunc(true, true, asyncLoc.Start)
		p.in = prevIn
	} else if !p.prevLT && prec <= OpAssign && (p.tt == OpenParenToken || IsIdentifier(p.tt) || p.tt == YieldToken || p.tt == AwaitToken) {
		// async arrow function expression or call expression
		if p.tt == AwaitToken || p.yield && p.tt == YieldToken {
			p.fail("arrow function")
			return nil
		} else if p.tt == OpenParenToken {
			return p.parseParenthesizedExpression(prec, async, asyncLoc)
		}
		left = p.parseAsyncArrowFunc(asyncLoc.Start)
		precLeft = OpAssign
	} else {
		left = &Var{Loc: asyncLoc, Data: async}
	}
	// can be async(args), async => ..., or e.g. async + ...
	return p.parseExpressionSuffix(left, prec, precLeft)
}

// parseExpression parses an expression that has a precedence of prec or higher.
func (p *Parser) parseExpression(prec OpPrec) IExpr {
	p.exprLevel++
	if NestedExprLimit < p.exprLevel {
		p.failMessage("too many nested expressions")
		return nil
	}

	// reparse input if we have / or /= as the beginning of a new expression, this should be a regular expression!
	if p.tt == DivToken || p.tt == DivEqToken {
		p.tt, p.data = p.l.RegExp()
		if p.tt == ErrorToken {
			p.fail("regular expression")
			return nil
		}
		p.setTokenLoc()
	}

	start := p.start
	var left IExpr
	precLeft := OpPrimary

	if IsIdentifier(p.tt) && p.tt != AsyncToken {
		left = &Var{Loc: p.tokLoc(), Data: p.data}
		p.next()
		suffix := p.parseExpressionSuffix(left, prec, precLeft)
		p.exprLevel--
		return suffix
	} else if IsNumeric(p.tt) {
		left = &LiteralExpr{Loc: p.tokLoc(), TokenType: p.tt, Data: p.data}
		p.next()
		suffix := p.parseExpressionSuffix(left, prec, precLeft)
		p.exprLevel--
		return suffix
	}

	switch tt := p.tt; tt {
	case StringToken, ThisToken, NullToken, TrueToken, FalseToken, RegExpToken:
		left = &LiteralExpr{TokenType: p.tt, Data: p.data}
		p.next()
	case OpenBracketToken:
		prevIn := p.in
		p.in = true
		array := p.parseArrayLiteral()
		p.in = prevIn
		left = &array
	case OpenBraceToken:
		prevIn := p.in
		p.in = true
		object := p.parseObjectLiteral()
		p.in = prevIn
		left = &object
	case OpenParenToken:
		// parenthesized expression or arrow parameter list
		if OpAssign < prec {
			// must be a parenthesized expression
			p.next()
			prevIn := p.in
			p.in = true
			left = &GroupExpr{X: p.parseExpression(OpExpr)}
			p.in = prevIn
			if !p.consume("expression", CloseParenToken) {
				return nil
			}
			break
		}
		suffix := p.parseParenthesizedExpression(prec, nil, Loc{})
		p.exprLevel--
		return suffix
	case NotToken, BitNotToken, TypeofToken, VoidToken, DeleteToken:
		if OpUnary < prec {
			p.fail("expression")
			return nil
		}
		p.next()
		left = &UnaryExpr{Op: tt, X: p.parseExpression(OpUnary)}
		precLeft = OpUnary
	case AddToken:
		if OpUnary < prec {
			p.fail("expression")
			return nil
		}
		p.next()
		left = &UnaryExpr{Op: PosToken, X: p.parseExpression(OpUnary)}
		precLeft = OpUnary
	case SubToken:
		if OpUnary < prec {
			p.fail("expression")
			return nil
		}
		p.next()
		left = &UnaryExpr{Op: NegToken, X: p.parseExpression(OpUnary)}
		precLeft = OpUnary
	case IncrToken:
		if OpUpdate < prec {
			p.fail("expression")
			return nil
		}
		p.next()
		left = &UnaryExpr{Op: PreIncrToken, X: p.parseExpression(OpUnary)}
		precLeft = OpUnary
	case DecrToken:
		if OpUpdate < prec {
			p.fail("expression")
			return nil
		}
		p.next()
		left = &UnaryExpr{Op: PreDecrToken, X: p.parseExpression(OpUnary)}
		precLeft = OpUnary
	case AwaitToken:
		// either accepted as IdentifierReference or as AwaitExpression
		if p.await && prec <= OpUnary {
			p.next()
			left = &UnaryExpr{Op: tt, X: p.parseExpression(OpUnary)}
			precLeft = OpUnary
		} else if p.await {
			p.fail("expression")
			return nil
		} else {
			left = &Var{Data: p.data}
			p.next()
		}
	case NewToken:
		p.next()
		if p.tt == DotToken {
			p.next()
			if !p.consume("new.target expression", TargetToken) {
				return nil
			}
			left = &NewTargetExpr{}
			precLeft = OpMember
		} else {
			newExpr := &NewExpr{X: p.parseExpression(OpNew)}
			if p.tt == OpenParenToken {
				args := p.parseArguments()
				newExpr.Args = &args
				precLeft = OpMember
			} else {
				precLeft = OpNew
			}
			left = newExpr
		}
	case ImportToken:
		// OpMember < prec does never happen
		left = &LiteralExpr{TokenType: p.tt, Data: p.data}
		p.next()
		if p.tt == DotToken {
			p.next()
			if !p.consume("import.meta expression", MetaToken) {
				return nil
			}
			left = &ImportMetaExpr{}
			precLeft = OpMember
		} else if p.tt != OpenParenToken {
			p.fail("import expression", OpenParenToken)
			return nil
		} else if OpCall < prec {
			p.fail("expression")
			return nil
		} else {
			precLeft = OpCall
		}
	case SuperToken:
		// OpMember < prec does never happen
		left = &LiteralExpr{TokenType: p.tt, Data: p.data}
		p.next()
		if OpCall < prec && p.tt != DotToken && p.tt != OpenBracketToken {
			p.fail("super expression", OpenBracketToken, DotToken)
			return nil
		} else if p.tt != DotToken && p.tt != OpenBracketToken && p.tt != OpenParenToken {
			p.fail("super expression", OpenBracketToken, OpenParenToken, DotToken)
			return nil
		}
		if OpCall < prec {
			precLeft = OpMember
		} else {
			precLeft = OpCall
		}
	case YieldToken:
		// either accepted as IdentifierReference or as YieldExpression
		if p.yield && prec <= OpAssign {
			// YieldExpression
			p.next()
			yieldExpr := YieldExpr{}
			if !p.prevLT {
				yieldExpr.Generator = p.tt == MulToken
				if yieldExpr.Generator {
					p.next()
					yieldExpr.X = p.parseExpression(OpAssign)
				} else if p.tt != CloseBraceToken && p.tt != CloseBracketToken && p.tt != CloseParenToken && p.tt != ColonToken && p.tt != CommaToken && p.tt != SemicolonToken {
					yieldExpr.X = p.parseExpression(OpAssign)
				}
			}
			left = &yieldExpr
			precLeft = OpAssign
		} else if p.yield {
			p.fail("expression")
			return nil
		} else {
			left = &Var{Data: p.data}
			p.next()
		}
	case AsyncToken:
		// parseAsyncExpression also parses the rest of the expression
		async, asyncLoc := p.data, p.tokLoc()
		p.next()
		left = p.parseAsyncExpression(prec, async, asyncLoc)
		p.exprLevel--
		return left
	case ClassToken:
		prevIn := p.in
		p.in = true
		left = p.parseAnyClass(true, start)
		p.in = prevIn
	case FunctionToken:
		prevIn := p.in
		p.in = true
		left = p.parseFunc(false, true, start)
		p.in = prevIn
	case TemplateToken, TemplateStartToken:
		prevIn := p.in
		p.in = true
		template := p.parseTemplateLiteral()
		left = &template
		p.in = prevIn
	case PrivateIdentifierToken:
		if OpCompare < prec || !p.in {
			p.fail("expression")
			return nil
		}
		left = &Var{Data: p.data}
		p.next()
		if p.tt != InToken {
			p.fail("relational expression", InToken)
			return nil
		}
	default:
		p.fail("expression")
		return nil
	}
	p.setLoc(left, start)
	suffix := p.parseExpressionSuffix(left, prec, precLeft)
	p.exprLevel--
	return suffix
}

// parseExpressionSuffix parses an expression recursively by their suffixes. prec is the precedence level (or higher) that is allowed (we may return earlier when an operator has a lower precedence), while precLeft is the precedence level of the preceding (left side) of the expression at this point (may be an error if it is lower than allowed). For example: when we encounter || we parse LogicalOR: LogicalOR || LogicalAND, if prec is higher than LogicalOR we return the expression and parse || and the rest higher up, if precLeft is lower than LogicalOR (the part before ||), this is invalid syntax.
func (p *Parser) parseExpressionSuffix(left IExpr, prec, precLeft OpPrec) IExpr {
	if left == nil {
		return nil
	}
	// every node built here wraps the expression to its left, so they all start where left starts
	start := left.Location().Start
	for i := 0; ; i++ {
		if 1000 < p.exprLevel+i {
			p.failMessage("too many nested expressions")
			return nil
		}

		switch tt := p.tt; tt {
		case EqToken, MulEqToken, DivEqToken, ModEqToken, ExpEqToken, AddEqToken, SubEqToken, LtLtEqToken, GtGtEqToken, GtGtGtEqToken, BitAndEqToken, BitXorEqToken, BitOrEqToken, AndEqToken, OrEqToken, NullishEqToken:
			if OpAssign < prec {
				return left
			} else if precLeft < OpLHS {
				p.fail("expression")
				return nil
			}
			p.next()
			// the right-hand side is never a binding, even when the left-hand side is a binding pattern with an initializer in arrow function parameters
			prevAssumeArrowFunc := p.assumeArrowFunc
			p.assumeArrowFunc = false
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpAssign)}
			p.assumeArrowFunc = prevAssumeArrowFunc && tt == EqToken
			precLeft = OpAssign
		case LtToken, LtEqToken, GtToken, GtEqToken, InToken, InstanceofToken:
			if OpCompare < prec || !p.in && tt == InToken {
				return left
			} else if precLeft < OpCompare {
				// can only fail after a yield or arrow function expression
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpShift)}
			precLeft = OpCompare
		case EqEqToken, NotEqToken, EqEqEqToken, NotEqEqToken:
			if OpEquals < prec {
				return left
			} else if precLeft < OpEquals {
				// can only fail after a yield or arrow function expression
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpCompare)}
			precLeft = OpEquals
		case AndToken:
			if OpAnd < prec {
				return left
			} else if precLeft < OpAnd {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpBitOr)}
			precLeft = OpAnd
		case OrToken:
			if OpOr < prec {
				return left
			} else if precLeft < OpOr {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpAnd)}
			precLeft = OpOr
		case NullishToken:
			if OpCoalesce < prec {
				return left
			} else if precLeft < OpBitOr && precLeft != OpCoalesce {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpBitOr)}
			precLeft = OpCoalesce
		case DotToken:
			// OpMember < prec does never happen
			if precLeft < OpLHS {
				if p.prevLT {
					// an arrow function with a block body cannot be continued, so a line break ends the statement (ASI)
					return left
				}
				p.fail("expression")
				return nil
			} else if OpMember < precLeft {
				precLeft = OpMember
			}
			p.next()
			if !IsIdentifierName(p.tt) && p.tt != PrivateIdentifierToken {
				p.fail("dot expression", IdentifierToken)
				return nil
			}
			if p.tt == PrivateIdentifierToken {
				left = &DotExpr{X: left, Y: &Var{Loc: p.tokLoc(), Data: p.data}}
			} else {
				left = &DotExpr{X: left, Y: &LiteralExpr{Loc: p.tokLoc(), TokenType: IdentifierToken, Data: p.data}}
			}
			p.next()
		case OpenBracketToken:
			// OpMember < prec does never happen
			if precLeft < OpLHS {
				if p.prevLT {
					// an arrow function with a block body cannot be continued, so a line break ends the statement (ASI)
					return left
				}
				p.fail("expression")
				return nil
			} else if OpMember < precLeft {
				precLeft = OpMember
			}
			p.next()
			prevIn := p.in
			p.in = true
			left = &IndexExpr{X: left, Y: p.parseExpression(OpExpr)}
			p.in = prevIn
			if !p.consume("index expression", CloseBracketToken) {
				return nil
			}
		case OpenParenToken:
			if OpCall < prec {
				return left
			} else if precLeft < OpLHS {
				if p.prevLT {
					// an arrow function with a block body cannot be continued, so a line break ends the statement (ASI)
					return left
				}
				p.fail("expression")
				return nil
			} else if OpCall < precLeft {
				precLeft = OpCall
			}
			prevIn := p.in
			p.in = true
			left = &CallExpr{X: left, Args: p.parseArguments()}
			p.in = prevIn
		case TemplateToken, TemplateStartToken:
			// OpMember < prec does never happen
			if precLeft < OpLHS {
				if p.prevLT {
					// an arrow function with a block body cannot be continued, so a line break ends the statement (ASI)
					return left
				}
				p.fail("expression")
				return nil
			} else if OpMember < precLeft {
				precLeft = OpMember
			}
			prevIn := p.in
			p.in = true
			template := p.parseTemplateLiteral()
			template.Tag = left
			left = &template
			p.in = prevIn
		case OptChainToken:
			if OpOpt < prec {
				return left
			} else if precLeft < OpLHS {
				if p.prevLT {
					// an arrow function with a block body cannot be continued, so a line break ends the statement (ASI)
					return left
				}
				p.fail("expression")
				return nil
			}
			p.next()
			if p.tt == OpenParenToken {
				left = &CallExpr{X: left, Args: p.parseArguments(), Optional: true}
			} else if p.tt == OpenBracketToken {
				p.next()
				left = &IndexExpr{X: left, Y: p.parseExpression(OpExpr), Optional: true}
				if !p.consume("optional chaining expression", CloseBracketToken) {
					return nil
				}
			} else if p.tt == TemplateToken || p.tt == TemplateStartToken {
				template := p.parseTemplateLiteral()
				template.Tag = left
				template.Optional = true
				left = &template
			} else if IsIdentifierName(p.tt) {
				left = &DotExpr{X: left, Y: &LiteralExpr{Loc: p.tokLoc(), TokenType: IdentifierToken, Data: p.data}, Optional: true}
				p.next()
			} else if p.tt == PrivateIdentifierToken {
				left = &DotExpr{X: left, Y: &Var{Loc: p.tokLoc(), Data: p.data}, Optional: true}
				p.next()
			} else {
				p.fail("optional chaining expression", IdentifierToken, OpenParenToken, OpenBracketToken, TemplateToken)
				return nil
			}
			precLeft = OpOpt
		case IncrToken:
			if p.prevLT || OpUpdate < prec {
				return left
			} else if precLeft < OpLHS {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &UnaryExpr{Op: PostIncrToken, X: left}
			precLeft = OpUpdate
		case DecrToken:
			if p.prevLT || OpUpdate < prec {
				return left
			} else if precLeft < OpLHS {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &UnaryExpr{Op: PostDecrToken, X: left}
			precLeft = OpUpdate
		case ExpToken:
			if OpExp < prec {
				return left
			} else if precLeft < OpUpdate {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpExp)}
			precLeft = OpExp
		case MulToken, DivToken, ModToken:
			if OpMul < prec {
				return left
			} else if precLeft < OpMul {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpExp)}
			precLeft = OpMul
		case AddToken, SubToken:
			if OpAdd < prec {
				return left
			} else if precLeft < OpAdd {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpMul)}
			precLeft = OpAdd
		case LtLtToken, GtGtToken, GtGtGtToken:
			if OpShift < prec {
				return left
			} else if precLeft < OpShift {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpAdd)}
			precLeft = OpShift
		case BitAndToken:
			if OpBitAnd < prec {
				return left
			} else if precLeft < OpBitAnd {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpEquals)}
			precLeft = OpBitAnd
		case BitXorToken:
			if OpBitXor < prec {
				return left
			} else if precLeft < OpBitXor {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpBitAnd)}
			precLeft = OpBitXor
		case BitOrToken:
			if OpBitOr < prec {
				return left
			} else if precLeft < OpBitOr {
				p.fail("expression")
				return nil
			}
			p.next()
			left = &BinaryExpr{Op: tt, X: left, Y: p.parseExpression(OpBitXor)}
			precLeft = OpBitOr
		case QuestionToken:
			if OpAssign < prec {
				return left
			} else if precLeft < OpCoalesce {
				p.fail("expression")
				return nil
			}
			p.next()
			prevIn := p.in
			p.in = true
			ifExpr := p.parseExpression(OpAssign)
			p.in = prevIn
			if !p.consume("conditional expression", ColonToken) {
				return nil
			}
			elseExpr := p.parseExpression(OpAssign)
			left = &CondExpr{Cond: left, X: ifExpr, Y: elseExpr}
			precLeft = OpAssign
		case CommaToken:
			if OpExpr < prec {
				return left
			}
			p.next()
			if commaExpr, ok := left.(*CommaExpr); ok {
				commaExpr.List = append(commaExpr.List, p.parseExpression(OpAssign))
				i-- // adjust expression nesting limit
			} else {
				left = &CommaExpr{List: []IExpr{left, p.parseExpression(OpAssign)}}
			}
			precLeft = OpExpr
		case ArrowToken:
			// handle identifier => ..., where identifier could also be yield or await
			if OpAssign < prec {
				return left
			} else if precLeft < OpPrimary || p.prevLT {
				p.fail("expression")
				return nil
			}

			v, ok := left.(*Var)
			if !ok {
				p.fail("expression")
				return nil
			}

			left = p.parseIdentifierArrowFunc(v)
			precLeft = OpAssign
		default:
			return left
		}
		p.setLoc(left, start)
	}
}

func (p *Parser) parseAssignExprOrParam() IExpr {
	// this could be a BindingElement or an AssignmentExpression. Here we handle BindingIdentifier with a possible Initializer, BindingPattern will be handled by parseArrayLiteral or parseObjectLiteral
	if p.assumeArrowFunc && p.isIdentifierReference(p.tt) {
		tt, data, loc := p.tt, p.data, p.tokLoc()
		p.next()
		if p.tt == EqToken || p.tt == CommaToken || p.tt == CloseParenToken || p.tt == CloseBraceToken || p.tt == CloseBracketToken {
			p.assumeArrowFunc = false
			left := p.parseExpressionSuffix(&Var{Loc: loc, Data: data}, OpAssign, OpPrimary)
			p.assumeArrowFunc = true
			return left
		}
		p.assumeArrowFunc = false
		if tt == AsyncToken {
			return p.parseAsyncExpression(OpAssign, data, loc)
		}
		return p.parseIdentifierExpression(OpAssign, data, loc)
	} else if p.tt != OpenBracketToken && p.tt != OpenBraceToken {
		p.assumeArrowFunc = false
	}
	return p.parseExpression(OpAssign)
}

// parseParenthesizedExpression parses an arrow function, async arrow function, async call or parenthesized expression.
// We are at the opening parenthesis; async is the already consumed async keyword at asyncLoc, or nil.
func (p *Parser) parseParenthesizedExpression(prec OpPrec, async []byte, asyncLoc Loc) IExpr {
	var left IExpr
	precLeft := OpPrimary

	// expect to be at (
	parenStart := p.start
	start := parenStart
	isAsync := async != nil // prevLT is false before open parenthesis
	if isAsync {
		start = asyncLoc.Start
	}
	p.next()

	arrowFunc := &ArrowFunc{}
	prevAssumeArrowFunc, prevIn := p.assumeArrowFunc, p.in
	p.assumeArrowFunc, p.in = true, true

	// Parse an Arguments expression but assume we might be parsing an (async) arrow function or ParenthesisedExpression. If this is really an arrow function, parsing as an Arguments expression cannot fail as AssignmentExpression, ArrayLiteral, and ObjectLiteral are supersets of SingleNameBinding, ArrayBindingPattern, and ObjectBindingPattern respectively.

	rests := 0
	var args Args
	for p.tt != CloseParenToken && p.tt != ErrorToken {
		if 0 < len(args.List) && args.List[len(args.List)-1].Rest {
			// only last parameter can have ellipsis
			p.assumeArrowFunc = false
			if !isAsync {
				p.fail("arrow function", CloseParenToken)
			}
		}

		argStart := p.start
		rest := p.tt == EllipsisToken
		if rest {
			p.next()
			rests++
		}

		value := p.parseAssignExprOrParam()
		args.List = append(args.List, Arg{Loc: p.loc(argStart), Value: value, Rest: rest})
		if p.tt != CommaToken {
			break
		}
		p.next()
	}
	if p.tt != CloseParenToken {
		p.fail("expression")
		return nil
	}
	p.next()
	args.Loc = p.loc(parenStart)
	isArrowFunc := !p.prevLT && p.tt == ArrowToken && p.assumeArrowFunc
	hasLastRest := 0 < rests && p.assumeArrowFunc
	p.assumeArrowFunc, p.in = prevAssumeArrowFunc, prevIn

	if isArrowFunc {
		prevAwait, prevYield := p.await, p.yield
		p.await, p.yield = isAsync, false

		// arrow function
		arrowFunc.Async = isAsync
		arrowFunc.Params = Params{Loc: args.Loc, List: make([]BindingElement, 0, len(args.List)-rests)}
		for _, arg := range args.List {
			if arg.Rest {
				arrowFunc.Params.Rest = p.exprToBinding(arg.Value)
			} else {
				arrowFunc.Params.List = append(arrowFunc.Params.List, p.exprToBindingElement(arg.Value)) // can not fail when assumArrowFunc is set
			}
		}
		arrowFunc.Body, arrowFunc.Expr = p.parseArrowFuncBody()

		p.await, p.yield = prevAwait, prevYield

		arrowFunc.Loc = p.loc(start)
		left = arrowFunc
		precLeft = OpAssign
	} else if !isAsync && (len(args.List) == 0 || hasLastRest) {
		p.fail("arrow function", ArrowToken)
		return nil
	} else if isAsync && OpCall < prec || !isAsync && 0 < rests {
		p.fail("expression")
		return nil
	} else if isAsync {
		// call expression
		left = &CallExpr{Loc: p.loc(start), X: &Var{Loc: asyncLoc, Data: async}, Args: args}
		precLeft = OpCall
	} else {
		// parenthesized expression
		if 1 < len(args.List) {
			commaExpr := &CommaExpr{}
			for _, arg := range args.List {
				commaExpr.List = append(commaExpr.List, arg.Value)
			}
			commaExpr.Loc = Loc{args.List[0].Start, args.List[len(args.List)-1].End}
			left = &GroupExpr{Loc: p.loc(start), X: commaExpr}
		} else {
			left = &GroupExpr{Loc: p.loc(start), X: args.List[0].Value}
		}
	}
	return p.parseExpressionSuffix(left, prec, precLeft)
}

// exprToBindingElement and exprToBinding convert a CoverParenthesizedExpressionAndArrowParameterList into FormalParameters.
func (p *Parser) exprToBindingElement(expr IExpr) (bindingElement BindingElement) {
	if expr == nil {
		return
	}
	bindingElement.Loc = expr.Location()
	if assign, ok := expr.(*BinaryExpr); ok && assign.Op == EqToken {
		bindingElement.Binding = p.exprToBinding(assign.X)
		bindingElement.Default = assign.Y
	} else {
		bindingElement.Binding = p.exprToBinding(expr)
	}
	return
}

func (p *Parser) exprToBinding(expr IExpr) (binding IBinding) {
	if expr == nil {
		// no-op
	} else if v, ok := expr.(*Var); ok {
		binding = v
	} else if array, ok := expr.(*ArrayExpr); ok {
		bindingArray := BindingArray{Loc: array.Loc}
		for _, item := range array.List {
			if item.Spread {
				// can only BindingIdentifier or BindingPattern
				bindingArray.Rest = p.exprToBinding(item.Value)
				break
			}
			bindingElement := p.exprToBindingElement(item.Value)
			bindingElement.Loc = item.Loc
			bindingArray.List = append(bindingArray.List, bindingElement)
		}
		binding = &bindingArray
	} else if object, ok := expr.(*ObjectExpr); ok {
		bindingObject := BindingObject{Loc: object.Loc}
		for _, item := range object.List {
			if item.Spread {
				// can only be BindingIdentifier
				bindingObject.Rest = item.Value.(*Var)
				break
			}

			bindingElement := p.exprToBindingElement(item.Value)
			if item.Name == nil || item.Shorthand {
				// IdentifierReference : Initializer
				bindingElement.Default = item.Init
				bindingElement.Loc = item.Loc
			}
			bindingObject.List = append(bindingObject.List, BindingObjectItem{Loc: item.Loc, Key: item.Name, Value: bindingElement, Shorthand: item.Shorthand})
		}
		binding = &bindingObject
	} else {
		p.failMessage("invalid parameters in arrow function")
	}
	return
}

func (p *Parser) isIdentifierReference(tt TokenType) bool {
	return IsIdentifier(tt) || !p.yield && tt == YieldToken || !p.await && tt == AwaitToken
}
