package jsfmt

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	"pkg.termer.net/jsfmt/internal/js"
	"pkg.termer.net/jsfmt/internal/parse"
	"pkg.termer.net/jsfmt/internal/printer"
)

// printProgram formats a program with the printer, keeping its byte order mark and shebang,
// and checks that the result means the same program.
func printProgram(src []byte, ast *js.AST, opts Options, eol string, cursor, alignment int) ([]byte, int, error) {
	popts := printerOptions(opts, eol, alignment)
	var out bytes.Buffer
	body := src
	if n := bomLen(src); n > 0 {
		out.Write(src[:n])
	}
	keepCursor := -1 // the cursor in the byte order mark or the shebang, which are copied
	if cursor >= 0 && cursor < bomLen(src) {
		keepCursor = cursor
	}
	for _, c := range ast.Comments {
		if bytes.HasPrefix(c.Value, []byte("#!")) {
			if cursor >= 0 && cursor <= c.End {
				keepCursor = out.Len() + min(cursor-c.Start, len(bytes.TrimRight(c.Value, " \t")))
			}
			out.Write(bytes.TrimRight(c.Value, " \t"))
			out.WriteString(eol)
			if blankLineAfter(src, c.End) && len(ast.List) > 0 {
				out.WriteString(eol)
			}
		}
	}
	printed, newCursor, err := printer.PrintCursor(body, ast, popts, cursor)
	if err != nil {
		return nil, -1, fmt.Errorf("internal error: %w", err)
	}
	if printed == eol && out.Len() > 0 || printed == "" && out.Len() == 0 {
		printed = ""
	}
	if keepCursor >= 0 {
		newCursor = keepCursor
	} else if newCursor >= 0 {
		newCursor = out.Len() + min(newCursor, len(printed))
	}
	out.WriteString(printed)

	// Check the result: it must parse to the same program.
	res := out.Bytes()
	check := make([]byte, len(res), len(res)+1)
	copy(check, res)
	ast2, err := js.Parse(parse.NewInputBytes(check), js.Options{})
	if err != nil {
		return nil, -1, fmt.Errorf("internal error: the formatted program does not parse: %w", err)
	}
	if ok, diff := sameProgram(ast, ast2); !ok {
		return nil, -1, fmt.Errorf("internal error: formatting changed the program: %s", diff)
	}
	if diff := sameComments(ast, ast2); diff != "" {
		return nil, -1, fmt.Errorf("internal error: formatting changed the comments: %s", diff)
	}
	return res, newCursor, nil
}

// blankLineAfter reports whether the line after the one that ends at end is blank.
func blankLineAfter(src []byte, end int) bool {
	i := end
	for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i < len(src) && src[i] == '\r' {
		i++
	}
	if i < len(src) && src[i] == '\n' {
		i++
	}
	for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	return i < len(src) && (src[i] == '\n' || src[i] == '\r')
}

// sameComments compares the comments of two programs, ignoring the indentation of the lines of
// block comments and spaces at the ends of lines. It returns a description of the first
// difference, or "".
func sameComments(a, b *js.AST) string {
	ca, cb := commentTexts(a), commentTexts(b)
	sort.Strings(ca)
	sort.Strings(cb)
	for i := 0; i < len(ca) || i < len(cb); i++ {
		switch {
		case i >= len(ca):
			return fmt.Sprintf("added %q", cb[i])
		case i >= len(cb):
			return fmt.Sprintf("dropped %q", ca[i])
		case ca[i] != cb[i]:
			return fmt.Sprintf("%q became %q", ca[i], cb[i])
		}
	}
	return ""
}

func commentTexts(ast *js.AST) []string {
	var out []string
	for _, c := range ast.Comments {
		lines := strings.Split(string(normalizeNewlines(c.Value)), "\n")
		for i, l := range lines {
			lines[i] = strings.TrimSpace(l)
		}
		out = append(out, strings.Join(lines, "\n"))
	}
	return out
}

// printerOptions returns the printer's options for opts.
func printerOptions(opts Options, eol string, alignment int) printer.Options {
	return printer.Options{
		PrintWidth:       opts.PrintWidth,
		TabWidth:         opts.TabWidth,
		UseTabs:          opts.UseTabs,
		Newline:          eol,
		SingleQuote:      opts.SingleQuote,
		BracketSpacing:   opts.BracketSpacing,
		ObjectWrapKeep:   opts.ObjectWrap == ObjectWrapPreserve,
		Semi:             opts.Semi,
		ArrowParensAvoid: opts.ArrowParens == ArrowParensAvoid,
		TrailingComma:    string(opts.TrailingComma),
		QuoteProps:       string(opts.QuoteProps),
		CuriousTernaries: opts.TernaryStyle == TernaryStyleCurious,
		OperatorAtStart:  opts.OperatorPosition == OperatorPositionStart,
		Alignment:        alignment,
	}
}
