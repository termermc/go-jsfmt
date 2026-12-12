package batch

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"pkg.termer.net/jsfmt"
	"pkg.termer.net/jsfmt/config"
)

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func run(t *testing.T, paths []string, opts Options) (Summary, map[string]FileResult) {
	t.Helper()
	if opts.Resolver == nil {
		opts.Resolver, _ = config.NewResolver(config.ResolverOptions{})
	}
	results := map[string]FileResult{}
	opts.OnResult = func(r FileResult) {
		if _, ok := results[r.Path]; ok {
			t.Errorf("%s reported twice", r.Path)
		}
		results[r.Path] = r
	}
	summary, err := Run(context.Background(), paths, opts)
	if err != nil {
		t.Fatal(err)
	}
	return summary, results
}

func TestRun(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.js":                       "a  \n",
		"b.mjs":                      "b;\n",
		"src/c.cjs":                  "c\n\n\n",
		"src/d.ts":                   "d  \n",
		"src/bad.js":                 "a = (\n",
		"src/skip.js":                "/** @noformat */\nx  \n",
		"src/jsfmt.json":             `{"checkIgnorePragma": true}`,
		"node_modules/m/e.js":        "e  \n",
		".hidden/f.js":               "f  \n",
		"explicit/node_modules/g.js": "g  \n",
	})
	in := func(name string) string { return filepath.Join(dir, filepath.FromSlash(name)) }

	paths := []string{dir, in("a.js"), in("src/d.ts"), in("missing.js"), in("explicit/node_modules")}
	summary, results := run(t, paths, Options{})
	var names []string
	for p := range results {
		rel, _ := filepath.Rel(dir, p)
		names = append(names, filepath.ToSlash(rel))
	}
	sort.Strings(names)
	want := "a.js b.mjs explicit/node_modules/g.js missing.js src/bad.js src/c.cjs src/d.ts src/skip.js"
	if got := strings.Join(names, " "); got != want {
		t.Errorf("files:\n got %s\nwant %s", got, want)
	}
	if summary != (Summary{Files: 8, Changed: 4, Skipped: 1, Errors: 2}) {
		t.Errorf("summary: %+v", summary)
	}
	if r := results[in("a.js")]; string(r.Result.Output) != "a;\n" || r.Written {
		t.Errorf("a.js: %+v", r)
	}
	if _, ok := results[in("src/bad.js")].Err.(*jsfmt.SyntaxError); !ok {
		t.Errorf("bad.js: want a syntax error, got %v", results[in("src/bad.js")].Err)
	}
	if !os.IsNotExist(results[in("missing.js")].Err) {
		t.Errorf("missing.js: %v", results[in("missing.js")].Err)
	}
	if data, _ := os.ReadFile(in("a.js")); string(data) != "a  \n" {
		t.Errorf("a.js written without Write")
	}

	summary, results = run(t, []string{dir}, Options{Write: true, Workers: 3})
	if summary.Changed != 2 || !results[in("a.js")].Written || results[in("b.mjs")].Written {
		t.Errorf("write: %+v", summary)
	}
	if data, _ := os.ReadFile(in("src/c.cjs")); string(data) != "c;\n" {
		t.Errorf("c.cjs: %q", data)
	}
	if info, _ := os.Stat(in("a.js")); info.Mode().Perm() != 0o640 {
		t.Errorf("permissions changed to %v", info.Mode().Perm())
	}
}

