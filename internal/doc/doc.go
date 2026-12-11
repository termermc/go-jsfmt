// Package doc is a layout engine: a document describes text with the places where it may break
// into lines, and Print fits it to a line width.
//
// It is a port of the document printer of Prettier 3.10 (src/document in
// github.com/prettier/prettier, MIT license), which follows Philip Wadler's "A prettier printer".
// The behavior should match Prettier's, so that formatting can be compared with it.
package doc

// Doc is a document. It is one of: Text, Concat, *Group, *Fill, Indent, Align, IfBreak,
// IndentIfBreak, LineSuffix, LineSuffixBoundary, BreakParent, Trim, Cursor, Line or Label.
type Doc interface {
	isDoc()
}

// Text is literal text. It must not contain line breaks except in template literals and
// comments, where the printer writes them as they are.
type Text string

// Concat is a sequence of documents.
type Concat []Doc

// Group is a document that is printed on one line if it fits, and broken otherwise: its Lines
// print as line breaks, except those in nested groups that fit.
type Group struct {
	Contents Doc
	Break    bool // always break; set by Print for groups that contain a hard line break
	ID       GroupID

	// ExpandedStates, if set, are alternative layouts, from the most flat to the most expanded.
	// The first that fits flat is printed; if none does, the last is printed broken.
	// Contents is the first state.
	ExpandedStates []Doc
}

// GroupID identifies a group, so that IfBreak and IndentIfBreak can depend on whether it broke.
// The zero GroupID is no group.
type GroupID int

// Fill fills lines with as many parts as fit. Parts alternate between content and separators,
// which contain the line breaks: [content, separator, content, ...].
type Fill struct {
	Parts []Doc
}

// Indent indents the lines in Contents by one level.
type Indent struct {
	Contents Doc
}

// Align changes the indentation of the lines in Contents by a number of spaces, or by a string.
type Align struct {
	Kind     AlignKind
	Width    int    // for AlignWidth
	String   string // for AlignString
	Contents Doc
}

// AlignKind is the kind of an Align.
type AlignKind int

const (
	AlignWidth  AlignKind = iota // add Width spaces
	AlignString                  // add String
	AlignDedent                  // remove the innermost indentation or alignment
	AlignToRoot                  // return to the indentation marked as the root, or none
	AlignRoot                    // mark the current indentation as the root
)

// IfBreak prints Break if the enclosing group, or the group GroupID, is broken, and Flat if not.
// If GroupID is set and that group has not been printed yet, it prints nothing.
type IfBreak struct {
	Break, Flat Doc // either can be nil
	GroupID     GroupID
}

// IndentIfBreak indents Contents if the group GroupID is broken (or if it is not, with Negate).
type IndentIfBreak struct {
	Contents Doc
	GroupID  GroupID
	Negate   bool
}

// LineSuffix is printed at the end of the line it is on, before the line break, as for a
// comment after code.
type LineSuffix struct {
	Contents Doc
}

// LineSuffixBoundary forces a line break if there is a pending LineSuffix.
type LineSuffixBoundary struct{}

// BreakParent breaks the groups that contain it.
type BreakParent struct{}

// Trim removes the spaces and tabs at the end of the current line.
type Trim struct{}

// Cursor marks a place in the output, for PrintCursor. It prints nothing.
type Cursor struct{}

// Line is a possible line break. In a flat group, it prints as a space, or as nothing if Soft.
// A Hard line always breaks; a Literal line breaks without indenting the next line, apart from
// the root indentation.
type Line struct {
	Soft, Hard, Literal bool
}

// Label marks a document with a name that callers can check; it prints as Contents.
type Label struct {
	Name     string
	Contents Doc
}

func (Text) isDoc()               {}
func (Concat) isDoc()             {}
func (*Group) isDoc()             {}
func (*Fill) isDoc()              {}
func (Indent) isDoc()             {}
func (Align) isDoc()              {}
func (IfBreak) isDoc()            {}
func (IndentIfBreak) isDoc()      {}
func (LineSuffix) isDoc()         {}
func (LineSuffixBoundary) isDoc() {}
func (BreakParent) isDoc()        {}
func (Trim) isDoc()               {}
func (Cursor) isDoc()             {}
func (Line) isDoc()               {}
func (Label) isDoc()              {}

// Common documents.
var (
	// SoftLine is a line break, or nothing in a flat group.
	SoftLine = Line{Soft: true}
	// LineOrSpace is a line break, or a space in a flat group.
	LineOrSpace = Line{}
	// HardLine is a line break that also breaks the enclosing groups.
	HardLine = Concat{Line{Hard: true}, BreakParent{}}
	// LiteralLine is a hard line break that does not indent the next line.
	LiteralLine = Concat{Line{Hard: true, Literal: true}, BreakParent{}}
	// HardLineWithoutBreakParent is a line break that does not break the enclosing groups.
	HardLineWithoutBreakParent = Line{Hard: true}
)

// GroupOf returns a group of the docs.
func GroupOf(docs ...Doc) *Group {
	return &Group{Contents: concat(docs)}
}

// ConditionalGroup returns a group with alternative layouts, from the most flat to the most expanded.
func ConditionalGroup(states ...Doc) *Group {
	return &Group{Contents: states[0], ExpandedStates: states}
}

// IndentOf indents the docs.
func IndentOf(docs ...Doc) Indent {
	return Indent{Contents: concat(docs)}
}

