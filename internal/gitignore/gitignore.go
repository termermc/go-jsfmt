// Package gitignore decides which paths .gitignore files exclude, following git's rules
// (https://git-scm.com/docs/gitignore): the .gitignore files from the repository root down to a
// path's directory apply, deeper files after shallower ones, and the last pattern that matches
// decides. $GIT_DIR/info/exclude applies before them all. The global excludes file
// (core.excludesFile) is not read. Other ignore files with the same syntax, such as
// .jsfmtignore, are read the same way.
package gitignore

import (
	"bufio"
	"bytes"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
)

// A pattern is one line of a .gitignore file.
type pattern struct {
	segments []string // separated by /; "**" matches any number of segments
	negate   bool     // the line started with !
	dirOnly  bool     // the line ended with /
}

// parseLine parses a line of a .gitignore file. ok is false for blank lines and comments.
func parseLine(line string) (p pattern, ok bool) {
	line = strings.TrimSuffix(line, "\r")
	if line == "" || line[0] == '#' {
		return p, false
	}
	// Trailing spaces are removed unless escaped with a backslash.
	end := len(line)
	for end > 0 && line[end-1] == ' ' {
		if end >= 2 && line[end-2] == '\\' {
			break
		}
		end--
	}
	line = line[:end]
	switch {
	case strings.HasPrefix(line, "!"):
		p.negate = true
		line = line[1:]
	case strings.HasPrefix(line, `\!`), strings.HasPrefix(line, `\#`):
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		p.dirOnly = true
		line = strings.TrimRight(line, "/")
	}
	if line == "" {
		return p, false
	}
	// A pattern with a slash at its start or in its middle is relative to the directory of the
	// .gitignore file; one without matches at any level below it.
	anchored := strings.Contains(line, "/")
	line = strings.TrimPrefix(line, "/")
	p.segments = strings.Split(line, "/")
	if !anchored {
		p.segments = append([]string{"**"}, p.segments...)
	}
	return p, true
}

// parse parses the content of a .gitignore file.
func parse(data []byte) []pattern {
	var patterns []pattern
	s := bufio.NewScanner(bytes.NewReader(data))
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		if p, ok := parseLine(s.Text()); ok {
			patterns = append(patterns, p)
		}
	}
	return patterns
}

// match reports whether p matches a path, given as its segments relative to the directory of
// p's file.
func (p *pattern) match(segments []string, isDir bool) bool {
	if p.dirOnly && !isDir {
		return false
	}
	return matchSegments(p.segments, segments)
}

func matchSegments(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			if len(pat) == 1 {
				return len(segs) > 0 // a trailing /** matches everything inside, not the directory
			}
			for i := range len(segs) + 1 {
				if matchSegments(pat[1:], segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 || !matchSegment(pat[0], segs[0]) {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

// matchSegment matches one segment of a path with a glob: *, ?, [...] and [!...], and
// backslash escapes.
func matchSegment(glob, name string) bool {
	glob = strings.ReplaceAll(glob, "[!", "[^")
	ok, err := path.Match(glob, name)
	if err != nil {
		return glob == name // a malformed pattern, such as an unclosed [, matches itself
	}
	return ok
}

// A file is the patterns of one ignore file, and the directory they are relative to.
type file struct {
	dir      string
	patterns []pattern
}

// Matcher reports the paths that ignore files exclude, under one directory. It caches the files
// it reads, and is safe for concurrent use.
type Matcher struct {
	name    string // the name of the ignore files, such as .gitignore
	base    string // the repository root, or else the directory the files apply from
	exclude *file  // .git/info/exclude, for .gitignore files

	mu    sync.Mutex
	files map[string]*file // by directory; nil if the directory has no .gitignore
}

// NewMatcher returns a Matcher for paths under dir. The .gitignore files of the git repository
// that dir is in apply, including those of dir's parent directories up to the repository root.
// Outside a repository, the .gitignore files from dir down apply.
func NewMatcher(dir string) *Matcher {
	return newMatcher(dir, ".gitignore", false)
}

// NewFileMatcher returns a Matcher for paths under dir, for the ignore files named name, which
// have the syntax of .gitignore files. The files of the git repository that dir is in apply,
// from the repository root down. Outside a repository, those from the root of the file system
// down apply, so that the file of a parent directory applies to a file named alone.
func NewFileMatcher(dir, name string) *Matcher {
	return newMatcher(dir, name, true)
}

func newMatcher(dir, name string, fromRoot bool) *Matcher {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	m := &Matcher{name: name, base: abs, files: map[string]*file{}}
	for d := abs; ; {
		if info, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			m.base = d
			if info.IsDir() && name == ".gitignore" {
				if data, err := os.ReadFile(filepath.Join(d, ".git", "info", "exclude")); err == nil {
					m.exclude = &file{dir: d, patterns: parse(data)}
				}
			}
			break
		}
		parent := filepath.Dir(d)
		if parent == d {
			if fromRoot {
				m.base = d
			}
			break
		}
		d = parent
	}
	return m
}

// IgnoredPath reports whether the file or directory at path, or one of its parent directories,
// is excluded. Paths outside the Matcher's directory are not excluded.
func (m *Matcher) IgnoredPath(p string, isDir bool) bool {
	abs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	var parents []string
	for d := filepath.Dir(abs); d != m.base && d != filepath.Dir(d); d = filepath.Dir(d) {
		parents = append(parents, d)
	}
	for i := len(parents) - 1; i >= 0; i-- {
		if m.Ignored(parents[i], true) {
			return true
		}
	}
	return m.Ignored(abs, isDir)
}

// Ignored reports whether the file or directory at path is excluded. It does not consider
// whether a parent directory of path is excluded: a walk skips excluded directories instead,
// and IgnoredPath checks them. Paths outside the Matcher's directory are not excluded.
func (m *Matcher) Ignored(p string, isDir bool) bool {
	abs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(m.base, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	segments := strings.Split(filepath.ToSlash(rel), "/")

	ignored := false
	apply := func(f *file, segs []string) {
		for i := range f.patterns {
			if f.patterns[i].match(segs, isDir) {
				ignored = !f.patterns[i].negate
			}
		}
	}
	if m.exclude != nil {
		apply(m.exclude, segments)
	}
	// The ignore files of the base directory and of each directory below it, down to the path's
	// directory.
	dir := m.base
	for i := range segments {
		if f := m.file(dir); f != nil {
			apply(f, segments[i:])
		}
		dir = filepath.Join(dir, segments[i])
	}
	return ignored
}

// file returns the ignore file of dir, reading it the first time.
func (m *Matcher) file(dir string) *file {
	m.mu.Lock()
	defer m.mu.Unlock()
	f, ok := m.files[dir]
	if !ok {
		if data, err := os.ReadFile(filepath.Join(dir, m.name)); err == nil {
			f = &file{dir: dir, patterns: parse(data)}
		}
		m.files[dir] = f
	}
	return f
}
