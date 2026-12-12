package gitignore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPatterns(t *testing.T) {
	tests := []struct {
		pattern string
		path    string
		isDir   bool
		want    bool
	}{
		{"*.js", "a.js", false, true},
		{"*.js", "src/deep/a.js", false, true},
		{"*.js", "a.mjs", false, false},
		{"build", "build", true, true},
		{"build", "src/build", false, true},
		{"build/", "build", true, true},
		{"build/", "build", false, false},
		{"/build", "build", true, true},
		{"/build", "src/build", true, false},
		{"src/gen", "src/gen", true, true},
		{"src/gen", "lib/src/gen", true, false},
		{"gen/*.js", "gen/a.js", false, true},
		{"gen/*.js", "gen/sub/a.js", false, false},
		{"**/gen", "a/b/gen", true, true},
		{"**/gen/a.js", "gen/a.js", false, true},
		{"gen/**", "gen/a/b.js", false, true},
		{"gen/**", "gen", true, false},
		{"a/**/b", "a/b", true, true},
		{"a/**/b", "a/x/y/b", true, true},
		{"?.js", "a.js", false, true},
		{"?.js", "ab.js", false, false},
		{"[abc].js", "b.js", false, true},
		{"[!abc].js", "b.js", false, false},
		{"[!abc].js", "d.js", false, true},
		{`\#a.js`, "#a.js", false, true},
		{`\!a.js`, "!a.js", false, true},
		{"a.js   ", "a.js", false, true},
		{`a.js\ `, "a.js ", false, true},
		{"[unclosed", "[unclosed", false, true},
	}
	for _, tt := range tests {
		p, ok := parseLine(tt.pattern)
		if !ok {
			t.Errorf("%q: not a pattern", tt.pattern)
			continue
		}
		if got := p.match(strings.Split(tt.path, "/"), tt.isDir); got != tt.want {
			t.Errorf("%q matching %q (dir %v) = %v, want %v", tt.pattern, tt.path, tt.isDir, got, tt.want)
		}
	}
	for _, line := range []string{"", "# comment", "   ", "/", "!"} {
		if _, ok := parseLine(line); ok {
			t.Errorf("%q: a pattern, want none", line)
		}
	}
}

func TestMatcher(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".git/info/exclude", "local.js\n")
	write(".gitignore", "*.min.js\ndist/\n!keep.min.js\n/top.js\n")
	write("src/.gitignore", "generated/\n!important.min.js\nlocal-only.js\n")
	write("src/sub/.gitignore", "*.js\n!wanted.js\n")

	// The Matcher is made for src, below the repository root: the root's files apply too.
	m := NewMatcher(filepath.Join(root, "src"))
	tests := []struct {
		path  string
		isDir bool
		want  bool
	}{
		{"src/a.js", false, false},
		{"src/a.min.js", false, true},
		{"src/keep.min.js", false, false},
		{"src/important.min.js", false, false},
		{"src/dist", true, true},
		{"src/dist", false, false},
		{"src/generated", true, true},
		{"src/local.js", false, true},
		{"src/local-only.js", false, true},
		{"lib/local-only.js", false, false},
		{"src/top.js", false, false},
		{"top.js", false, true},
		{"src/sub/x.js", false, true},
		{"src/sub/wanted.js", false, false},
		{"src/sub/x.mjs", false, false},
	}
	for _, tt := range tests {
		if got := m.Ignored(filepath.Join(root, filepath.FromSlash(tt.path)), tt.isDir); got != tt.want {
			t.Errorf("Ignored(%s, dir %v) = %v, want %v", tt.path, tt.isDir, got, tt.want)
		}
	}
	if m.Ignored(filepath.Dir(root), true) {
		t.Error("a path outside the repository is ignored")
	}
}

func TestMatcherOutsideRepository(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("*.gen.js\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := NewMatcher(root)
	if !m.Ignored(filepath.Join(root, "a.gen.js"), false) {
		t.Error("the .gitignore of the directory does not apply outside a repository")
	}
}

func TestFileMatcher(t *testing.T) {
	root := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("repo/.git/HEAD", "ref: refs/heads/main\n")
	write("repo/.git/info/exclude", "excluded.js\n")
	write("repo/.gitignore", "gitignored.js\n")
	write("repo/.fmtignore", "vendor/\n*.min.js\n")
	write("repo/src/.fmtignore", "!keep.min.js\n")
	write("outside/.fmtignore", "gen/\n")

	m := NewFileMatcher(filepath.Join(root, "repo", "src"), ".fmtignore")
	for _, tt := range []struct {
		path string
		want bool
	}{
		{"repo/src/a.js", false},
		{"repo/src/a.min.js", true},
		{"repo/src/keep.min.js", false},
		{"repo/src/vendor/lib.js", true}, // a parent directory is excluded
		{"repo/src/vendor/deep/x.js", true},
		{"repo/src/excluded.js", false}, // .git/info/exclude is for .gitignore only
		{"repo/src/gitignored.js", false},
	} {
		if got := m.IgnoredPath(filepath.Join(root, filepath.FromSlash(tt.path)), false); got != tt.want {
			t.Errorf("IgnoredPath(%s) = %v, want %v", tt.path, got, tt.want)
		}
	}

	// Outside a repository, the files of parent directories apply to a file named alone.
	m = NewFileMatcher(filepath.Join(root, "outside", "gen", "sub"), ".fmtignore")
	if !m.IgnoredPath(filepath.Join(root, "outside", "gen", "sub", "a.js"), false) {
		t.Error("outside a repository: the file of a parent directory does not apply")
	}
}
