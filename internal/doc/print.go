package doc

import (
	"strings"
	"unicode"
)

// Options configure Print.
type Options struct {
	Width    int    // line width to fit within
	TabWidth int    // width of an indentation level, and of a tab
	UseTabs  bool   // indent with tabs
	Newline  string // line ending to write
}

type mode int

const (
	modeBreak mode = iota
	modeFlat
)

type command struct {
	ind  *indentation
	mode mode
	doc  Doc
}

// Print prints d.
func Print(d Doc, opts Options) string {
	if opts.Newline == "" {
		opts.Newline = "\n"
	}
	p := printer{opts: opts, groupModes: map[GroupID]mode{}}
	return p.print(d)
}

// cursorMark stands for a Cursor in the output until PrintCursor removes it. Texts must not
// contain it.
const cursorMark = '\x00'

// PrintCursor prints d, and returns where the text between its first two Cursor documents
// starts and ends in the output. ok is false if d has fewer than two.
func PrintCursor(d Doc, opts Options) (out string, start, end int, ok bool) {
	if opts.Newline == "" {
		opts.Newline = "\n"
	}
	p := printer{opts: opts, groupModes: map[GroupID]mode{}, cursors: true}
	s := p.print(d)
	start = strings.IndexByte(s, cursorMark)
	if start >= 0 {
		end = strings.IndexByte(s[start+1:], cursorMark)
		if end >= 0 {
			end += start
			ok = true
		}
	}
	return strings.ReplaceAll(s, string(cursorMark), ""), start, end, ok
}

type printer struct {
	opts       Options
	groupModes map[GroupID]mode
	out        []byte
	settled    int // output before this offset is not trimmed
	cursors    bool
}

func (p *printer) print(d Doc) string {
	propagateBreaks(d)
	width := p.opts.Width
	pos := 0
	root := &indentation{}
	root.root = root
	cmds := []command{{ind: root, mode: modeBreak, doc: d}}
	shouldRemeasure := false
	var lineSuffixes []command

	for len(cmds) > 0 {
		c := cmds[len(cmds)-1]
		cmds = cmds[:len(cmds)-1]
		switch d := c.doc.(type) {
		case nil:
		case Text:
			s := string(d)
			if p.opts.Newline != "\n" {
				s = strings.ReplaceAll(s, "\n", p.opts.Newline)
			}
			p.out = append(p.out, s...)
			if len(cmds) > 0 {
				pos += StringWidth(s)
			}
		case Concat:
			for i := len(d) - 1; i >= 0; i-- {
				cmds = append(cmds, command{c.ind, c.mode, d[i]})
			}
		case Indent:
			cmds = append(cmds, command{c.ind.indent(p.opts), c.mode, d.Contents})
		case Align:
			cmds = append(cmds, command{c.ind.align(d, p.opts), c.mode, d.Contents})
		case Trim:
			pos -= p.trim()
		case *Group:
			next := p.printGroup(d, c, cmds, width-pos, len(lineSuffixes) > 0, &shouldRemeasure)
			cmds = append(cmds, next)
			if d.ID != 0 {
				p.groupModes[d.ID] = next.mode
			}
		case *Fill:
			cmds = p.printFill(d, c, cmds, width-pos, len(lineSuffixes) > 0)
		case IfBreak, IndentIfBreak:
			var groupID GroupID
			var breakContents, flatContents Doc
			switch d := d.(type) {
			case IfBreak:
				groupID, breakContents, flatContents = d.GroupID, d.Break, d.Flat
			case IndentIfBreak:
				groupID, breakContents, flatContents = d.GroupID, Indent{d.Contents}, d.Contents
				if d.Negate {
					breakContents, flatContents = d.Contents, Indent{d.Contents}
				}
			}
			groupMode, ok := c.mode, true
			if groupID != 0 {
				groupMode, ok = p.groupModes[groupID]
			}
			if ok && groupMode == modeBreak && breakContents != nil {
				cmds = append(cmds, command{c.ind, c.mode, breakContents})
			}
			if ok && groupMode == modeFlat && flatContents != nil {
				cmds = append(cmds, command{c.ind, c.mode, flatContents})
			}
		case LineSuffix:
			lineSuffixes = append(lineSuffixes, command{c.ind, c.mode, d.Contents})
		case LineSuffixBoundary:
			if len(lineSuffixes) > 0 {
				cmds = append(cmds, command{c.ind, c.mode, HardLineWithoutBreakParent})
			}
		case Line:
			if c.mode == modeFlat {
				if !d.Hard {
					if !d.Soft {
						p.out = append(p.out, ' ')
						pos++
					}
					break
				}
				shouldRemeasure = true
			}
			if len(lineSuffixes) > 0 {
				cmds = append(cmds, c)
				for i := len(lineSuffixes) - 1; i >= 0; i-- {
					cmds = append(cmds, lineSuffixes[i])
				}
				lineSuffixes = lineSuffixes[:0]
				break
			}
			if d.Literal {
				p.out = append(p.out, p.opts.Newline...)
				p.settled = len(p.out)
				pos = 0
				if c.ind.root != nil {
					p.out = append(p.out, c.ind.root.value...)
					pos = c.ind.root.length
				}
			} else {
				p.trim()
				p.out = append(p.out, p.opts.Newline...)
				p.out = append(p.out, c.ind.value...)
				pos = c.ind.length
			}
		case Label:
			cmds = append(cmds, command{c.ind, c.mode, d.Contents})
		case BreakParent:
		case Cursor:
			if p.cursors {
				p.out = append(p.out, cursorMark)
			}
		default:
			panic("doc: unknown document type")
		}
		if len(cmds) == 0 && len(lineSuffixes) > 0 {
			for i := len(lineSuffixes) - 1; i >= 0; i-- {
				cmds = append(cmds, lineSuffixes[i])
			}
			lineSuffixes = lineSuffixes[:0]
		}
	}
	return string(p.out)
}

