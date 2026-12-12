package main_test

// The end-to-end test builds the jsfmt command and runs it as a user would, in a project with
// every kind of file it reads: a git repository with .gitignore and .jsfmtignore files,
// .editorconfig, a jsfmt.json5 with overrides, a nested jsfmt.json, and JavaScript and JSON
// files. The expected outputs are Prettier's for the same project, with an equivalent
// configuration (see the comments of project).

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// project is the test project, by path. Prettier needs .prettierrc.json5 in place of
// jsfmt.json5, src/sub/.prettierrc.json in place of src/sub/jsfmt.json, and ternaryStyle
// written as experimentalTernaries, to give the same outputs.
var project = map[string]string{
	".git/HEAD":    "ref: refs/heads/main\n",
	".gitignore":   "dist/\n",
	".jsfmtignore": "static/vendor/\n",
	".editorconfig": `root = true

[*]
indent_style = space
indent_size = 4

[*.{json,jsonc}]
indent_size = 2
`,
	"jsfmt.json5": `{
  // Single quotes everywhere, and no semicolons in modules.
  singleQuote: true,
  overrides: [{ files: "*.mjs", options: { semi: false } }],
}
`,
	"src/app.js":           "const greeting = \"hello\"\nfunction   greet( name ){ return greeting+\", \"+name }\n",
	"src/mod.mjs":          "export const x = {a:1,b:\"two\"};\n",
	"src/ok.js":            "export const ok = 'ok';\n",
	"src/sub/jsfmt.json":   `{ "printWidth": 40 }` + "\n",
	"src/sub/long.js":      "const list = ['alpha', 'beta', 'gamma', 'delta'];\n",
	"static/vendor/lib.js": "var lib=function(){return 1}\n",
	"static/site.js":       "document.title='x'\n",
	"dist/out.js":          "var out=1\n",
	".github/check.js":     "var check=1\n",
	"data/conf.json":       "{'a':1,\nb:[1,2,],}\n",
	"data/settings.jsonc":  "// Editor settings.\n{\n\"tabs\": [1,],\n}\n",
	"package.json":         `{"name":"e2e","files":["src"],"private":true}` + "\n",
}

// formatted is each file of project once formatted with -json; files left out do not change.
var formatted = map[string]string{
	"src/app.js": `const greeting = 'hello';
function greet(name) {
    return greeting + ', ' + name;
}
`,
	"src/mod.mjs": "export const x = { a: 1, b: 'two' }\n",
	// The nearest configuration file applies alone: no single quotes here.
	"src/sub/long.js": `const list = [
    "alpha",
    "beta",
    "gamma",
    "delta",
];
`,
	"static/site.js": "document.title = 'x';\n",
	// The configuration file is JSON5 too, formatted with its own options.
	"jsfmt.json5": `{
    // Single quotes everywhere, and no semicolons in modules.
    singleQuote: true,
    overrides: [{ files: '*.mjs', options: { semi: false } }],
}
`,
	"data/conf.json":      "{ \"a\": 1, \"b\": [1, 2] }\n",
	"data/settings.jsonc": "// Editor settings.\n{\n  \"tabs\": [1],\n}\n",
	"package.json": `{
  "name": "e2e",
  "files": [
    "src"
  ],
  "private": true
}
`,
}

func TestEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("builds the command")
	}
	bin := filepath.Join(t.TempDir(), "jsfmt")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	dir := t.TempDir()
	for name, content := range project {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// run runs jsfmt in dir with stdin and args.
	run := func(t *testing.T, stdin string, args ...string) (stdout, stderr string, code int) {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(stdin)
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		err := cmd.Run()
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit):
			code = exit.ExitCode()
		case err != nil:
			t.Fatal(err)
		}
		return out.String(), errOut.String(), code
	}
	// expect checks the result of a run.
	expect := func(t *testing.T, stdout, stderr string, code int, wantStdout, wantStderr string, wantCode int) {
		t.Helper()
		if code != wantCode {
			t.Errorf("exit status %d, want %d; stderr: %s", code, wantCode, stderr)
		}
		if stdout != wantStdout {
			t.Errorf("stdout:\n%s\nwant:\n%s", stdout, wantStdout)
		}
		if stderr != wantStderr {
			t.Errorf("stderr:\n%s\nwant:\n%s", stderr, wantStderr)
		}
	}
	// lines sorts the lines of the output of a run over several files, which come in no
	// particular order.
	lines := func(s string) string {
		ls := strings.SplitAfter(s, "\n")
		slices.Sort(ls)
		return strings.Join(ls, "")
	}
	changed := func(withJSON bool) string {
		var names []string
		for name := range formatted {
			if withJSON || strings.HasSuffix(name, ".js") || strings.HasSuffix(name, ".mjs") {
				names = append(names, filepath.FromSlash(name)+"\n")
			}
		}
		slices.Sort(names)
		return strings.Join(names, "")
	}

	t.Run("check", func(t *testing.T) {
		// Ignored files, the dot directory and, without -json, JSON files are left out.
		stdout, stderr, code := run(t, "", "-check", ".")
		expect(t, lines(stdout), stderr, code, changed(false), "", 1)
	})

	t.Run("check with JSON", func(t *testing.T) {
		stdout, stderr, code := run(t, "", "-check", "-json", ".")
		expect(t, lines(stdout), stderr, code, changed(true), "", 1)
	})

	t.Run("list", func(t *testing.T) {
		// -l lists the same files, and exits with status 0.
		stdout, stderr, code := run(t, "", "-l", "src")
		want := filepath.FromSlash("src/app.js\nsrc/mod.mjs\nsrc/sub/long.js\n")
		expect(t, lines(stdout), stderr, code, want, "", 0)
	})

	t.Run("diff", func(t *testing.T) {
		stdout, stderr, code := run(t, "", "-d", "src/mod.mjs")
		name := filepath.FromSlash("src/mod.mjs")
		want := "diff " + name + ".orig " + name + "\n--- " + name + ".orig\n+++ " + name + "\n" +
			"@@ -1,1 +1,1 @@\n" +
			"-export const x = {a:1,b:\"two\"};\n" +
			"+export const x = { a: 1, b: 'two' }\n"
		expect(t, stdout, stderr, code, want, "", 0)
	})

	t.Run("single file", func(t *testing.T) {
		stdout, stderr, code := run(t, "", "src/app.js")
		expect(t, stdout, stderr, code, formatted["src/app.js"], "", 0)
	})

	t.Run("named file that .gitignore excludes", func(t *testing.T) {
		stdout, stderr, code := run(t, "", "dist/out.js")
		expect(t, stdout, stderr, code, "var out = 1;\n", "", 0)
	})

	t.Run("named file that .jsfmtignore excludes", func(t *testing.T) {
		stdout, stderr, code := run(t, "", "static/vendor/lib.js")
		expect(t, stdout, stderr, code, project["static/vendor/lib.js"], "", 0)
	})

	t.Run("stdin", func(t *testing.T) {
		// Standard input is ./stdin.js: the root configuration applies.
		stdout, stderr, code := run(t, "let a=\"b\"\n")
		expect(t, stdout, stderr, code, "let a = 'b';\n", "", 0)
	})

	t.Run("stdin with a path", func(t *testing.T) {
		stdout, stderr, code := run(t, "let a=\"b\"\n", "-stdin-path", "src/x.mjs")
		expect(t, stdout, stderr, code, "let a = 'b'\n", "", 0)

		stdout, stderr, code = run(t, "{'a':[1,],}", "-stdin-path", "data/x.jsonc")
		expect(t, stdout, stderr, code, "{ \"a\": [1] }\n", "", 0)

		stdout, stderr, code = run(t, "let a=\"b\"\n", "-stdin-path", "static/vendor/x.js")
		expect(t, stdout, stderr, code, "let a=\"b\"\n", "", 0)
	})

	t.Run("flags override configuration", func(t *testing.T) {
		stdout, stderr, code := run(t, "", "-single-quote=false", "-tab-width", "2", "src/app.js")
		want := "const greeting = \"hello\";\nfunction greet(name) {\n  return greeting + \", \" + name;\n}\n"
		expect(t, stdout, stderr, code, want, "", 0)
	})

	t.Run("range and cursor", func(t *testing.T) {
		// The range touches only the function: the first line keeps its double quotes. The
		// cursor before "name" in the parameter list moves to before "name" in the output.
		src := project["src/app.js"]
		start := strings.Index(src, "function")
		cursor := strings.Index(src, "name")
		stdout, stderr, code := run(t, "", "-range-start", strconv.Itoa(start), "-range-end", strconv.Itoa(start+10),
			"-cursor-offset", strconv.Itoa(cursor), "src/app.js")
		want := "const greeting = \"hello\"\n" + strings.SplitN(formatted["src/app.js"], "\n", 2)[1]
		wantCursor := strings.Index(want, "name")
		expect(t, stdout, stderr, code, want, strconv.Itoa(wantCursor)+"\n", 0)
	})

	t.Run("syntax error", func(t *testing.T) {
		stdout, stderr, code := run(t, "let a = (\n", "-stdin-path", "src/bad.js")
		expect(t, stdout, stderr, code, "", "<standard input>:2:1: unexpected EOF in expression\n", 2)

		stdout, stderr, code = run(t, `{"a": 0x1F}`, "-stdin-path", "data/x.json")
		expect(t, stdout, stderr, code, "", "<standard input>:1:7: the number 0x1F is not allowed in JSON\n", 2)
	})

	t.Run("write", func(t *testing.T) {
		stdout, stderr, code := run(t, "", "-w", "-json", ".")
		expect(t, stdout, stderr, code, "", "", 0)
		for name, content := range project {
			want, ok := formatted[name]
			if !ok {
				want = content
			}
			got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Errorf("%s:\n%s\nwant:\n%s", name, got, want)
			}
		}

		// Now everything is formatted.
		stdout, stderr, code = run(t, "", "-check", "-json", ".")
		expect(t, stdout, stderr, code, "", "", 0)
	})

	t.Run("both configuration files", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(dir, "jsfmt.json"), []byte(`{"singleQuote": false}`), 0o644); err != nil {
			t.Fatal(err)
		}
		defer os.Remove(filepath.Join(dir, "jsfmt.json"))
		stdout, stderr, code := run(t, "let a=\"b\"\n")
		expect(t, stdout, "", code, "let a = 'b';\n", "", 0)
		want := filepath.Join(dir, "jsfmt.json") + " is ignored because jsfmt.json5 exists"
		if !strings.HasPrefix(stderr, "jsfmt: warning: ") || !strings.Contains(stderr, want) {
			t.Errorf("stderr %q, want a warning that %s", stderr, want)
		}
	})

	t.Run("invalid configuration", func(t *testing.T) {
		path := filepath.Join(dir, "src", "sub", "jsfmt.json")
		if err := os.WriteFile(path, []byte(`{"printWidth": "wide"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		_, stderr, code := run(t, "", "-check", "src")
		if code != 2 || !strings.Contains(stderr, "jsfmt.json") || !strings.Contains(stderr, "printWidth") {
			t.Errorf("exit status %d, stderr %q: want 2 and an error about printWidth in jsfmt.json", code, stderr)
		}
	})

	t.Run("usage", func(t *testing.T) {
		stdout, stderr, code := run(t, "", "-w")
		expect(t, stdout, stderr, code, "", "jsfmt: -w needs paths; it cannot write to standard input\n", 2)
	})
}
