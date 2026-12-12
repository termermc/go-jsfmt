package config

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"pkg.termer.net/jsfmt"
)

func TestJSON5File(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("root/jsfmt.json5", `{
  $schema: "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  // Wider lines.
  printWidth: 100,
  singleQuote: true, // like the rest of the team
  overrides: [
    {
      files: ['*.mjs'],
      options: { semi: false, },
    },
  ],
}
`)
	write("both/jsfmt.json", `{"semi": false}`)
	write("both/jsfmt.json5", `{printWidth: 60}`)
	write("bad/jsfmt.json5", "{\n  semi: no,\n}")
	write("invalid/jsfmt.json5", `{semi: "yes"}`)

	var warnings []string
	var mu sync.Mutex
	r, err := NewResolver(ResolverOptions{IgnoreEditorConfig: true, Warn: func(err error) {
		mu.Lock()
		defer mu.Unlock()
		warnings = append(warnings, err.Error())
	}})
	if err != nil {
		t.Fatal(err)
	}
	o, err := r.Resolve(filepath.Join(dir, "root/a.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	want := jsfmt.DefaultOptions()
	want.PrintWidth, want.SingleQuote, want.Semi = 100, true, false
	if o != want {
		t.Errorf("options = %+v, want %+v", o, want)
	}

	for _, tt := range []struct{ file, want string }{
		{"bad/a.js", filepath.Join("bad", "jsfmt.json5") + ":2:9: no is not allowed in JSON5"},
		{"invalid/a.js", filepath.Join("invalid", "jsfmt.json5")},
	} {
		if _, err := r.Resolve(filepath.Join(dir, tt.file)); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("Resolve(%s): error %v, want %q", tt.file, err, tt.want)
		}
	}

	// With both files, jsfmt.json5 is used, and the jsfmt.json it hides is reported once.
	for _, name := range []string{"both/a.js", "both/b.js", "both/sub/c.js"} {
		o, err := r.Resolve(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		want := jsfmt.DefaultOptions()
		want.PrintWidth = 60
		if o != want {
			t.Errorf("%s: options = %+v, want %+v", name, o, want)
		}
	}
	wantWarning := filepath.Join(dir, "both", "jsfmt.json") + " is ignored because jsfmt.json5 exists"
	if len(warnings) != 1 || warnings[0] != wantWarning {
		t.Errorf("warnings = %q, want [%q]", warnings, wantWarning)
	}

	if _, err := LoadFile(filepath.Join(dir, "root/jsfmt.json5")); err != nil {
		t.Errorf("LoadFile: %v", err)
	}
}
