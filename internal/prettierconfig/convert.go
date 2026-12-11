package prettierconfig

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"pkg.termer.net/jsfmt/internal/json5"
)

// optionType is the type of a jsfmt option's value.
type optionType int

const (
	typeInt  optionType = iota // a non-negative integer
	typeBool                   // a boolean
	typeEnum                   // one of a list of strings
)

// option is a jsfmt.json option and the Prettier option it comes from.
type option struct {
	name     string // the jsfmt name
	prettier string // the Prettier name
	typ      optionType
	values   []string // for typeEnum, the Prettier values

	// convert, if set, turns the valid Prettier value into the jsfmt value.
	convert func(json5.Value) any
}

// options are the jsfmt.json options, in the order of jsfmt.schema.json.
var options = []option{
	{name: "printWidth", typ: typeInt},
	{name: "tabWidth", typ: typeInt},
	{name: "useTabs", typ: typeBool},
	{name: "endOfLine", typ: typeEnum, values: []string{"lf", "crlf", "cr", "auto"}},
	{name: "singleQuote", typ: typeBool},
	{name: "bracketSpacing", typ: typeBool},
	{name: "objectWrap", typ: typeEnum, values: []string{"preserve", "collapse"}},
	{name: "semi", typ: typeBool},
	{name: "arrowParens", typ: typeEnum, values: []string{"always", "avoid"}},
	{name: "trailingComma", typ: typeEnum, values: []string{"all", "es5", "none"}},
	{name: "quoteProps", typ: typeEnum, values: []string{"as-needed", "consistent", "preserve"}},
	{name: "ternaryStyle", prettier: "experimentalTernaries", typ: typeBool, convert: func(v json5.Value) any {
		if v.Bool {
			return "curious"
		}
		return "indented"
	}},
	{name: "operatorPosition", prettier: "experimentalOperatorPosition", typ: typeEnum, values: []string{"end", "start"}},
	{name: "requirePragma", typ: typeBool},
	{name: "insertPragma", typ: typeBool},
	{name: "checkIgnorePragma", typ: typeBool},
}

func init() {
	for i := range options {
		if options[i].prettier == "" {
			options[i].prettier = options[i].name
		}
	}
}

// dropped are the Prettier options that have no jsfmt counterpart, and why.
var dropped = map[string]string{
	"$schema":                    "",
	"jsxSingleQuote":             "jsfmt does not format JSX",
	"bracketSameLine":            "jsfmt does not format JSX or HTML",
	"jsxBracketSameLine":         "jsfmt does not format JSX",
	"singleAttributePerLine":     "jsfmt does not format JSX, HTML or Vue",
	"vueIndentScriptAndStyle":    "jsfmt does not format Vue",
	"htmlWhitespaceSensitivity":  "jsfmt does not format HTML",
	"proseWrap":                  "jsfmt does not format Markdown",
	"embeddedLanguageFormatting": "jsfmt does not format code embedded in template literals",
	"parser":                     "jsfmt formats only JavaScript, chosen by file extension",
	"filepath":                   "jsfmt chooses the language by file extension",
	"plugins":                    "jsfmt has no plugins",
	"pluginSearchDirs":           "jsfmt has no plugins",
	"rangeStart":                 "it is a command-line flag in jsfmt",
	"rangeEnd":                   "it is a command-line flag in jsfmt",
	"cursorOffset":               "it is a command-line flag in jsfmt",
}

// jsParsers are the Prettier parsers for JavaScript, which jsfmt formats.
var jsParsers = []string{"babel", "babel-flow", "flow", "acorn", "espree", "meriyah"}

// jsExtensions are the file extensions jsfmt formats.
var jsExtensions = []string{"js", "mjs", "cjs"}

// converter converts a Prettier config and collects warnings.
type converter struct {
	src      *source
	warnings []Warning
}

func (c *converter) warn(offset int, format string, a ...any) {
	line, col := json5.Position(c.src.data, offset)
	c.warnings = append(c.warnings, Warning{File: c.src.name, Line: line, Column: col, Message: fmt.Sprintf(format, a...)})
}

// config converts the top-level object of a Prettier config.
func (c *converter) config(v json5.Value) *node {
	root := &node{kind: objectNode, dangling: c.dangling(v)}
	root.members = append(root.members, &node{key: "$schema", scalar: SchemaUrl})
	for _, m := range v.Object {
		if m.Key == "overrides" {
			if n := c.overrides(m); n != nil {
				root.members = append(root.members, n)
			}
			continue
		}
		if n := c.option(m, ""); n != nil {
			root.members = append(root.members, n)
		}
	}
	return root
}

// options converts the options of an override. Path is the prefix for the names in warnings.
func (c *converter) options(v json5.Value, path string) []*node {
	var list []*node
	for _, m := range v.Object {
		if n := c.option(m, path); n != nil {
			list = append(list, n)
		}
	}
	return list
}

