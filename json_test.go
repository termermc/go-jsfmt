package jsfmt

import (
	"errors"
	"strings"
	"testing"
)

func TestFormatJSON(t *testing.T) {
	tests := []struct {
		name string
		lang Language
		in   string
		want string // or an error, after "error: "
	}{
		{"object", JSON, `{"a":1,"b":[1,2]}`, "{ \"a\": 1, \"b\": [1, 2] }\n"},
		{"lenient json", JSON, "{a: 'x', 'b': .5, c: [1,],}", "{ \"a\": \"x\", \"b\": 0.5, \"c\": [1] }\n"},
		{"jsonc trailing commas", JSONC, "{\n\"a\": [1,],}", "{\n  \"a\": [1],\n}\n"},
		{"json5 unquotes", JSON5, `{"a": "x", "1": 2}`, "{ a: \"x\", \"1\": 2 }\n"},
		{"stringify breaks", JSONStringify, `{"a":[1,2],"b":{}}`, "{\n  \"a\": [\n    1,\n    2\n  ],\n  \"b\": {}\n}\n"},
		{"scalar", JSON, ` "text" `, "\"text\"\n"},
		{"comments kept", JSON, "// c\n{\"a\": 1 /* d */}", "// c\n{ \"a\": 1 /* d */ }\n"},
		{"byte order mark", JSON, "\ufeff{\"a\":1}", "\ufeff{ \"a\": 1 }\n"},
		{"crlf", JSON, "{\r\n\"a\":1}\r\n", "{\n  \"a\": 1\n}\n"},
		{"empty", JSON, "  \n", ""},
		{"jsonc only comments", JSONC, "// a\n\n\n/* b */", "// a\n\n/* b */\n"},
		{"json only comments", JSON, "// a\n", "error: no value, only comments"},
		{"two values", JSON, "1 2", "error: "},
		{"hex", JSON, `{"a": 0x1F}`, "error: the number 0x1F is not allowed in JSON"},
		{"hex in json5", JSON5, `{a: 0x1F}`, "{ a: 0x1f }\n"},
		{"infinity", JSONC, `[Infinity]`, "error: Infinity is not allowed in JSON"},
		{"plus", JSON, `[+1]`, "error: a + sign is not allowed in JSON"},
		{"escape", JSON, `["\x41"]`, `error: the escape \x is not allowed in JSON`},
		{"continuation", JSON, "[\"a\\\nb\"]", "error: a line continuation in a string is not allowed in JSON"},
		{"not json5", JSON5, `{a: f()}`, "error: f() is not allowed in JSON5"},
		{"not json", JSON, `{a: f()}`, "error: f() is not allowed in JSON"},
		{"stringify comment", JSONStringify, "{\"a\": 1} // c", "error: comments are not allowed in JSON"},
		{"stringify number", JSONStringify, `{"a": 5.}`, "error: the number 5. is not allowed in JSON"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := FormatRequest(Request{Source: []byte(tt.in), Options: DefaultOptions(), Language: tt.lang, Cursor: -1})
			if want, ok := strings.CutPrefix(tt.want, "error: "); ok {
				var serr *SyntaxError
				if err == nil || !errors.As(err, &serr) || !strings.Contains(err.Error(), want) {
					t.Fatalf("error %v, want a *SyntaxError with %q", err, want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(res.Output) != tt.want {
				t.Errorf("\n got %q\nwant %q", res.Output, tt.want)
			}
		})
	}
}

func TestFormatJSONPragmas(t *testing.T) {
	opts := DefaultOptions()
	opts.RequirePragma, opts.InsertPragma = true, true
	res, err := FormatRequest(Request{Source: []byte(`{"a":1}`), Options: opts, Language: JSON, Cursor: -1})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(res.Output); got != "{ \"a\": 1 }\n" || res.Skipped != SkipNone {
		t.Errorf("got %q (skipped %v): pragmas do not apply to JSON", got, res.Skipped)
	}
}

func TestFormatUnknownLanguage(t *testing.T) {
	if _, err := FormatRequest(Request{Source: []byte("a"), Options: DefaultOptions(), Language: "yaml", Cursor: -1}); err == nil {
		t.Error("no error for an unknown language")
	}
}

func TestLanguageOf(t *testing.T) {
	for path, want := range map[string]Language{
		"a.js":                  JavaScript,
		"dir/b.MJS":             JavaScript,
		"c.cjs":                 JavaScript,
		"tsconfig.json":         JSON,
		"x/.babelrc":            JSON,
		"site.webmanifest":      JSON,
		"settings.jsonc":        JSONC,
		"app.code-workspace":    JSONC,
		"config.json5":          JSON5,
		"package.json":          JSONStringify,
		"sub/package-lock.json": JSONStringify,
		"composer.json":         JSONStringify,
		"composer.lock":         "",
		"deno.lock":             "",
		"README.md":             "",
		"package.json.bak":      "",
		"not-package.json":      JSON,
	} {
		if got := LanguageOf(path); got != want {
			t.Errorf("LanguageOf(%q) = %q, want %q", path, got, want)
		}
	}
}

// The expected results are Prettier's.
func TestFormatJSONRangeAndCursor(t *testing.T) {
	src := "{\"a\":  [1,2],\n  \"b\": {\"c\":   true}}\n"
	for _, tt := range []struct {
		start, end int
		want       string
	}{
		{8, 9, src},
		{24, 28, "{\"a\":  [1,2],\n  \"b\": { \"c\": true }}\n"},
		{0, 3, "{ \"a\": [1, 2], \"b\": { \"c\": true } }\n"},
	} {
		res, err := FormatRequest(Request{Source: []byte(src), Options: DefaultOptions(), Language: JSON, Range: &Range{Start: tt.start, End: tt.end}, Cursor: -1})
		if err != nil {
			t.Fatal(err)
		}
		if got := string(res.Output); got != tt.want {
			t.Errorf("range %d-%d:\n got %q\nwant %q", tt.start, tt.end, got, tt.want)
		}
	}
	for cursor, want := range map[int]int{6: 7, 18: 17, 30: 28} {
		res, err := FormatRequest(Request{Source: []byte(src), Options: DefaultOptions(), Language: JSON, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		if res.Cursor != want {
			t.Errorf("cursor %d: got %d, want %d", cursor, res.Cursor, want)
		}
	}
}
