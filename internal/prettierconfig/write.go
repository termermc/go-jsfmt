package prettierconfig

import (
	"bytes"
	"sort"
	"strings"

	"pkg.termer.net/jsfmt/internal/json5"
)

// nodeKind is the type of a node.
type nodeKind int

const (
	scalarNode nodeKind = iota
	objectNode
	arrayNode
)

// node is a value of the output document, with the comments of the Prettier config that go with it.
type node struct {
	kind     nodeKind
	key      string   // for a member of an object
	scalar   any      // for a scalarNode: a string, int or bool
	members  []*node  // for an objectNode
	items    []*node  // for an arrayNode
	leading  []string // comments on the lines before the node
	trailing []string // comments after the node on its line
	dangling []string // comments at the end of an object or array
}

// leading returns the comments right before offset: the comments between the code before offset and
// offset, without the ones on the line of that code, which trail it, unless that code opens an object or
// array.
func (c *converter) leading(offset int) []string {
	data, list := c.src.data, c.src.comments
	i := sort.Search(len(list), func(i int) bool { return offset < list[i].End }) - 1
	pos := offset
	var run []int // indexes into list, last first
	for ; 0 <= i; i-- {
		if !isBlank(data[list[i].End:pos]) {
			break
		}
		run = append(run, i)
		pos = list[i].Start
	}
	code := len(bytes.TrimRight(data[:pos], " \t\r\n")) - 1 // the code before the comments
	prevEnd := code + 1
	var texts []string
	trails := 0 <= code && data[code] != '{' && data[code] != '['
	for j := len(run) - 1; 0 <= j; j-- {
		cm := list[run[j]]
		if trails && !bytes.Contains(data[prevEnd:cm.Start], []byte("\n")) {
			prevEnd = cm.End
			continue
		}
		trails = false
		texts = append(texts, cm.Text)
	}
	return texts
}

// trailing returns the comments after offset on the same line, past an optional comma.
func (c *converter) trailing(offset int) []string {
	data, list := c.src.data, c.src.comments
	pos := offset
	comma := false
	skip := func() {
		for pos < len(data) && (data[pos] == ' ' || data[pos] == '\t' || data[pos] == ',' && !comma) {
			comma = comma || data[pos] == ','
			pos++
		}
	}
	skip()
	var texts []string
	i := sort.Search(len(list), func(i int) bool { return pos <= list[i].Start })
	for ; i < len(list) && list[i].Start == pos; i++ {
		texts = append(texts, list[i].Text)
		pos = list[i].End
		skip()
	}
	return texts
}

// dangling returns the comments at the end of an object or array value, before its closing bracket.
func (c *converter) dangling(v json5.Value) []string {
	if v.End <= v.Start {
		return nil
	}
	return c.leading(v.End - 1)
}

func isBlank(b []byte) bool {
	return len(bytes.TrimLeft(b, " \t\r\n")) == 0
}

// write writes the document of a root node.
func write(root *node, format Format) []byte {
	w := &writer{json5: format == JSON5}
	w.value(root, 0)
	w.b.WriteByte('\n')
	return w.b.Bytes()
}

type writer struct {
	b     bytes.Buffer
	json5 bool
}

func (w *writer) indent(depth int) {
	w.b.WriteString(strings.Repeat("  ", depth))
}

// value writes a value, from the current position.
func (w *writer) value(n *node, depth int) {
	open, close, children := "{", "}", n.members
	switch n.kind {
	case scalarNode:
		w.b.WriteString(jsonString(n.scalar))
		return
	case arrayNode:
		open, close, children = "[", "]", n.items
	}
	if len(children) == 0 && (!w.json5 || len(n.dangling) == 0) {
		w.b.WriteString(open + close)
		return
	}
	w.b.WriteString(open + "\n")
	for i, child := range children {
		w.child(child, depth+1, n.kind == objectNode, i == len(children)-1)
	}
	if w.json5 {
		for _, text := range n.dangling {
			w.comment(text, depth+1)
		}
	}
	w.indent(depth)
	w.b.WriteString(close)
}

// child writes a member of an object or an item of an array on its own lines.
func (w *writer) child(n *node, depth int, member, last bool) {
	if w.json5 {
		for _, text := range n.leading {
			w.comment(text, depth)
		}
	}
	w.indent(depth)
	if member {
		if w.json5 && isIdentifier(n.key) {
			w.b.WriteString(n.key)
		} else {
			w.b.WriteString(jsonString(n.key))
		}
		w.b.WriteString(": ")
	}
	w.value(n, depth)
	if w.json5 || !last {
		w.b.WriteByte(',')
	}
	if w.json5 && 0 < len(n.trailing) {
		w.b.WriteString(" " + strings.Join(n.trailing, " "))
	}
	w.b.WriteByte('\n')
}

// comment writes a comment on its own lines. The lines of a block comment whose lines all start with *,
// such as a JSDoc comment, are indented to line up the stars.
func (w *writer) comment(text string, depth int) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	stars := 1 < len(lines)
	for _, line := range lines[1:] {
		stars = stars && strings.HasPrefix(strings.TrimSpace(line), "*")
	}
	for i, line := range lines {
		if i == 0 || stars {
			w.indent(depth)
		}
		if 0 < i && stars {
			line = " " + strings.TrimSpace(line)
		}
		w.b.WriteString(line + "\n")
	}
}

// isIdentifier reports whether a key can be written without quotes in JSON5.
func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if !(r == '$' || r == '_' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || 0 < i && '0' <= r && r <= '9') {
			return false
		}
	}
	return true
}