// option converts an option, or returns nil if it is left out.
func (c *converter) option(m json5.Member, path string) *node {
	i := slices.IndexFunc(options, func(o option) bool { return o.prettier == m.Key })
	if i < 0 {
		if why, ok := dropped[m.Key]; !ok {
			c.warn(m.Start, "%s%s: unknown option, left out", path, m.Key)
		} else if why != "" {
			c.warn(m.Start, "%s%s: left out, %s", path, m.Key, why)
		}
		return nil
	}
	if m.Value.Kind == json5.Undefined {
		return nil
	}
	opt := options[i]
	val, ok := c.value(opt, m, path)
	if !ok {
		return nil
	}
	return c.member(m, &node{key: opt.name, scalar: val})
}

// member adds the comments of a member of the Prettier config to the node it becomes.
func (c *converter) member(m json5.Member, n *node) *node {
	n.leading = c.leading(m.Start)
	n.trailing = c.trailing(m.Value.End)
	return n
}

// value checks the value of an option and returns its jsfmt value.
func (c *converter) value(opt option, m json5.Member, path string) (any, bool) {
	v := m.Value
	var val any
	var want string
	switch opt.typ {
	case typeInt:
		if v.Kind == json5.Number && 0 <= v.Number && v.Number <= math.MaxInt32 && v.Number == math.Trunc(v.Number) {
			val = int(v.Number)
		}
		want = "a non-negative integer"
	case typeBool:
		if v.Kind == json5.Bool {
			val = v.Bool
		}
		want = "true or false"
	case typeEnum:
		if v.Kind == json5.String && slices.Contains(opt.values, v.String) {
			val = v.String
		}
		quoted := make([]string, len(opt.values))
		for i, s := range opt.values {
			quoted[i] = strconv.Quote(s)
		}
		want = "one of " + strings.Join(quoted, ", ")
	}
	if val == nil {
		c.warn(v.Start, "%s%s: %s is not %s, left out", path, m.Key, v.Describe(), want)
		return nil, false
	}
	if opt.convert != nil {
		val = opt.convert(v)
	}
	if opt.name != opt.prettier {
		c.warn(m.Start, "%s%s: written as %s: %s", path, m.Key, opt.name, jsonString(val))
	}
	return val, true
}

// overrides converts the overrides, or returns nil if none is left.
func (c *converter) overrides(m json5.Member) *node {
	if m.Value.Kind != json5.Array {
		c.warn(m.Value.Start, "overrides: %s is not an array, left out", m.Value.Describe())
		return nil
	}
	list := &node{key: "overrides", kind: arrayNode, dangling: c.dangling(m.Value)}
	for i, item := range m.Value.List {
		path := fmt.Sprintf("overrides[%d]", i)
		if item.Kind != json5.Object {
			c.warn(item.Start, "%s: %s is not an object, left out", path, item.Describe())
			continue
		}
		if o := c.override(item, path); o != nil {
			o.leading = c.leading(item.Start)
			o.trailing = c.trailing(item.End)
			list.items = append(list.items, o)
		}
	}
	if len(list.items) == 0 {
		return nil
	}
	return c.member(m, list)
}

// override converts an override, or returns nil if it is left out.
func (c *converter) override(v json5.Value, path string) *node {
	for _, m := range v.Object {
		if m.Key != "files" && m.Key != "excludeFiles" && m.Key != "options" {
			c.warn(m.Start, "%s.%s: unknown key, left out", path, m.Key)
		}
	}
	filesMember, ok := v.Get("files")
	if !ok {
		c.warn(v.Start, "%s: no files, left out", path)
		return nil
	}
	include, ok := c.patterns(filesMember, path)
	if !ok {
		return nil
	}
	var files, excludeFiles []string
	excludeMember, hasExclude := v.Get("excludeFiles")
	if hasExclude {
		list, ok := c.patterns(excludeMember, path)
		if !ok {
			return nil
		}
		for _, p := range list {
			if isNegated(p.s) {
				c.warn(p.offset, "%s.excludeFiles: %q: EditorConfig patterns cannot be negated; check it", path, p.s)
			}
			excludeFiles = append(excludeFiles, p.s)
		}
	}

	// Prettier matches files with micromatch, where a pattern starting with ! excludes what it matches.
	for _, p := range include {
		if isNegated(p.s) {
			excludeFiles = append(excludeFiles, p.s[1:])
		} else {
			files = append(files, p.s)
		}
	}
	if len(files) == 0 {
		files = []string{"*"} // only negated patterns: every file except those
	}

	optsMember, ok := v.Get("options")
	if !ok || optsMember.Value.Kind != json5.Object {
		c.warn(v.Start, "%s: no options object, left out", path)
		return nil
	}
	opts := optsMember.Value
	if parser, ok := opts.Get("parser"); ok && parser.Value.Kind == json5.String && !slices.Contains(jsParsers, parser.Value.String) {
		c.warn(v.Start, "%s: left out, it is for files Prettier parses with %q", path, parser.Value.String)
		return nil
	}
	if !slices.ContainsFunc(files, mayMatchJS) {
		c.warn(v.Start, "%s: left out, it is only for files jsfmt does not format: %s", path, strings.Join(files, ", "))
		return nil
	}
	set := c.options(opts, path+".options.")
	if len(set) == 0 {
		c.warn(v.Start, "%s: left out, none of its options apply to jsfmt", path)
		return nil
	}

	o := &node{kind: objectNode, dangling: c.dangling(v)}
	o.members = append(o.members, c.member(filesMember, patternsNode("files", files, filesMember.Value.Kind == json5.Array)))
	if 0 < len(excludeFiles) {
		n := patternsNode("excludeFiles", excludeFiles, hasExclude && excludeMember.Value.Kind == json5.Array)
		if hasExclude {
			n = c.member(excludeMember, n)
		}
		o.members = append(o.members, n)
	}
	optsNode := &node{key: "options", kind: objectNode, members: set, dangling: c.dangling(opts)}
	o.members = append(o.members, c.member(optsMember, optsNode))
	return o
}

