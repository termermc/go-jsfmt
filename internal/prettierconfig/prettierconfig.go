// Package prettierconfig converts a Prettier configuration into a jsfmt configuration: a jsfmt.json5 file
// that keeps the comments of the Prettier config, or a jsfmt.json file.
//
// It reads JSON configs (.prettierrc, .prettierrc.json, .prettierrc.json5, and the "prettier" key of
// package.json) and JavaScript configs (.prettierrc.js, prettier.config.js, and their .mjs and .cjs
// forms). A JavaScript config is not run: the exported value must be built from literals, arrays,
// objects, spreads of those, and identifiers bound by top-level declarations. TypeScript, YAML and
// TOML configs, and configs that name a shared config to load, are not supported.
package prettierconfig

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"pkg.termer.net/jsfmt/internal/js"
	"pkg.termer.net/jsfmt/internal/json5"
	"pkg.termer.net/jsfmt/internal/parse"
)

// ErrNotFound is returned by Find when a directory has no Prettier config.
var ErrNotFound = errors.New("no Prettier config found")

// ErrUnsupported is wrapped by the errors for configs in formats that cannot be converted.
var ErrUnsupported = errors.New("unsupported Prettier config")

// searchFiles are the names of the files Prettier reads its config from, in the order it looks for them.
var searchFiles = []string{
	"package.json",
	"package.yaml",
	".prettierrc",
	".prettierrc.json",
	".prettierrc.yaml",
	".prettierrc.yml",
	".prettierrc.json5",
	".prettierrc.js",
	".prettierrc.ts",
	".prettierrc.mjs",
	".prettierrc.mts",
	".prettierrc.cjs",
	".prettierrc.cts",
	"prettier.config.js",
	"prettier.config.ts",
	"prettier.config.mjs",
	"prettier.config.mts",
	"prettier.config.cjs",
	"prettier.config.cts",
	".prettierrc.toml",
}

// Find returns the path of the Prettier config in dir that Prettier would use, or ErrNotFound. It does not
// look in parent directories. package.json and package.yaml count only if they have a "prettier" key. The
// file found may be in a format that Convert does not support: Prettier would read that file and no other.
func Find(dir string) (string, error) {
	for _, name := range searchFiles {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return "", err
		}
		if name == "package.json" {
			if v, err := parseJSON(&source{name: path, data: data}); err != nil || v.Kind != json5.Object {
				continue
			} else if _, ok := v.Get("prettier"); !ok {
				continue
			}
		} else if name == "package.yaml" && !hasYAMLKey(data, "prettier") {
			continue
		}
		return path, nil
	}
	return "", ErrNotFound
}

// hasYAMLKey reports whether a YAML document has a top-level key, by looking for it at the start of a line.
func hasYAMLKey(data []byte, key string) bool {
	for line := range bytes.Lines(data) {
		rest, ok := bytes.CutPrefix(line, []byte(key))
		if ok && bytes.HasPrefix(bytes.TrimLeft(rest, " \t"), []byte(":")) {
			return true
		}
	}
	return false
}

// Format is the format of a converted configuration.
type Format int

const (
	// JSON5 is the format of jsfmt.json5. It keeps the comments of the Prettier config: those on the lines
	// before an option or an override, after it on its line, and at the end of an object.
	JSON5 Format = iota

	// JSON is the format of jsfmt.json, which has no comments.
	JSON
)

// Result is a converted configuration.
type Result struct {
	// Data is the jsfmt.json5 or jsfmt.json document, ending in a newline. Its "$schema" is SchemaUrl. It
	// holds only the options the Prettier config sets, in the same order; jsfmt's defaults are those of
	// Prettier 3.
	Data []byte

	// Warnings lists what was left out or changed, in source order.
	Warnings []Warning
}

// Warning is something in the Prettier config that has no exact counterpart in the jsfmt config.
type Warning struct {
	File         string
	Line, Column int // 1-based; the column counts characters
	Message      string
}

func (w Warning) String() string {
	return fmt.Sprintf("%s:%d:%d: %s", w.File, w.Line, w.Column, w.Message)
}

// ConvertFile reads the Prettier config at path and converts it.
func ConvertFile(path string, format Format) (*Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Convert(path, data, format)
}