func TestRunCanceled(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.js": "a\n", "b.js": "b\n"})
	r, _ := config.NewResolver(config.ResolverOptions{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Run(ctx, []string{dir}, Options{Resolver: r}); err != context.Canceled {
		t.Errorf("want context.Canceled, got %v", err)
	}
	if _, err := Run(context.Background(), []string{dir}, Options{}); err == nil {
		t.Error("want an error without a Resolver")
	}
}

// TestCorpus formats every JavaScript file under the directory named by the JS_CORPUS environment
// variable with one worker and with many, and checks that the results are the same and that
// formatting the output again changes nothing. It is skipped when JS_CORPUS is unset.
//
//	JS_CORPUS=/usr/lib/node_modules go test -run TestCorpus -v ./batch
func TestCorpus(t *testing.T) {
	root := os.Getenv("JS_CORPUS")
	if root == "" {
		t.Skip("JS_CORPUS is not set")
	}
	opts := Options{SkipDir: func(string, os.DirEntry) bool { return false }}
	_, one := run(t, []string{root}, Options{Workers: 1, SkipDir: opts.SkipDir})
	summary, many := run(t, []string{root}, Options{SkipDir: opts.SkipDir})
	if len(one) != len(many) {
		t.Fatalf("%d files with one worker, %d with many", len(one), len(many))
	}
	for path, a := range one {
		b := many[path]
		if !bytes.Equal(a.Result.Output, b.Result.Output) || (a.Err == nil) != (b.Err == nil) {
			t.Errorf("%s: different results with one worker and with many", path)
			continue
		}
		if a.Err != nil {
			continue
		}
		again, err := jsfmt.Format(a.Result.Output, a.Options)
		if err != nil || !bytes.Equal(again, a.Result.Output) {
			t.Errorf("%s: not idempotent: %v", path, err)
		}
	}
	t.Logf("%+v", summary)
}

func TestRunGitignore(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".git/HEAD":           "ref: refs/heads/main\n",
		".gitignore":          "dist/\n*.min.js\n",
		"src/.gitignore":      "!keep.min.js\n",
		"a.js":                "a\n",
		"a.min.js":            "a\n",
		"dist/b.js":           "b\n",
		"src/c.js":            "c\n",
		"src/keep.min.js":     "k\n",
		"src/other.min.js":    "o\n",
		"named/dist/d.js":     "d\n",
		"named/dist/e.js":     "e\n",
		"named/dist/f.min.js": "f\n",
	})
	files := func(results map[string]FileResult) []string {
		var out []string
		for p := range results {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		sort.Strings(out)
		return out
	}

	// Paths named are formatted whatever .gitignore says; what is found in them is not.
	_, results := run(t, []string{dir, filepath.Join(dir, "dist", "b.js"), filepath.Join(dir, "named", "dist")}, Options{})
	want := "a.js dist/b.js named/dist/d.js named/dist/e.js src/c.js src/keep.min.js"
	if got := strings.Join(files(results), " "); got != want {
		t.Errorf("files:\n got %s\nwant %s", got, want)
	}

	_, results = run(t, []string{dir}, Options{IgnoreGitignore: true})
	want = "a.js a.min.js dist/b.js named/dist/d.js named/dist/e.js named/dist/f.min.js src/c.js src/keep.min.js src/other.min.js"
	if got := strings.Join(files(results), " "); got != want {
		t.Errorf("files with IgnoreGitignore:\n got %s\nwant %s", got, want)
	}
}

func TestRunJSON(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.js":              "a\n",
		"data.json":         `{"a":1}`,
		"settings.jsonc":    "{\"a\":[1,],}",
		"config.json5":      "{'a':1}",
		"package.json":      `{"a":[1]}`,
		"package-lock.json": `{"a":[1]}`,
		"yarn.lock":         "x\n",
		"notes.txt":         "x\n",
		"named.txt.json5":   "{a:1}",
	})
	rel := func(results map[string]FileResult) string {
		var out []string
		for p := range results {
			r, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(r))
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}

	// JSON files are walked only with Options.JSON, but named files are formatted anyway.
	_, results := run(t, []string{dir, filepath.Join(dir, "data.json")}, Options{})
	if got, want := rel(results), "a.js data.json"; got != want {
		t.Errorf("files without JSON:\n got %s\nwant %s", got, want)
	}

	_, results = run(t, []string{dir}, Options{JSON: true})
	if got, want := rel(results), "a.js config.json5 data.json named.txt.json5 package-lock.json package.json settings.jsonc"; got != want {
		t.Errorf("files with JSON:\n got %s\nwant %s", got, want)
	}
	for name, want := range map[string]string{
		"data.json":      "{ \"a\": 1 }\n",
		"settings.jsonc": "{ \"a\": [1] }\n",
		"config.json5":   "{ a: 1 }\n",
		"package.json":   "{\n  \"a\": [\n    1\n  ]\n}\n",
	} {
		r := results[filepath.Join(dir, name)]
		if r.Err != nil {
			t.Errorf("%s: %v", name, r.Err)
		} else if got := string(r.Result.Output); got != want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}

	// A named file with an unknown extension is JavaScript.
	_, results = run(t, []string{filepath.Join(dir, "notes.txt")}, Options{})
	if r := results[filepath.Join(dir, "notes.txt")]; r.Err != nil || string(r.Result.Output) != "x;\n" {
		t.Errorf("notes.txt: %q, %v", r.Result.Output, r.Err)
	}
}