func (p *printer) printGroup(g *Group, c command, rest []command, remaining int, hasLineSuffix bool, shouldRemeasure *bool) command {
	if c.mode == modeFlat && !*shouldRemeasure {
		m := modeFlat
		if g.Break {
			m = modeBreak
		}
		return command{c.ind, m, g.Contents}
	}
	*shouldRemeasure = false
	flat := command{c.ind, modeFlat, g.Contents}
	if !g.Break && p.fits(flat, rest, remaining, hasLineSuffix, false) {
		return flat
	}
	if g.ExpandedStates == nil {
		return command{c.ind, modeBreak, g.Contents}
	}
	if !g.Break {
		for _, state := range g.ExpandedStates[1 : len(g.ExpandedStates)-1] {
			flat := command{c.ind, modeFlat, state}
			if p.fits(flat, rest, remaining, hasLineSuffix, false) {
				return flat
			}
		}
	}
	return command{c.ind, modeBreak, g.ExpandedStates[len(g.ExpandedStates)-1]}
}

func (p *printer) printFill(f *Fill, c command, cmds []command, remaining int, hasLineSuffix bool) []command {
	parts := f.Parts
	if len(parts) == 0 {
		return cmds
	}
	content := parts[0]
	contentFlat := command{c.ind, modeFlat, content}
	contentBreak := command{c.ind, modeBreak, content}
	contentFits := p.fits(contentFlat, nil, remaining, hasLineSuffix, true)
	if len(parts) == 1 {
		if contentFits {
			return append(cmds, contentFlat)
		}
		return append(cmds, contentBreak)
	}
	whitespace := parts[1]
	whitespaceFlat := command{c.ind, modeFlat, whitespace}
	whitespaceBreak := command{c.ind, modeBreak, whitespace}
	if len(parts) == 2 {
		if contentFits {
			return append(cmds, whitespaceFlat, contentFlat)
		}
		return append(cmds, whitespaceBreak, contentBreak)
	}
	cmds = append(cmds, command{c.ind, c.mode, &Fill{Parts: parts[2:]}})
	firstAndSecond := command{c.ind, modeFlat, Concat{content, whitespace, parts[2]}}
	switch {
	case p.fits(firstAndSecond, nil, remaining, hasLineSuffix, true):
		return append(cmds, whitespaceFlat, contentFlat)
	case contentFits:
		return append(cmds, whitespaceBreak, contentFlat)
	}
	return append(cmds, whitespaceBreak, contentBreak)
}

