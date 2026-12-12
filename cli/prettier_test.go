package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFromPrettier(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	run := func(args ...string) (stdout, stderr string, code int) {
		var out, errOut bytes.Buffer
		code = Main(context.Background(), args, strings.NewReader(""), &out, &errOut)
		return out.String(), errOut.String(), code
	}

	write(".prettierrc.json", `{
  // Comments are kept.
  "singleQuote": true,
  "experimentalTernaries": true,
  "plugins": ["prettier-plugin-x"]
}
`)
	write(".prettierignore", "vendor/\n")
	want := `{
  $schema: "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  // Comments are kept.
  singleQuote: true,
  ternaryStyle: "curious",
}
`

	// Without -w, the result is printed and nothing is written.
	stdout, stderr, code := run("-from-prettier", dir)
	if code != ExitOK || stdout != want {
		t.Errorf("print: exit status %d, stdout:\n%s\nwant:\n%s\nstderr: %s", code, stdout, want, stderr)
	}
	for _, w := range []string{
		`experimentalTernaries: written as ternaryStyle: "curious"`,
		"plugins: left out",
		"-w copies it",
	} {
		if !strings.Contains(stderr, w) {
			t.Errorf("print: stderr %q does not contain %q", stderr, w)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "jsfmt.json5")); err == nil {
		t.Error("print: jsfmt.json5 was written")
	}

	// With -w, jsfmt.json5 and .jsfmtignore are written.
	stdout, stderr, code = run("-from-prettier", "-w", dir)
	if code != ExitOK || stdout != "" {
		t.Errorf("write: exit status %d, stdout %q, stderr %s", code, stdout, stderr)
	}
	if got := read("jsfmt.json5"); got != want {
		t.Errorf("write: jsfmt.json5:\n%s\nwant:\n%s", got, want)
	}
	if got := read(".jsfmtignore"); got != "vendor/\n" {
		t.Errorf("write: .jsfmtignore %q", got)
	}

	// The written configuration is the one that applies.
	write("a.js", `a = "x"`+"\n")
	if stdout, stderr, code := run(filepath.Join(dir, "a.js")); code != ExitOK || stdout != "a = 'x';\n" {
		t.Errorf("format with the converted configuration: %d %q %s", code, stdout, stderr)
	}

	// An existing jsfmt configuration is never replaced.
	write("jsfmt.json5", "{}\n")
	if _, stderr, code := run("-from-prettier", "-w", dir); code != ExitError || !strings.Contains(stderr, "exists") {
		t.Errorf("existing jsfmt.json5: exit status %d, stderr %q", code, stderr)
	}
	if got := read("jsfmt.json5"); got != "{}\n" {
		t.Errorf("existing jsfmt.json5 was replaced: %q", got)
	}

	// A Prettier config file can be named, in any format the converter reads.
	write("prettier.config.mjs", "export default { semi: false };\n")
	stdout, _, code = run("-from-prettier", filepath.Join(dir, "prettier.config.mjs"))
	if code != ExitOK || !strings.Contains(stdout, "semi: false") {
		t.Errorf("named file: exit status %d, stdout %q", code, stdout)
	}

	for _, tt := range []struct {
		name   string
		args   []string
		stderr string
	}{
		{"no config", []string{"-from-prettier", t.TempDir()}, "no Prettier config in"},
		{"YAML", []string{"-from-prettier", writeTemp(t, ".prettierrc.yaml", "semi: false\n")}, "YAML is not supported"},
		{"with -check", []string{"-from-prettier", "-check", dir}, "can only be used with -w"},
		{"with an option flag", []string{"-from-prettier", "-semi=false", dir}, "can only be used with -w"},
		{"two paths", []string{"-from-prettier", dir, dir}, "one directory or Prettier config file"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, stderr, code := run(tt.args...)
			if code != ExitError || !strings.Contains(stderr, tt.stderr) {
				t.Errorf("exit status %d, stderr %q, want 2 and %q", code, stderr, tt.stderr)
			}
		})
	}
}

// writeTemp writes a file in a new directory and returns its path.
func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
