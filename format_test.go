package jsfmt

import (
	"errors"
	"strings"
	"testing"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		name, src, want string
		opts            func(*Options)
	}{
		{"empty", "", "", nil},
		{"only blank lines", "\n \n\t\n", "", nil},
		{"final newline added", "a = 1", "a = 1;\n", nil},
		{"trailing blank lines", "a = 1\n\n\n", "a = 1;\n", nil},
		{"leading blank lines", "\n\n  \na = 1\n", "a = 1;\n", nil},
		{"trailing whitespace", "a = 1;  \t\nb = 2 \n", "a = 1;\nb = 2;\n", nil},
		{"blank line runs", "a\n\n\n\nb\n\nc\n", "a;\n\nb;\n\nc;\n", nil},
		{"blank lines with spaces", "a\n  \n\t\nb\n", "a;\n\nb;\n", nil},
		{"reindented", "if (a) {\n    b()\n}\n", "if (a) {\n  b();\n}\n", nil},
		{"template kept", "a = `x  \n\n\n  y  `  \n", "a = `x  \n\n\n  y  `;\n", nil},
		{"template line endings", "a = `x\r\ny`\r\n", "a = `x\ny`;\n", nil},
		{"nested template kept", "a = `${b(`  \n\n\n`)}`\n", "a = `${b(`  \n\n\n`)}`;\n", nil},
		{"block comment kept", "/* a  \n\n\n b */  \nc\n", "/* a  \n\n\n b */\nc;\n", nil},
		{"line comment trimmed", "// a  \nb\n", "// a\nb;\n", nil},
		{"crlf to lf", "a\r\nb\r\n", "a;\nb;\n", nil},
		{"cr to lf", "a\rb\r", "a;\nb;\n", nil},
		{"lf to crlf", "a\n\nb\n", "a;\r\n\r\nb;\r\n", func(o *Options) { o.EndOfLine = EndOfLineCRLF }},
		{"auto keeps crlf", "a\r\nb\nc", "a;\r\nb;\r\nc;\r\n", func(o *Options) { o.EndOfLine = EndOfLineAuto }},
		{"auto without line ending", "a", "a;\n", func(o *Options) { o.EndOfLine = EndOfLineAuto }},
		{"bom kept", "\xef\xbb\xbf\n\na \n", "\xef\xbb\xbfa;\n", nil},
		{"shebang kept", "#!/usr/bin/env node  \n\n\na\n", "#!/usr/bin/env node\n\na;\n", nil},

		{"require pragma missing", "a  \n", "a  \n", func(o *Options) { o.RequirePragma = true }},
		{"require pragma present", "/** @format */\na  \n", "/** @format */\na;\n", func(o *Options) { o.RequirePragma = true }},
		{"require pragma not a docblock", "a\n/** @format */\n", "a\n/** @format */\n", func(o *Options) { o.RequirePragma = true }},
		{"require pragma in a word", "/** @formats */\na\n", "/** @formats */\na\n", func(o *Options) { o.RequirePragma = true }},
		{"ignore pragma", "/**\n * @noformat\n */\na  \n", "/**\n * @noformat\n */\na  \n", func(o *Options) { o.CheckIgnorePragma = true }},
		{"ignore pragma unchecked", "/** @noformat */\na  \n", "/** @noformat */\na;\n", nil},

		{"insert pragma", "a = 1\n", "/** @format */\n\na = 1;\n", func(o *Options) { o.InsertPragma = true }},
		{"insert pragma in empty file", "", "/** @format */\n", func(o *Options) { o.InsertPragma = true }},
		{"insert pragma after shebang", "#!/bin/node\na\n", "#!/bin/node\n/** @format */\n\na;\n", func(o *Options) { o.InsertPragma = true }},
		{"insert pragma before line comment", "// c\na\n", "/** @format */\n\n// c\na;\n", func(o *Options) { o.InsertPragma = true }},
		{"insert pragma into docblock", "/** doc */\na\n", "/**\n * doc\n *\n * @format\n */\n\na;\n", func(o *Options) { o.InsertPragma = true }},
		{"insert pragma into multi-line docblock", "/**\n * doc\n *\n * more\n */\n\na\n", "/**\n * doc\n *\n * more\n *\n * @format\n */\n\na;\n", func(o *Options) { o.InsertPragma = true }},
		{"insert pragma with crlf", "/** doc */\r\na\r\n", "/**\r\n * doc\r\n *\r\n * @format\r\n */\r\n\r\na;\r\n", func(o *Options) {
			o.InsertPragma = true
			o.EndOfLine = EndOfLineAuto
		}},
		{"insert pragma already present", "/** @format */\na\n", "/** @format */\na;\n", func(o *Options) { o.InsertPragma = true }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opts := DefaultOptions()
			if tt.opts != nil {
				tt.opts(&opts)
			}
			got, err := Format([]byte(tt.src), opts)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("\n got %q\nwant %q", got, tt.want)
			}
			again, err := Format(got, opts)
			if err != nil {
				t.Fatal(err)
			}
			if string(again) != string(got) {
				t.Errorf("not idempotent:\n once %q\ntwice %q", got, again)
			}
		})
	}
}