// fits reports whether next, followed by the rest of the commands up to the next line break,
// fits in the remaining width.
func (p *printer) fits(next command, rest []command, remaining int, hasLineSuffix, mustBeFlat bool) bool {
	if remaining >= noLimit {
		return true
	}
	restIndex := len(rest)
	hasPendingSpace := false
	cmds := []command{next}
	var out []byte // the text of the line so far, for Trim
	for remaining >= 0 {
		if len(cmds) == 0 {
			if restIndex == 0 {
				return true
			}
			restIndex--
			cmds = append(cmds, rest[restIndex])
			continue
		}
		c := cmds[len(cmds)-1]
		cmds = cmds[:len(cmds)-1]
		switch d := c.doc.(type) {
		case nil:
		case Text:
			if d != "" {
				if hasPendingSpace {
					out = append(out, ' ')
					remaining--
					hasPendingSpace = false
				}
				out = append(out, d...)
				remaining -= StringWidth(string(d))
			}
		case Concat:
			for i := len(d) - 1; i >= 0; i-- {
				cmds = append(cmds, command{c.ind, c.mode, d[i]})
			}
		case *Fill:
			for i := len(d.Parts) - 1; i >= 0; i-- {
				cmds = append(cmds, command{c.ind, c.mode, d.Parts[i]})
			}
		case Indent:
			cmds = append(cmds, command{c.ind, c.mode, d.Contents})
		case Align:
			cmds = append(cmds, command{c.ind, c.mode, d.Contents})
		case IndentIfBreak:
			cmds = append(cmds, command{c.ind, c.mode, d.Contents})
		case Label:
			cmds = append(cmds, command{c.ind, c.mode, d.Contents})
		case Trim:
			n := len(out)
			for n > 0 && (out[n-1] == ' ' || out[n-1] == '\t') {
				n--
			}
			remaining += len(out) - n
			out = out[:n]
		case *Group:
			if mustBeFlat && d.Break {
				return false
			}
			m := c.mode
			if d.Break {
				m = modeBreak
			}
			contents := d.Contents
			if d.ExpandedStates != nil && m == modeBreak {
				contents = d.ExpandedStates[len(d.ExpandedStates)-1]
			}
			cmds = append(cmds, command{c.ind, m, contents})
		case IfBreak:
			m := c.mode
			if d.GroupID != 0 {
				var ok bool
				if m, ok = p.groupModes[d.GroupID]; !ok {
					m = modeFlat
				}
			}
			contents := d.Flat
			if m == modeBreak {
				contents = d.Break
			}
			if contents != nil {
				cmds = append(cmds, command{c.ind, c.mode, contents})
			}
		case Line:
			if c.mode == modeBreak || d.Hard {
				return true
			}
			if !d.Soft {
				hasPendingSpace = true
			}
		case LineSuffix:
			hasLineSuffix = true
		case LineSuffixBoundary:
			if hasLineSuffix {
				return false
			}
		}
	}
	return false
}

// trim removes spaces and tabs at the end of the output written since the last trim or literal
// line, and returns how many it removed.
func (p *printer) trim() int {
	n := len(p.out)
	for n > p.settled && (p.out[n-1] == ' ' || p.out[n-1] == '\t') {
		n--
	}
	removed := len(p.out) - n
	p.out = p.out[:n]
	p.settled = n
	return removed
}

// noLimit is a width at or above which everything fits.
const noLimit = 1<<31 - 1

// propagateBreaks marks the groups that contain a BreakParent, directly or in a broken nested
// group, as broken. Groups with ExpandedStates are not marked.
func propagateBreaks(d Doc) {
	visited := map[*Group]bool{}
	var stack []*Group
	breakParent := func() {
		if n := len(stack); n > 0 {
			if g := stack[n-1]; g.ExpandedStates == nil && !g.Break {
				g.Break = true
			}
		}
	}
	var walk func(Doc)
	walk = func(d Doc) {
		switch d := d.(type) {
		case Concat:
			for _, c := range d {
				walk(c)
			}
		case *Fill:
			for _, c := range d.Parts {
				walk(c)
			}
		case IfBreak:
			walk(d.Break)
			walk(d.Flat)
		case *Group:
			stack = append(stack, d)
			if !visited[d] {
				visited[d] = true
				if d.ExpandedStates != nil {
					for _, s := range d.ExpandedStates {
						walk(s)
					}
				} else {
					walk(d.Contents)
				}
			}
			stack = stack[:len(stack)-1]
			if d.Break {
				breakParent()
			}
		case Indent:
			walk(d.Contents)
		case Align:
			walk(d.Contents)
		case IndentIfBreak:
			walk(d.Contents)
		case Label:
			walk(d.Contents)
		case LineSuffix:
			walk(d.Contents)
		case BreakParent:
			breakParent()
		}
	}
	walk(d)
}

// indentation is the indentation of a line, built from a queue of indent and align commands.
type indentation struct {
	value  string
	length int
	queue  []indentPart
	root   *indentation
}

type indentPart struct {
	kind   AlignKind // AlignWidth or AlignString; indent is kind -1
	width  int
	string string
}

const indentLevel AlignKind = -1

func (ind *indentation) indent(opts Options) *indentation {
	return ind.with(append(ind.queue[:len(ind.queue):len(ind.queue)], indentPart{kind: indentLevel}), opts)
}

func (ind *indentation) align(a Align, opts Options) *indentation {
	switch a.Kind {
	case AlignRoot:
		res := *ind
		res.root = ind
		return &res
	case AlignToRoot:
		return ind.root
	case AlignDedent:
		if len(ind.queue) == 0 {
			return ind.with(nil, opts)
		}
		return ind.with(ind.queue[:len(ind.queue)-1:len(ind.queue)-1], opts)
	case AlignWidth:
		if a.Width == 0 {
			return ind
		}
		return ind.with(append(ind.queue[:len(ind.queue):len(ind.queue)], indentPart{kind: AlignWidth, width: a.Width}), opts)
	case AlignString:
		return ind.with(append(ind.queue[:len(ind.queue):len(ind.queue)], indentPart{kind: AlignString, string: a.String}), opts)
	}
	return ind
}

