// Package jsfmt formats JavaScript and JSON source text as Prettier 3.10.2 does.
//
// Format formats a JavaScript source with Options, which start from DefaultOptions:
//
//	out, err := jsfmt.Format(src, jsfmt.DefaultOptions())
//
// FormatRequest also takes the Language of the source (LanguageOf finds it from a file name), a
// Range to limit formatting to, and a cursor position to map to the output. It reports whether
// the output differs from the input, and whether a pragma made it skip the source. A syntax
// error, or a value that a JSON language does not allow, is returned as a *SyntaxError.
//
// Every result is checked before it is returned: it must parse, and it must be the same program
// or JSON value as the input, with the same comments. A result that fails the check is an
// internal error, a bug in jsfmt, and is not returned.
//
// The functions are safe to call from several goroutines at once. Package config finds the
// options of files from configuration files, package batch formats files and directory trees,
// and package cli is the jsfmt command. docs/prettier.md in the repository lists where jsfmt
// differs from Prettier.
package jsfmt