func TestFormatRequest(t *testing.T) {
	// | marks the cursor in src and in the wanted output; [ and ] mark the range in src.
	tests := []struct{ name, src, want string }{
		{"cursor before change", "a|  \nb  \n", "a|;\nb;\n"},
		{"cursor in removed whitespace", "a  |  \nb\n", "a;|\nb;\n"},
		{"cursor in removed blank lines", "a\n\n\n|\n\nb\n", "a;\n\n|b;\n"},
		{"cursor after changes", "\n\na  \r\nb|\r\n", "a;\nb|;\n"},
		{"cursor at end", "a|", "a|;\n"},
		{"cursor in object", "const  a = {b:1|,c:2}\n", "const a = { b: 1|, c: 2 };\n"},
		{"cursor between arguments", "f( x,|y )\n", "f(x, |y);\n"},
		{"cursor before moved comment", "const a = {\n  key: |// after colon\n    value,\n};\n", "const a = {\n  // after colon\n  key: |value,\n};\n"},
		{"cursor in keyword", "if(a){f(1,  2)}el|se{  g() }\n", "if (a) {\n  f(1, 2);\n} el|se {\n  g();\n}\n"},
		{"cursor in template", "let s = `t${ a| }`;\n", "let s = `t${a|}`;\n"},
		{"cursor at start", "|  foo()\n", "|foo();\n"},
		{"cursor in shebang", "\ufeff#!/usr/bin/|env node\nx\n", "\ufeff#!/usr/bin/|env node\nx;\n"},
		{"range on one line", "a  \n[b  ]\nc  \n", "a  \nb;  \nc  \n"},
		{"range on some blank lines", "a\n\n[\n\n]\nb  \n", "a\n\n\n\n\nb  \n"},
		{"range on all blank lines", "a\n[\n\n\n\n]b  \n", "a\n\n\n\n\nb  \n"},
		{"range at the end", "a  \nb  \n[c]\n\n\n", "a  \nb  \nc;\n\n\n"},
		{"range in a function", "function f(){\n    [x  =  1;\n  y=2]\n}\n", "function f(){\n    x = 1;\n    y = 2;\n}\n"},
		{"range in a method", "class A {\n  [m( ){ return 1 }]\n}\n", "class A {\n  m() {\n    return 1;\n  }\n}\n"},
		{"range with tabs", "if (a) {\n\t[foo( 1,2 )]\n}\n", "if (a) {\n\tfoo(1, 2);\n}\n"},
		{"range that does not parse alone", "function* g() {\n  [yield   x]\n}\n", "function* g() {\n  yield   x\n}\n"},
		{"range and cursor", "a  \n[b  |  ]\nc  \n", "a  \nb;  |  \nc  \n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := tt.src
			req := Request{Options: DefaultOptions(), Cursor: -1}
			if i := strings.Index(src, "["); i >= 0 {
				j := strings.Index(src, "]")
				src = src[:i] + src[i+1:j] + src[j+1:]
				req.Range = &Range{i, j - 1}
			}
			if i := strings.Index(src, "|"); i >= 0 {
				src = src[:i] + src[i+1:]
				req.Cursor = i
				if req.Range != nil && i > req.Range.End {
					req.Range.End-- // the cursor mark was inside the range
				}
			}
			req.Source = []byte(src)
			res, err := FormatRequest(req)
			if err != nil {
				t.Fatal(err)
			}
			got := string(res.Output)
			if res.Cursor >= 0 {
				got = got[:res.Cursor] + "|" + got[res.Cursor:]
			}
			if got != tt.want {
				t.Errorf("\n got %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestFormatRequestResult(t *testing.T) {
	src := []byte("a;\n")
	res, err := FormatRequest(Request{Source: src, Options: DefaultOptions(), Cursor: -1})
	if err != nil || res.Changed || res.Cursor != -1 || res.Skipped != SkipNone {
		t.Errorf("unchanged: %+v %v", res, err)
	}

	opts := DefaultOptions()
	opts.RequirePragma = true
	res, err = FormatRequest(Request{Source: []byte("a  \n"), Options: opts, Cursor: 2})
	if err != nil || res.Changed || res.Cursor != 2 || res.Skipped != SkipRequirePragma {
		t.Errorf("skipped: %+v %v", res, err)
	}

	// the parser must not write into the caller's buffer, even when it has spare capacity
	buf := []byte("a = 1\nX")
	if _, err := Format(buf[:6], DefaultOptions()); err != nil || string(buf) != "a = 1\nX" {
		t.Errorf("caller's buffer changed: %q %v", buf, err)
	}
}

func TestFormatErrors(t *testing.T) {
	_, err := Format([]byte("a = 1\nb = (\n"), DefaultOptions())
	var serr *SyntaxError
	if !errors.As(err, &serr) {
		t.Fatalf("want a *SyntaxError, got %v", err)
	}
	if serr.Line != 3 || serr.Column != 1 || serr.Offset != 12 {
		t.Errorf("wrong position: %+v", serr)
	}

	opts := DefaultOptions()
	opts.TrailingComma = "some"
	if _, err := Format([]byte("a"), opts); err == nil || !strings.Contains(err.Error(), `trailingComma: invalid value "some"`) {
		t.Errorf("invalid options: %v", err)
	}
	for _, req := range []Request{
		{Source: []byte("ab"), Options: DefaultOptions(), Range: &Range{1, 3}},
		{Source: []byte("ab"), Options: DefaultOptions(), Range: &Range{2, 1}},
		{Source: []byte("ab"), Options: DefaultOptions(), Cursor: 3},
	} {
		if _, err := FormatRequest(req); err == nil {
			t.Errorf("want an error for %+v", req)
		}
	}
}
