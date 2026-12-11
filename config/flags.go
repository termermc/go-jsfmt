package config

import (
	"flag"
	"strconv"

	"pkg.termer.net/jsfmt"
)

// RegisterFlags defines a flag for each option on fs, such as -print-width and -use-tabs, that
// sets the option in s when given. Options that are not given stay unset.
func (s *Settings) RegisterFlags(fs *flag.FlagSet) {
	fs.Var(intFlag{&s.PrintWidth}, "print-width", "line length to keep lines within (default 80)")
	fs.Var(intFlag{&s.TabWidth}, "tab-width", "spaces per indentation level (default 2)")
	fs.Var(boolFlag{&s.UseTabs}, "use-tabs", "indent with tabs")
	fs.Var(stringFlag[jsfmt.EndOfLine]{&s.EndOfLine}, "end-of-line", "line ending: lf, crlf, cr or auto (default lf)")
	fs.Var(boolFlag{&s.SingleQuote}, "single-quote", "use single quotes")
	fs.Var(boolFlag{&s.BracketSpacing}, "bracket-spacing", "print spaces inside object braces (default true)")
	fs.Var(stringFlag[jsfmt.ObjectWrap]{&s.ObjectWrap}, "object-wrap", "object wrapping: preserve or collapse (default preserve)")
	fs.Var(boolFlag{&s.Semi}, "semi", "print semicolons (default true)")
	fs.Var(stringFlag[jsfmt.ArrowParens]{&s.ArrowParens}, "arrow-parens", "arrow function parentheses: always or avoid (default always)")
	fs.Var(stringFlag[jsfmt.TrailingComma]{&s.TrailingComma}, "trailing-comma", "trailing commas: all, es5 or none (default all)")
	fs.Var(stringFlag[jsfmt.QuoteProps]{&s.QuoteProps}, "quote-props", "property quotes: as-needed, consistent or preserve (default as-needed)")
	fs.Var(stringFlag[jsfmt.TernaryStyle]{&s.TernaryStyle}, "ternary-style", "ternary layout: indented or curious (default indented)")
	fs.Var(stringFlag[jsfmt.OperatorPosition]{&s.OperatorPosition}, "operator-position", "operator position: end or start (default end)")
	fs.Var(boolFlag{&s.RequirePragma}, "require-pragma", "only format files with an @format pragma")
	fs.Var(boolFlag{&s.InsertPragma}, "insert-pragma", "insert an @format pragma")
	fs.Var(boolFlag{&s.CheckIgnorePragma}, "check-ignore-pragma", "skip files with an @noformat pragma")
}

type intFlag struct{ p **int }

func (f intFlag) String() string {
	if f.p == nil || *f.p == nil {
		return ""
	}
	return strconv.Itoa(**f.p)
}

func (f intFlag) Set(s string) error {
	n, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	*f.p = &n
	return nil
}

type boolFlag struct{ p **bool }

func (f boolFlag) String() string {
	if f.p == nil || *f.p == nil {
		return ""
	}
	return strconv.FormatBool(**f.p)
}

func (f boolFlag) Set(s string) error {
	b, err := strconv.ParseBool(s)
	if err != nil {
		return err
	}
	*f.p = &b
	return nil
}

func (f boolFlag) IsBoolFlag() bool { return true }

type stringFlag[T ~string] struct{ p **T }

func (f stringFlag[T]) String() string {
	if f.p == nil || *f.p == nil {
		return ""
	}
	return string(**f.p)
}

func (f stringFlag[T]) Set(s string) error {
	v := T(s)
	*f.p = &v
	return nil
}