// Convert converts the Prettier config data, read from the file name. The file's base name says what format
// it is in, as it does for Prettier.
func Convert(name string, data []byte, format Format) (*Result, error) {
	src := &source{name: name, data: data}
	base := filepath.Base(name)
	ext := filepath.Ext(base)
	var v json5.Value
	var err error
	switch {
	case base == "package.json":
		v, err = parseJSON(src)
		if err != nil {
			return nil, err
		}
		if v.Kind != json5.Object {
			return nil, src.errorf(0, "package.json is not an object")
		}
		m, ok := v.Get("prettier")
		if !ok {
			return nil, fmt.Errorf("%s: no \"prettier\" key", name)
		}
		v = m.Value
	case base == ".prettierrc": // JSON or YAML
		if t := bytes.TrimLeft(data, " \t\r\n\xef\xbb\xbf"); 0 < len(t) && t[0] != '{' && t[0] != '/' {
			return nil, fmt.Errorf("%s: %w: not JSON, and YAML is not supported", name, ErrUnsupported)
		}
		v, err = parseJSON(src)
	case ext == ".json" || ext == ".json5":
		v, err = parseJSON(src)
	case ext == ".js" || ext == ".mjs" || ext == ".cjs":
		v, err = parseModule(src)
	case base == "package.yaml" || ext == ".yaml" || ext == ".yml":
		return nil, fmt.Errorf("%s: %w: YAML is not supported", name, ErrUnsupported)
	case ext == ".toml":
		return nil, fmt.Errorf("%s: %w: TOML is not supported", name, ErrUnsupported)
	case ext == ".ts" || ext == ".mts" || ext == ".cts":
		return nil, fmt.Errorf("%s: %w: TypeScript is not supported", name, ErrUnsupported)
	default:
		return nil, fmt.Errorf("%s: %w: unknown file type", name, ErrUnsupported)
	}
	if err != nil {
		return nil, err
	}

	switch v.Kind {
	case json5.String:
		return nil, src.errorf(v.Start, "%w: it names the shared config %s, which is not supported", ErrUnsupported, v.Describe())
	case json5.Object:
	default:
		return nil, src.errorf(v.Start, "the config is %s, not an object", v.Describe())
	}
	c := &converter{src: src}
	root := c.config(v)
	slices.SortStableFunc(c.warnings, func(a, b Warning) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column))
	})
	return &Result{Data: write(root, format), Warnings: c.warnings}, nil
}

// source is the content of a config file.
type source struct {
	name     string
	data     []byte
	comments []json5.Comment // in source order
}

func (s *source) errorf(offset int, format string, a ...any) error {
	line, col := json5.Position(s.data, offset)
	return fmt.Errorf("%s:%d:%d: %w", s.name, line, col, fmt.Errorf(format, a...))
}

// parseJSON reads a JSON or JSON5 document.
func parseJSON(src *source) (json5.Value, error) {
	doc, err := json5.Parse(src.data)
	if err != nil {
		return json5.Value{}, fmt.Errorf("%s:%w", src.name, err)
	}
	src.comments = doc.Comments
	return doc.Value, nil
}

// parseModule reads a JavaScript config, as a CommonJS or ES module, and returns its exported value.
func parseModule(src *source) (json5.Value, error) {
	ast, err := js.Parse(parse.NewInputBytes(src.data), js.Options{})
	if err != nil {
		return json5.Value{}, fmt.Errorf("%s:%w", src.name, json5.ParseError(src.data, 0, err))
	}
	for _, c := range ast.Comments {
		src.comments = append(src.comments, json5.Comment{Start: c.Start, End: c.End, Text: string(c.Value)})
	}
	e := &json5.Evaluator{Source: src.data, Bindings: map[string]js.IExpr{}}
	addBindings := func(d *js.VarDecl) {
		for _, b := range d.List {
			if v, ok := b.Binding.(*js.Var); ok && b.Default != nil {
				e.Bindings[string(v.Data)] = b.Default
			}
		}
	}
	var exported js.IExpr
	for _, stmt := range ast.List {
		switch stmt := stmt.(type) {
		case *js.VarDecl:
			addBindings(stmt)
		case *js.ExportStmt:
			if d, ok := stmt.Decl.(*js.VarDecl); ok {
				addBindings(d)
			} else if stmt.Default {
				exported = stmt.Decl
			}
			for _, alias := range stmt.List {
				if string(alias.Binding) != "default" {
					continue
				}
				if stmt.Module != nil || alias.Name == nil {
					return json5.Value{}, src.errorf(stmt.Start, "%w: the config is exported from another module", ErrUnsupported)
				}
				exported = &js.Var{Loc: alias.Loc, Data: alias.Name}
			}
		case *js.ExprStmt:
			assign, ok := stmt.Value.(*js.BinaryExpr)
			if !ok || assign.Op != js.EqToken {
				continue
			}
			if isModuleExports(assign.X) {
				exported = assign.Y
			} else if dot, ok := assign.X.(*js.DotExpr); ok && (isModuleExports(dot.X) || isIdent(dot.X, "exports")) {
				return json5.Value{}, src.errorf(stmt.Start, "%w: set module.exports to an object instead of assigning its properties", ErrUnsupported)
			}
		}
	}
	if exported == nil {
		return json5.Value{}, src.errorf(0, "no module.exports = … or export default … found")
	}
	v, err := e.Eval(exported)
	if err != nil {
		return json5.Value{}, fmt.Errorf("%s:%w", src.name, err)
	}
	return v, nil
}

func isModuleExports(x js.IExpr) bool {
	dot, ok := x.(*js.DotExpr)
	if !ok || !isIdent(dot.X, "module") {
		return false
	}
	y, ok := dot.Y.(*js.LiteralExpr)
	return ok && string(y.Data) == "exports"
}

func isIdent(x js.IExpr, name string) bool {
	v, ok := x.(*js.Var)
	return ok && string(v.Data) == name
}
