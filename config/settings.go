// Package config finds the formatting options for each file: the rule collection phase.
//
// Options come from these sources, each overriding the ones before it:
//
//  1. the defaults (jsfmt.DefaultOptions)
//  2. .editorconfig files, unless ignored
//  3. the top level of the nearest jsfmt.json
//  4. the overrides in that jsfmt.json whose patterns match the file, in order
//  5. Settings given to the Resolver, such as from command-line flags
//
// A Resolver collects the rules of the first four sources for each directory once, and applies
// the ones that match each file.
package config

import (
	"pkg.termer.net/jsfmt"
)

// Settings are formatting options that a source of configuration sets. A nil field is not set.
// The JSON names are those of jsfmt.schema.json.
type Settings struct {
	PrintWidth        *int                    `json:"printWidth,omitempty"`
	TabWidth          *int                    `json:"tabWidth,omitempty"`
	UseTabs           *bool                   `json:"useTabs,omitempty"`
	EndOfLine         *jsfmt.EndOfLine        `json:"endOfLine,omitempty"`
	SingleQuote       *bool                   `json:"singleQuote,omitempty"`
	BracketSpacing    *bool                   `json:"bracketSpacing,omitempty"`
	ObjectWrap        *jsfmt.ObjectWrap       `json:"objectWrap,omitempty"`
	Semi              *bool                   `json:"semi,omitempty"`
	ArrowParens       *jsfmt.ArrowParens      `json:"arrowParens,omitempty"`
	TrailingComma     *jsfmt.TrailingComma    `json:"trailingComma,omitempty"`
	QuoteProps        *jsfmt.QuoteProps       `json:"quoteProps,omitempty"`
	TernaryStyle      *jsfmt.TernaryStyle     `json:"ternaryStyle,omitempty"`
	OperatorPosition  *jsfmt.OperatorPosition `json:"operatorPosition,omitempty"`
	RequirePragma     *bool                   `json:"requirePragma,omitempty"`
	InsertPragma      *bool                   `json:"insertPragma,omitempty"`
	CheckIgnorePragma *bool                   `json:"checkIgnorePragma,omitempty"`
}

// Apply sets the fields of o that s sets.
func (s *Settings) Apply(o *jsfmt.Options) {
	set(&o.PrintWidth, s.PrintWidth)
	set(&o.TabWidth, s.TabWidth)
	set(&o.UseTabs, s.UseTabs)
	set(&o.EndOfLine, s.EndOfLine)
	set(&o.SingleQuote, s.SingleQuote)
	set(&o.BracketSpacing, s.BracketSpacing)
	set(&o.ObjectWrap, s.ObjectWrap)
	set(&o.Semi, s.Semi)
	set(&o.ArrowParens, s.ArrowParens)
	set(&o.TrailingComma, s.TrailingComma)
	set(&o.QuoteProps, s.QuoteProps)
	set(&o.TernaryStyle, s.TernaryStyle)
	set(&o.OperatorPosition, s.OperatorPosition)
	set(&o.RequirePragma, s.RequirePragma)
	set(&o.InsertPragma, s.InsertPragma)
	set(&o.CheckIgnorePragma, s.CheckIgnorePragma)
}

// Validate reports invalid values.
func (s *Settings) Validate() error {
	o := jsfmt.DefaultOptions()
	s.Apply(&o)
	return o.Validate()
}

func set[T any](dst *T, src *T) {
	if src != nil {
		*dst = *src
	}
}
