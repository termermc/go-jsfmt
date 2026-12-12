package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	a := write("src/a.js", "a = 1  \n\n\n\nb = 2")
	write("src/b.js", "ok;\n")
	bad := write("bad.js", "x = (\n")
	write("src/.jsfmtignore", "vendor/\n")
	lib := write("src/vendor/lib.js", "lib  \n")
	src := filepath.Join(dir, "src")

	tests := []struct {
		name           string
		args           []string
		stdin          string
		code           int
		stdout, stderr string
	}{
		{"stdin", nil, "q  \r\n", ExitOK, "q;\n", ""},
		{"single file", []string{a}, "", ExitOK, "a = 1;\n\nb = 2;\n", ""},
		{"list", []string{"-l", src}, "", ExitOK, a + "\n", ""},
		{"check", []string{"-check", src}, "", ExitUnchanged, a + "\n", ""},
		{"check stdin", []string{"-check"}, "a;\n", ExitOK, "", ""},
		{"directory to stdout", []string{src}, "", ExitError, "", "use -w, -l, -check or -d"},
		{"syntax error", []string{bad}, "", ExitError, "", bad + ":2:1: unexpected EOF in expression"},
		{"option flags", []string{"-end-of-line", "crlf", "-insert-pragma"}, "a\n", ExitOK, "/** @format */\r\n\r\na;\r\n", ""},
		{"invalid option flag", []string{"-trailing-comma", "some"}, "a\n", ExitError, "", `trailingComma: invalid value "some"`},
		{"cursor", []string{"-cursor-offset", "6"}, "a  \n\n\nb\n", ExitOK, "a;\n\nb;\n", "4\n"},
		{"range", []string{"-range-start", "4", "-range-end", "6"}, "a  \nb  \nc  \n", ExitOK, "a  \nb;  \nc  \n", ""},
		{"range needs a single input", []string{"-range-start", "1", src}, "", ExitError, "", "need a single file"},
		{"write needs paths", []string{"-w"}, "", ExitError, "", "-w needs paths"},
		{"missing file", []string{"-l", filepath.Join(dir, "nope.js")}, "", ExitError, "", "no such file"},
		{"help", []string{"-h"}, "", ExitOK, "", "usage: jsfmt"},
		{"diff stdin", []string{"-d"}, "a\n", ExitOK, "diff <standard input>.orig <standard input>\n--- <standard input>.orig\n+++ <standard input>\n@@ -1,1 +1,1 @@\n-a\n+a;\n", ""},
		{"diff unchanged", []string{"-d"}, "a;\n", ExitOK, "", ""},
		{"diff directory", []string{"-d", "-check", src}, "", ExitUnchanged, "diff " + a + ".orig " + a + "\n--- " + a + ".orig\n+++ " + a + "\n@@ -1,5 +1,3 @@\n-a = 1  \n-\n-\n+a = 1;\n \n-b = 2\n\\ No newline at end of file\n+b = 2;\n", ""},
		{"ignored named file", []string{"-l", lib}, "", ExitOK, "", ""},
		{"ignored named file to stdout", []string{lib}, "", ExitOK, "lib  \n", ""},
		{"ignored named directory", []string{"-l", filepath.Join(src, "vendor")}, "", ExitOK, "", ""},
		{"ignored stdin path", []string{"-stdin-path", lib}, "x  \n", ExitOK, "x  \n", ""},
		{"ignored file with a cursor", []string{"-cursor-offset", "2", lib}, "", ExitOK, "lib  \n", "2\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Main(context.Background(), tt.args, strings.NewReader(tt.stdin), &stdout, &stderr)
			if code != tt.code {
				t.Errorf("exit status %d, want %d; stderr: %s", code, tt.code, stderr.String())
			}
			if stdout.String() != tt.stdout {
				t.Errorf("stdout %q, want %q", stdout.String(), tt.stdout)
			}
			if !strings.Contains(stderr.String(), tt.stderr) || tt.stderr == "" && stderr.Len() > 0 {
				t.Errorf("stderr %q, want it to contain %q", stderr.String(), tt.stderr)
			}
		})
	}

	// -w writes, after which -check passes
	var out bytes.Buffer
	if code := Main(context.Background(), []string{"-w", src}, nil, &out, &out); code != ExitOK || out.Len() > 0 {
		t.Fatalf("-w: %d %q", code, out.String())
	}
	if data, _ := os.ReadFile(a); string(data) != "a = 1;\n\nb = 2;\n" {
		t.Errorf("-w wrote %q", data)
	}
	if data, _ := os.ReadFile(lib); string(data) != "lib  \n" {
		t.Errorf("-w wrote the ignored file: %q", data)
	}
	if code := Main(context.Background(), []string{"-check", src}, nil, &out, &out); code != ExitOK {
		t.Errorf("-check after -w: %d %q", code, out.String())
	}
}
