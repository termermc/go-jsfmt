package jsfmt

import (
	"errors"
	"fmt"
)

// Options are the formatting options for one file. The zero value is not valid; start from
// DefaultOptions. The fields and their values match the options in jsfmt.schema.json.
type Options struct {
	PrintWidth        int              // line length to keep lines within
	TabWidth          int              // spaces per indentation level, and the width of a tab
	UseTabs           bool             // indent with tabs
	EndOfLine         EndOfLine        // line ending to write
	SingleQuote       bool             // prefer single quotes for strings
	BracketSpacing    bool             // spaces inside the braces of object literals: { a }
	ObjectWrap        ObjectWrap       // how to wrap object literals
	Semi              bool             // print semicolons at the ends of statements
	ArrowParens       ArrowParens      // parentheses around a sole arrow function parameter
	TrailingComma     TrailingComma    // where to print trailing commas in multi-line lists
	QuoteProps        QuoteProps       // when to quote object property names
	TernaryStyle      TernaryStyle     // how to lay out ternaries that do not fit on one line
	OperatorPosition  OperatorPosition // where binary operators go when an expression is broken
	RequirePragma     bool             // only format files with an @format pragma
	InsertPragma      bool             // insert an @format pragma into formatted files
	CheckIgnorePragma bool             // skip files with an @noformat pragma
}

// NoPrintWidth is the PrintWidth that means no limit, as from max_line_length = off in .editorconfig.
const NoPrintWidth = 1<<31 - 1

// DefaultOptions returns the default options.
func DefaultOptions() Options {
	return Options{
		PrintWidth:       80,
		TabWidth:         2,
		EndOfLine:        EndOfLineLF,
		BracketSpacing:   true,
		ObjectWrap:       ObjectWrapPreserve,
		Semi:             true,
		ArrowParens:      ArrowParensAlways,
		TrailingComma:    TrailingCommaAll,
		QuoteProps:       QuotePropsAsNeeded,
		TernaryStyle:     TernaryStyleIndented,
		OperatorPosition: OperatorPositionEnd,
	}
}

// Validate reports the first invalid option, if any.
func (o Options) Validate() error {
	var errs []error
	if o.PrintWidth < 0 {
		errs = append(errs, fmt.Errorf("printWidth: %d is negative", o.PrintWidth))
	}
	if o.TabWidth < 0 {
		errs = append(errs, fmt.Errorf("tabWidth: %d is negative", o.TabWidth))
	}
	check := func(name string, value string, valid bool) {
		if !valid {
			errs = append(errs, fmt.Errorf("%s: invalid value %q", name, value))
		}
	}
	check("endOfLine", string(o.EndOfLine), o.EndOfLine.valid())
	check("objectWrap", string(o.ObjectWrap), o.ObjectWrap.valid())
	check("arrowParens", string(o.ArrowParens), o.ArrowParens.valid())
	check("trailingComma", string(o.TrailingComma), o.TrailingComma.valid())
	check("quoteProps", string(o.QuoteProps), o.QuoteProps.valid())
	check("ternaryStyle", string(o.TernaryStyle), o.TernaryStyle.valid())
	check("operatorPosition", string(o.OperatorPosition), o.OperatorPosition.valid())
	return errors.Join(errs...)
}

// EndOfLine is the line ending to write.
type EndOfLine string

const (
	EndOfLineLF   EndOfLine = "lf"
	EndOfLineCRLF EndOfLine = "crlf"
	EndOfLineCR   EndOfLine = "cr"
	EndOfLineAuto EndOfLine = "auto" // the line ending of the file's first line, or lf if it has none
)

func (v EndOfLine) valid() bool {
	return v == EndOfLineLF || v == EndOfLineCRLF || v == EndOfLineCR || v == EndOfLineAuto
}

// ObjectWrap is how to wrap object literals.
type ObjectWrap string

const (
	ObjectWrapPreserve ObjectWrap = "preserve" // keep multi-line if there is a line break after {
	ObjectWrapCollapse ObjectWrap = "collapse" // fit on one line if possible
)

func (v ObjectWrap) valid() bool { return v == ObjectWrapPreserve || v == ObjectWrapCollapse }

// ArrowParens is whether to put parentheses around a sole arrow function parameter.
type ArrowParens string

const (
	ArrowParensAlways ArrowParens = "always" // (x) => x
	ArrowParensAvoid  ArrowParens = "avoid"  // x => x
)

func (v ArrowParens) valid() bool { return v == ArrowParensAlways || v == ArrowParensAvoid }

// TrailingComma is where to print trailing commas in multi-line lists.
type TrailingComma string

const (
	TrailingCommaAll  TrailingComma = "all"  // wherever allowed, including parameters and arguments
	TrailingCommaES5  TrailingComma = "es5"  // arrays, objects, imports and exports
	TrailingCommaNone TrailingComma = "none" // nowhere
)

func (v TrailingComma) valid() bool {
	return v == TrailingCommaAll || v == TrailingCommaES5 || v == TrailingCommaNone
}

// QuoteProps is when to quote object property names.
type QuoteProps string

const (
	QuotePropsAsNeeded   QuoteProps = "as-needed"  // only where required
	QuotePropsConsistent QuoteProps = "consistent" // all in an object if any requires it
	QuotePropsPreserve   QuoteProps = "preserve"   // as written
)

func (v QuoteProps) valid() bool {
	return v == QuotePropsAsNeeded || v == QuotePropsConsistent || v == QuotePropsPreserve
}

// TernaryStyle is how to lay out ternaries that do not fit on one line.
type TernaryStyle string

const (
	TernaryStyleIndented TernaryStyle = "indented" // ? and : start the branch lines; chains indent
	TernaryStyleCurious  TernaryStyle = "curious"  // ? ends the condition line; chains stay flat
)

func (v TernaryStyle) valid() bool { return v == TernaryStyleIndented || v == TernaryStyleCurious }

// OperatorPosition is where binary operators go when an expression is broken across lines.
type OperatorPosition string

const (
	OperatorPositionEnd   OperatorPosition = "end"   // at the end of the line before the break
	OperatorPositionStart OperatorPosition = "start" // at the start of the line after the break
)

func (v OperatorPosition) valid() bool {
	return v == OperatorPositionEnd || v == OperatorPositionStart
}
