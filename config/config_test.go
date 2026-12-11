package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"pkg.termer.net/jsfmt"
)

func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

var tree = map[string]string{
	// not used: root/.editorconfig has root = true
	".editorconfig": "[*]\nindent_style = tab\ntab_width = 8\n",
	"root/.editorconfig": `root = true
[*]
indent_style = space
indent_size = 4
max_line_length = 100
[*.mjs]
quote_type = single
[lib/**]
end_of_line = crlf
`,
	"root/jsfmt.json": `{
  "semi": false,
  "overrides": [
    {"files": "*.test.js", "options": {"printWidth": 120}},
    {"files": ["src/**"], "excludeFiles": "src/vendor/**", "options": {"useTabs": true}}
  ]
}`,
	"root/src/.editorconfig": "[*.js]\nindent_size = unset\n",
	"root/sub/jsfmt.json":    "{}",
	"tabs/.editorconfig":     "root = true\n[*]\nindent_style = tab\n[four/*]\nindent_size = 4\n[off/*]\nmax_line_length = off\n",
}

func TestResolve(t *testing.T) {
	dir := writeFiles(t, tree)
	def := jsfmt.DefaultOptions()
	with := func(f func(*jsfmt.Options)) jsfmt.Options {
		o := def
		f(&o)
		return o
	}
	rootDefaults := func(o *jsfmt.Options) { o.TabWidth, o.PrintWidth, o.Semi = 4, 100, false }

	tests := []struct {
		name string
		opts ResolverOptions
		file string
		want jsfmt.Options
	}{
		{"editorconfig and jsfmt.json", ResolverOptions{}, "root/a.js", with(rootDefaults)},
		{"editorconfig section", ResolverOptions{}, "root/a.mjs", with(func(o *jsfmt.Options) { rootDefaults(o); o.SingleQuote = true })},
		{"editorconfig path section", ResolverOptions{}, "root/lib/x/e.js", with(func(o *jsfmt.Options) { rootDefaults(o); o.EndOfLine = jsfmt.EndOfLineCRLF })},
		{"override beats editorconfig", ResolverOptions{}, "root/x/a.test.js", with(func(o *jsfmt.Options) { rootDefaults(o); o.PrintWidth = 120 })},
		{"override with unset in nearer editorconfig", ResolverOptions{}, "root/src/b.js", with(func(o *jsfmt.Options) { o.PrintWidth, o.Semi, o.UseTabs = 100, false, true })},
		{"excluded from override", ResolverOptions{}, "root/src/vendor/c.js", with(func(o *jsfmt.Options) { o.PrintWidth, o.Semi = 100, false })},
		{"nearest jsfmt.json", ResolverOptions{}, "root/sub/d.js", with(func(o *jsfmt.Options) { o.TabWidth, o.PrintWidth = 4, 100 })},
		{"ignore editorconfig", ResolverOptions{IgnoreEditorConfig: true}, "root/a.mjs", with(func(o *jsfmt.Options) { o.Semi = false })},
		{"settings beat everything", ResolverOptions{Settings: Settings{PrintWidth: ptr(60), Semi: ptr(true)}}, "root/a.test.js", with(func(o *jsfmt.Options) { o.TabWidth, o.PrintWidth = 4, 60 })},
		{"config file", ResolverOptions{ConfigFile: "root/sub/jsfmt.json"}, "root/a.test.js", with(func(o *jsfmt.Options) { o.TabWidth, o.PrintWidth = 4, 100 })},
		{"tabs", ResolverOptions{}, "tabs/a.js", with(func(o *jsfmt.Options) { o.UseTabs = true })},
		{"tabs with size", ResolverOptions{}, "tabs/four/a.js", with(func(o *jsfmt.Options) { o.UseTabs, o.TabWidth = true, 4 })},
		{"no line length", ResolverOptions{}, "tabs/off/a.js", with(func(o *jsfmt.Options) { o.UseTabs, o.PrintWidth = true, jsfmt.NoPrintWidth })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.opts.ConfigFile != "" {
				tt.opts.ConfigFile = filepath.Join(dir, tt.opts.ConfigFile)
			}
			r, err := NewResolver(tt.opts)
			if err != nil {
				t.Fatal(err)
			}
			got, err := r.Resolve(filepath.Join(dir, tt.file))
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("\n got %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestResolveConcurrent(t *testing.T) {
	dir := writeFiles(t, tree)
	r, err := NewResolver(ResolverOptions{})
	if err != nil {
		t.Fatal(err)
	}
	files := []string{"root/a.js", "root/a.mjs", "root/src/b.js", "root/src/vendor/c.js", "root/sub/d.js", "tabs/four/a.js"}
	want := map[string]jsfmt.Options{}
	for _, f := range files {
		want[f], _ = r.Resolve(filepath.Join(dir, f))
	}
	r.Reset()
	var wg sync.WaitGroup
	for i := range 64 {
		wg.Go(func() {
			f := files[i%len(files)]
			got, err := r.Resolve(filepath.Join(dir, f))
			if err != nil || got != want[f] {
				t.Errorf("%s: got %+v, %v", f, got, err)
			}
		})
	}
	wg.Wait()
}

func TestResolveErrors(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"bad/jsfmt.json":     `{"semi": "yes"}`,
		"warn/.editorconfig": "root = true\nnot a property\n[*]\nindent_size = 3\n",
	})
	r, err := NewResolver(ResolverOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Resolve(filepath.Join(dir, "bad/a.js")); err == nil || !strings.Contains(err.Error(), filepath.Join("bad", "jsfmt.json")) {
		t.Errorf("want an error naming the file, got %v", err)
	}

	var warnings []error
	r, _ = NewResolver(ResolverOptions{Warn: func(err error) { warnings = append(warnings, err) }})
	o, err := r.Resolve(filepath.Join(dir, "warn/a.js"))
	if err != nil || o.TabWidth != 3 {
		t.Errorf("got %+v, %v", o, err)
	}
	r.Resolve(filepath.Join(dir, "warn/b.js"))
	if len(warnings) != 1 || !strings.Contains(warnings[0].Error(), `invalid line "not a property"`) {
		t.Errorf("want one warning, got %v", warnings)
	}

	if _, err := NewResolver(ResolverOptions{Settings: Settings{TabWidth: ptr(-1)}}); err == nil {
		t.Error("want an error for invalid settings")
	}
}

func TestParseFile(t *testing.T) {
	// the example in the repository
	data, err := os.ReadFile("../jsfmt.json")
	if err != nil {
		t.Fatal(err)
	}
	f, err := ParseFile(data)
	if err != nil {
		t.Fatal(err)
	}
	o := jsfmt.DefaultOptions()
	f.Settings.Apply(&o)
	if o != jsfmt.DefaultOptions() {
		t.Errorf("jsfmt.json does not list the defaults: %+v", o)
	}

	f, err = ParseFile([]byte(`{"overrides": [{"files": "a.js", "options": {}}, {"files": ["b.js", "c.js"], "excludeFiles": "d.js", "options": {"semi": false}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Overrides[1].Files; len(got) != 2 || f.Overrides[0].Files[0] != "a.js" || f.Overrides[1].ExcludeFiles[0] != "d.js" {
		t.Errorf("wrong patterns: %+v", f.Overrides)
	}

	for src, want := range map[string]string{
		`{"experimentalTernaries": true}`:                               `unknown field "experimentalTernaries"`,
		`{"rangeStart": 0}`:                                             `unknown field "rangeStart"`,
		`{"trailingComma": "some"}`:                                     `trailingComma: invalid value "some"`,
		`{"printWidth": -1}`:                                            `printWidth: -1 is negative`,
		`{"overrides": [{"options": {}}]}`:                              `overrides[0]: files is required`,
		`{"overrides": [{"files": "", "options": {}}]}`:                 `overrides[0]: empty pattern`,
		`{"overrides": [{"files": 1, "options": {}}]}`:                  `must be a pattern or a list of patterns`,
		`{"overrides": [{"files": "a", "options": {"overrides": []}}]}`: `unknown field "overrides"`,
		`{} {}`: `unexpected data`,
	} {
		_, err := ParseFile([]byte(src))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want an error containing %q, got %v", src, want, err)
		}
	}
}