func (ind *indentation) with(queue []indentPart, opts Options) *indentation {
	var value strings.Builder
	length := 0
	lastTabs, lastSpaces := 0, 0
	addTabs := func(n int) {
		value.WriteString(strings.Repeat("\t", n))
		length += opts.TabWidth * n
	}
	addSpaces := func(n int) {
		value.WriteString(strings.Repeat(" ", n))
		length += n
	}
	flushSpaces := func() {
		if lastSpaces > 0 {
			addSpaces(lastSpaces)
		}
		lastTabs, lastSpaces = 0, 0
	}
	flush := func() {
		if opts.UseTabs {
			if lastTabs > 0 {
				addTabs(lastTabs)
			}
			lastTabs, lastSpaces = 0, 0
		} else {
			flushSpaces()
		}
	}
	for _, part := range queue {
		switch part.kind {
		case indentLevel:
			flush()
			if opts.UseTabs {
				addTabs(1)
			} else {
				addSpaces(opts.TabWidth)
			}
		case AlignString:
			flush()
			value.WriteString(part.string)
			length += len(part.string)
		case AlignWidth:
			lastTabs++
			lastSpaces += part.width
		}
	}
	flushSpaces()
	return &indentation{value: value.String(), length: length, queue: queue, root: ind.root}
}

// StringWidth returns the width of s in columns, as Prettier counts it: wide East Asian
// characters and emoji count as 2, combining marks and control characters as 0.
func StringWidth(s string) int {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			ascii = false
			break
		}
	}
	if ascii {
		return len(s)
	}
	width := 0
	for _, r := range s {
		switch {
		case r <= 0x1f || 0x7f <= r && r <= 0x9f:
		case unicode.In(r, unicode.Mn, unicode.Me):
		case r == 0x200d || 0xfe00 <= r && r <= 0xfe0f: // zero width joiner, variation selectors
		case isWide(r):
			width += 2
		default:
			width++
		}
	}
	return width
}

// isWide reports whether r is a wide or fullwidth East Asian character or an emoji.
func isWide(r rune) bool {
	for _, w := range wideRanges {
		if r < w[0] {
			return false
		}
		if r <= w[1] {
			return true
		}
	}
	return false
}

// wideRanges are the main ranges of East Asian Wide and Fullwidth characters and emoji, sorted.
var wideRanges = [][2]rune{
	{0x1100, 0x115f}, {0x231a, 0x231b}, {0x2329, 0x232a}, {0x23e9, 0x23ec}, {0x23f0, 0x23f0},
	{0x23f3, 0x23f3}, {0x25fd, 0x25fe}, {0x2614, 0x2615}, {0x2648, 0x2653}, {0x267f, 0x267f},
	{0x2693, 0x2693}, {0x26a1, 0x26a1}, {0x26aa, 0x26ab}, {0x26bd, 0x26be}, {0x26c4, 0x26c5},
	{0x26ce, 0x26ce}, {0x26d4, 0x26d4}, {0x26ea, 0x26ea}, {0x26f2, 0x26f3}, {0x26f5, 0x26f5},
	{0x26fa, 0x26fa}, {0x26fd, 0x26fd}, {0x2705, 0x2705}, {0x270a, 0x270b}, {0x2728, 0x2728},
	{0x274c, 0x274c}, {0x274e, 0x274e}, {0x2753, 0x2755}, {0x2757, 0x2757}, {0x2795, 0x2797},
	{0x27b0, 0x27b0}, {0x27bf, 0x27bf}, {0x2b1b, 0x2b1c}, {0x2b50, 0x2b50}, {0x2b55, 0x2b55},
	{0x2e80, 0x303e}, {0x3041, 0x33ff}, {0x3400, 0x4dbf}, {0x4e00, 0x9fff}, {0xa000, 0xa4cf},
	{0xa960, 0xa97f}, {0xac00, 0xd7a3}, {0xf900, 0xfaff}, {0xfe10, 0xfe19}, {0xfe30, 0xfe6f},
	{0xff00, 0xff60}, {0xffe0, 0xffe6}, {0x16fe0, 0x16fe4}, {0x17000, 0x18cff}, {0x1b000, 0x1b2ff},
	{0x1f004, 0x1f004}, {0x1f0cf, 0x1f0cf}, {0x1f18e, 0x1f18e}, {0x1f191, 0x1f19a}, {0x1f200, 0x1f251},
	{0x1f300, 0x1f64f}, {0x1f680, 0x1f6ff}, {0x1f7e0, 0x1f7eb}, {0x1f90c, 0x1f9ff}, {0x1fa70, 0x1faff},
	{0x20000, 0x2fffd}, {0x30000, 0x3fffd},
}