// Join returns the docs separated by sep.
func Join(sep Doc, docs []Doc) Concat {
	res := make(Concat, 0, 2*len(docs))
	for i, d := range docs {
		if i > 0 {
			res = append(res, sep)
		}
		res = append(res, d)
	}
	return res
}

func concat(docs []Doc) Doc {
	if len(docs) == 1 {
		return docs[0]
	}
	return Concat(docs)
}

// WillBreak reports whether d contains a forced line break: a hard line, a BreakParent or a group
// marked as broken. It does not look into the alternative layouts of conditional groups.
func WillBreak(d Doc) bool {
	return find(d, func(d Doc) bool {
		switch d := d.(type) {
		case *Group:
			return d.Break
		case Line:
			return d.Hard
		case BreakParent:
			return true
		}
		return false
	})
}

// CanBreak reports whether d contains a possible line break.
func CanBreak(d Doc) bool {
	return find(d, func(d Doc) bool {
		_, ok := d.(Line)
		return ok
	})
}

// find reports whether f is true for d or a document in it.
func find(d Doc, f func(Doc) bool) bool {
	if d == nil {
		return false
	}
	if f(d) {
		return true
	}
	switch d := d.(type) {
	case Concat:
		for _, c := range d {
			if find(c, f) {
				return true
			}
		}
	case *Fill:
		for _, c := range d.Parts {
			if find(c, f) {
				return true
			}
		}
	case *Group:
		return find(d.Contents, f)
	case Indent:
		return find(d.Contents, f)
	case Align:
		return find(d.Contents, f)
	case IndentIfBreak:
		return find(d.Contents, f)
	case Label:
		return find(d.Contents, f)
	case LineSuffix:
		return find(d.Contents, f)
	case IfBreak:
		return find(d.Break, f) || find(d.Flat, f)
	}
	return false
}

// RemoveLines returns d with its possible line breaks removed, as Prettier's removeLines: soft
// lines become nothing, other lines that are not hard become spaces, conditional contents
// take their flat form, and groups are no longer marked as broken.
func RemoveLines(d Doc) Doc {
	switch x := d.(type) {
	case Line:
		if x.Hard {
			return x
		}
		if x.Soft {
			return Text("")
		}
		return Text(" ")
	case IfBreak:
		if x.Flat == nil {
			return Text("")
		}
		return RemoveLines(x.Flat)
	case Concat:
		out := make(Concat, len(x))
		for i, c := range x {
			out[i] = RemoveLines(c)
		}
		return out
	case *Group:
		g := *x
		g.Contents = RemoveLines(x.Contents)
		g.Break = false
		if len(x.ExpandedStates) > 0 {
			g.ExpandedStates = make([]Doc, len(x.ExpandedStates))
			for i, s := range x.ExpandedStates {
				g.ExpandedStates[i] = RemoveLines(s)
			}
		}
		return &g
	case *Fill:
		parts := make([]Doc, len(x.Parts))
		for i, c := range x.Parts {
			parts[i] = RemoveLines(c)
		}
		return &Fill{Parts: parts}
	case Indent:
		return Indent{Contents: RemoveLines(x.Contents)}
	case Align:
		x.Contents = RemoveLines(x.Contents)
		return x
	case IndentIfBreak:
		x.Contents = RemoveLines(x.Contents)
		return x
	case LineSuffix:
		x.Contents = RemoveLines(x.Contents)
		return x
	case Label:
		x.Contents = RemoveLines(x.Contents)
		return x
	}
	return d
}

// MayStartWith reports whether d, printed in any layout, may start with text for which match
// is true. match gets the first nonempty Text. Both branches of an IfBreak are considered.
//
// MayStartWith skips a Label named NotAStart.
func MayStartWith(d Doc, match func(string) bool) bool {
	found, _ := mayStartWith(d, match)
	return found
}

// mayStartWith returns whether d may start with text that matches, and whether d always prints
// some text, so that what follows it cannot be first.
func mayStartWith(d Doc, match func(string) bool) (found, printed bool) {
	switch d := d.(type) {
	case nil:
		return false, false
	case Text:
		if d == "" {
			return false, false
		}
		return match(string(d)), true
	case Concat:
		for _, part := range d {
			if f, p := mayStartWith(part, match); f || p {
				return f, p
			}
		}
		return false, false
	case *Group:
		if f, p := mayStartWith(d.Contents, match); f {
			return true, p
		} else if len(d.ExpandedStates) == 0 {
			return false, p
		}
		printed := true
		for _, s := range d.ExpandedStates {
			f, p := mayStartWith(s, match)
			if f {
				return true, p
			}
			printed = printed && p
		}
		return false, printed
	case *Fill:
		return mayStartWith(Concat(d.Parts), match)
	case Indent:
		return mayStartWith(d.Contents, match)
	case Align:
		return mayStartWith(d.Contents, match)
	case IndentIfBreak:
		return mayStartWith(d.Contents, match)
	case Label:
		if d.Name == NotAStart {
			return false, false
		}
		return mayStartWith(d.Contents, match)
	case IfBreak:
		fb, pb := mayStartWith(d.Break, match)
		ff, pf := mayStartWith(d.Flat, match)
		return fb || ff, pb && pf
	}
	return false, false // lines and markers print no text
}

// NotAStart names a Label whose contents MayStartWith skips: text that Prettier does not
// consider when it decides whether a statement needs a semicolon before it.
const NotAStart = "not-a-start"
