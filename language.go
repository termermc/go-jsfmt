package jsfmt

import (
	"path/filepath"
	"strings"
)

// Language is the language of a source text, which decides how it is read and printed.
type Language string

const (
	JavaScript Language = "javascript"

	// JSON is read leniently, as Prettier does: comments, single quotes, unquoted keys and
	// trailing commas are accepted. It is printed with keys and strings in double quotes and no
	// trailing commas; comments are kept.
	JSON Language = "json"

	// JSONC is JSON with comments, printed as JSON except that trailing commas follow
	// Options.TrailingComma.
	JSONC Language = "jsonc"

	// JSON5 (https://spec.json5.org) is printed as JavaScript: keys are unquoted as
	// Options.QuoteProps says, and strings and trailing commas follow the options.
	JSON5 Language = "json5"

	// JSONStringify is strict JSON, without comments, printed as JSON.stringify(value, null, 2)
	// does: every non-empty object and array is broken, one item per line. Prettier uses it for
	// package.json, package-lock.json and composer.json, which tools rewrite this way.
	JSONStringify Language = "json-stringify"
)

// IsJSON reports whether l is one of the JSON languages.
func (l Language) IsJSON() bool {
	return l == JSON || l == JSONC || l == JSON5 || l == JSONStringify
}

// The names and extensions of files in each language, after Prettier's (from GitHub's Linguist).
// Generated files such as lock files are left out, since formatting them only makes diffs; the
// exception is package-lock.json, which npm itself writes in the strict JSON layout.
var (
	languageByName = map[string]Language{
		"package.json":      JSONStringify,
		"package-lock.json": JSONStringify,
		"composer.json":     JSONStringify,
		".arcconfig":        JSON,
		".auto-changelog":   JSON,
		".babelrc":          JSON,
		".c8rc":             JSON,
		".htmlhintrc":       JSON,
		".imgbotconfig":     JSON,
		".jscsrc":           JSON,
		".jshintrc":         JSON,
		".jslintrc":         JSON,
		".nycrc":            JSON,
		".swcrc":            JSON,
		".tern-config":      JSON,
		".tern-project":     JSON,
		".watchmanconfig":   JSON,
	}
	languageByExtension = map[string]Language{
		".js":                   JavaScript,
		".mjs":                  JavaScript,
		".cjs":                  JavaScript,
		".json":                 JSON,
		".4dform":               JSON,
		".4dproject":            JSON,
		".avsc":                 JSON,
		".geojson":              JSON,
		".gltf":                 JSON,
		".har":                  JSON,
		".ice":                  JSON,
		".json-tmlanguage":      JSON,
		".mcmeta":               JSON,
		".tfstate":              JSON,
		".topojson":             JSON,
		".webapp":               JSON,
		".webmanifest":          JSON,
		".yy":                   JSON,
		".yyp":                  JSON,
		".importmap":            JSONStringify,
		".jsonc":                JSONC,
		".code-snippets":        JSONC,
		".code-workspace":       JSONC,
		".sublime-build":        JSONC,
		".sublime-color-scheme": JSONC,
		".sublime-commands":     JSONC,
		".sublime-completions":  JSONC,
		".sublime-keymap":       JSONC,
		".sublime-macro":        JSONC,
		".sublime-menu":         JSONC,
		".sublime-mousemap":     JSONC,
		".sublime-project":      JSONC,
		".sublime-settings":     JSONC,
		".sublime-theme":        JSONC,
		".sublime-workspace":    JSONC,
		".sublime_metrics":      JSONC,
		".sublime_session":      JSONC,
		".json5":                JSON5,
	}
)

// LanguageOf returns the language of the file at path, by its name, or "" if jsfmt does not
// know it. Files with comments in the JSON format but the .json extension, such as
// tsconfig.json, are JSON, which keeps comments.
func LanguageOf(path string) Language {
	base := filepath.Base(path)
	if l, ok := languageByName[base]; ok {
		return l
	}
	return languageByExtension[strings.ToLower(filepath.Ext(base))]
}