// patternsNode returns the node of a pattern, or of a list of patterns if there is more than one or asList.
func patternsNode(key string, list []string, asList bool) *node {
	if len(list) == 1 && !asList {
		return &node{key: key, scalar: list[0]}
	}
	n := &node{key: key, kind: arrayNode}
	for _, s := range list {
		n.items = append(n.items, &node{scalar: s})
	}
	return n
}

// pattern is a glob from an override.
type pattern struct {
	s      string
	offset int
}

// patterns reads the files or excludeFiles of an override: a string or a list of strings.
func (c *converter) patterns(m json5.Member, path string) ([]pattern, bool) {
	var items []json5.Value
	switch m.Value.Kind {
	case json5.String:
		items = []json5.Value{m.Value}
	case json5.Array:
		items = m.Value.List
	}
	if len(items) == 0 {
		c.warn(m.Value.Start, "%s.%s: %s is not a pattern or a list of patterns, override left out", path, m.Key, m.Value.Describe())
		return nil, false
	}
	var list []pattern
	for _, item := range items {
		if item.Kind != json5.String || item.String == "" {
			c.warn(item.Start, "%s.%s: %s is not a pattern, override left out", path, m.Key, item.Describe())
			return nil, false
		}
		s := item.String
		neg := isNegated(s)
		if neg {
			s = s[1:]
		}
		// micromatch ignores a leading ./, which an EditorConfig pattern would match literally.
		for strings.HasPrefix(s, "./") {
			s = s[2:]
		}
		if neg {
			s = "!" + s
		}
		if hasExtglob(s) {
			c.warn(item.Start, "%s.%s: %q: EditorConfig patterns have no extglobs or POSIX character classes; check it", path, m.Key, s)
		}
		list = append(list, pattern{s: s, offset: item.Start})
	}
	return list, true
}

// isNegated reports whether a micromatch pattern is negated: it starts with !, but not with the extglob !(…).
func isNegated(s string) bool {
	return strings.HasPrefix(s, "!") && !strings.HasPrefix(s, "!(")
}

// hasExtglob reports whether a micromatch pattern uses an extglob, such as !(a|b), or a POSIX character class,
// such as [[:alpha:]], which EditorConfig patterns treat as literal characters.
func hasExtglob(s string) bool {
	for i := 1; i < len(s); i++ {
		if s[i] == '(' && strings.IndexByte("!?*+@", s[i-1]) >= 0 {
			return true
		}
	}
	return strings.Contains(s, "[[:")
}

// mayMatchJS reports whether a pattern may match a file jsfmt formats: a pattern without a fixed extension
// that is not a JS one.
func mayMatchJS(p string) bool {
	base := path.Base(p)
	dot := strings.LastIndexByte(base, '.')
	if dot < 0 {
		return true
	}
	ext := base[dot+1:]
	if alts, ok := strings.CutPrefix(ext, "{"); ok && strings.HasSuffix(alts, "}") {
		for alt := range strings.SplitSeq(strings.TrimSuffix(alts, "}"), ",") {
			if !isFixed(alt) || slices.Contains(jsExtensions, alt) {
				return true
			}
		}
		return false
	}
	return !isFixed(ext) || slices.Contains(jsExtensions, ext)
}

// isFixed reports whether a part of a pattern matches only itself.
func isFixed(s string) bool {
	return s != "" && !strings.ContainsAny(s, "*?[]{}()!\\")
}

// jsonString returns the JSON for a string, int or bool, without escaping HTML characters.
func jsonString(v any) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	return strings.TrimSuffix(b.String(), "\n")
}
