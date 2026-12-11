package config

import (
	"os"
	"path/filepath"
	"strings"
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
	write("both/jsfmt.json", `{}`)
	write("both/jsfmt.json5", `{}`)
	write("bad/jsfmt.json5", "{\n  semi: no,\n}")
	write("invalid/jsfmt.json5", `{semi: "yes"}`)

	r, err := NewResolver(ResolverOptions{IgnoreEditorConfig: true})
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
		{"both/a.js", "both jsfmt.json and jsfmt.json5 exist"},
		{"bad/a.js", filepath.Join("bad", "jsfmt.json5") + ":2:9: no is not allowed in JSON5"},
		{"invalid/a.js", filepath.Join("invalid", "jsfmt.json5")},
	} {
		if _, err := r.Resolve(filepath.Join(dir, tt.file)); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("Resolve(%s): error %v, want %q", tt.file, err, tt.want)
		}
	}

	if _, err := LoadFile(filepath.Join(dir, "root/jsfmt.json5")); err != nil {
		t.Errorf("LoadFile: %v", err)
	}
}
