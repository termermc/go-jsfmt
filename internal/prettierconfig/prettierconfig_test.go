package prettierconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pkg.termer.net/jsfmt/internal/json5"
)

func TestConvert(t *testing.T) {
	tests := []struct {
		name, src string
		want      string   // jsfmt.json
		warnings  []string // without the file name
	}{
		{
			name: ".prettierrc",
			src:  `{"printWidth": 100, "semi": false, "singleQuote": true, "trailingComma": "es5"}`,
			want: `{
  "$schema": "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  "printWidth": 100,
  "semi": false,
  "singleQuote": true,
  "trailingComma": "es5"
}`,
		},
		{
			name: ".prettierrc.json",
			src:  `{}`,
			want: `{
  "$schema": "https://pkg.termer.net/jsfmt/jsfmt.schema.json"
}`,
		},
		{
			name: ".prettierrc.json5",
			src: `// comment
{
  tabWidth: 0x4, /* hex */
  'useTabs': true,
  endOfLine: "crlf",
  printWidth: 120,
}`,
			want: `{
  "$schema": "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  "tabWidth": 4,
  "useTabs": true,
  "endOfLine": "crlf",
  "printWidth": 120
}`,
		},
		{
			name: "package.json",
			src:  `{"name": "x", "prettier": {"arrowParens": "avoid"}, "dependencies": {}}`,
			want: `{
  "$schema": "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  "arrowParens": "avoid"
}`,
		},
		{
			name: ".prettierrc.cjs",
			src: `// @ts-check
/** @type {import("prettier").Config} */
module.exports = {
  experimentalTernaries: true,
  experimentalOperatorPosition: "start",
  quoteProps: ` + "`consistent`" + `,
};`,
			want: `{
  "$schema": "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  "ternaryStyle": "curious",
  "operatorPosition": "start",
  "quoteProps": "consistent"
}`,
			warnings: []string{
				`4:3: experimentalTernaries: written as ternaryStyle: "curious"`,
				`5:3: experimentalOperatorPosition: written as operatorPosition: "start"`,
			},
		},
		{
			name: "prettier.config.mjs",
			src: `import something from "./x.js";
const base = { semi: false, printWidth: 100 };
const config = {
  ...base,
  printWidth: 90,
  objectWrap: "collapse",
  bracketSpacing: undefined,
};
export default config;`,
			want: `{
  "$schema": "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  "semi": false,
  "printWidth": 90,
  "objectWrap": "collapse"
}`,
		},
		{
			name: ".prettierrc.mjs",
			src: `const config = { insertPragma: true };
export { config as default };`,
			want: `{
  "$schema": "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  "insertPragma": true
}`,
		},
		{
			name: ".prettierrc.js",
			src: `export default {
  plugins: ["prettier-plugin-x"],
  jsxSingleQuote: true,
  someone: 1,
  rangeStart: 0,
  $schema: "x",
  tabWidth: -2,
  endOfLine: "LF",
  requirePragma: "yes",
}`,
			want: `{
  "$schema": "https://pkg.termer.net/jsfmt/jsfmt.schema.json"
}`,
			warnings: []string{
				`2:3: plugins: left out, jsfmt has no plugins`,
				`3:3: jsxSingleQuote: left out, jsfmt does not format JSX`,
				`4:3: someone: unknown option, left out`,
				`5:3: rangeStart: left out, it is a command-line flag in jsfmt`,
				`7:13: tabWidth: -2 is not a non-negative integer, left out`,
				`8:14: endOfLine: "LF" is not one of "lf", "crlf", "cr", "auto", left out`,
				`9:18: requirePragma: "yes" is not true or false, left out`,
			},
		},
		{
			name: ".prettierrc.json",
			src: `{
  "semi": false,
  "overrides": [
    {"files": "*.md", "options": {"proseWrap": "always"}},
    {"files": ["*.css", "*.scss"], "options": {"singleQuote": true}},
    {"files": "*.{json,js}", "options": {"tabWidth": 4}},
    {"files": "*.js", "options": {"parser": "babel-flow", "jsxSingleQuote": true}},
    {"files": "legacy/**/*.js", "options": {"parser": "flow", "semi": true}},
    {"files": "*.mjs", "excludeFiles": ["./vendor/**"], "options": {"semi": true}},
    {"files": ["src/**", "!src/gen/*.js"], "options": {"printWidth": 100}},
    {"files": "!(vendor)/*.js", "options": {"semi": true}},
    {"files": "*.cjs", "options": {"parser": "json"}}
  ]
}`,
			want: `{
  "$schema": "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  "semi": false,
  "overrides": [
    {
      "files": "*.{json,js}",
      "options": {
        "tabWidth": 4
      }
    },
    {
      "files": "legacy/**/*.js",
      "options": {
        "semi": true
      }
    },
    {
      "files": "*.mjs",
      "excludeFiles": [
        "vendor/**"
      ],
      "options": {
        "semi": true
      }
    },
    {
      "files": [
        "src/**"
      ],
      "excludeFiles": "src/gen/*.js",
      "options": {
        "printWidth": 100
      }
    },
    {
      "files": "!(vendor)/*.js",
      "options": {
        "semi": true
      }
    }
  ]
}`,
			warnings: []string{
				`4:5: overrides[0]: left out, it is only for files jsfmt does not format: *.md`,
				`5:5: overrides[1]: left out, it is only for files jsfmt does not format: *.css, *.scss`,
				`7:5: overrides[3]: left out, none of its options apply to jsfmt`,
				`7:35: overrides[3].options.parser: left out, jsfmt formats only JavaScript, chosen by file extension`,
				`7:59: overrides[3].options.jsxSingleQuote: left out, jsfmt does not format JSX`,
				`8:45: overrides[4].options.parser: left out, jsfmt formats only JavaScript, chosen by file extension`,
				`11:15: overrides[7].files: "!(vendor)/*.js": EditorConfig patterns have no extglobs or POSIX character classes; check it`,
				`12:5: overrides[8]: left out, it is for files Prettier parses with "json"`,
			},
		},
		{
			name: "prettier.config.js",
			src: `export const mdFiles = ["*.md"];
const jsFiles = ["*.js", ...["*.mjs"]];
const key = "semi";
export default {
  [key]: false,
  1: true,
  "\u0074abWidth": 4e0,
  overrides: [
    { files: [...jsFiles, ...mdFiles], options: { semi: true } },
    { files: [], options: {} },
    { files: [1], options: {} },
    { files: "*.js", options: "x", extra: 1 },
    { options: {} },
    "nope",
  ],
};`,
			want: `{
  "$schema": "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  "semi": false,
  "tabWidth": 4,
  "overrides": [
    {
      "files": [
        "*.js",
        "*.mjs",
        "*.md"
      ],
      "options": {
        "semi": true
      }
    }
  ]
}`,
			warnings: []string{
				`6:3: 1: unknown option, left out`,
				`10:14: overrides[1].files: an array is not a pattern or a list of patterns, override left out`,
				`11:15: overrides[2].files: 1 is not a pattern, override left out`,
				`12:5: overrides[3]: no options object, left out`,
				`12:36: overrides[3].extra: unknown key, left out`,
				`13:5: overrides[4]: no files, left out`,
				`14:5: overrides[5]: "nope" is not an object, left out`,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res, err := Convert(tt.name, []byte(tt.src), JSON)
			if err != nil {
				t.Fatal(err)
			}
			// The JSON5 output holds the same values.
			res5, err := Convert(tt.name, []byte(tt.src), JSON5)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := json5.ToJSON(res5.Data); err != nil {
				t.Errorf("JSON5 output does not parse: %v\n%s", err, res5.Data)
			} else if want := compact(t, res.Data); string(got) != want {
				t.Errorf("JSON5 output as JSON:\n%s\nwant:\n%s", got, want)
			}
			if got := strings.TrimSuffix(string(res.Data), "\n"); got != tt.want {
				t.Errorf("JSON:\n%s\nwant:\n%s", got, tt.want)
			}
			var got []string
			for _, w := range res.Warnings {
				got = append(got, strings.TrimPrefix(w.String(), tt.name+":"))
			}
			if strings.Join(got, "\n") != strings.Join(tt.warnings, "\n") {
				t.Errorf("warnings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.warnings, "\n"))
			}
		})
	}
}

func compact(t *testing.T, data []byte) string {
	t.Helper()
	var b bytes.Buffer
	if err := json.Compact(&b, data); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestConvertJSON5(t *testing.T) {
	src := `// @ts-check

/** @type {import("prettier").Config} */
module.exports = { // the whole config
  // Line length.
  printWidth: 100, // wide screens
  /* no semicolons */
  semi: false,
  plugins: ["x"], // dropped, with its comment
  /**
     * Ternaries.
     * Multi-line JSDoc.
     */
  experimentalTernaries: true,
  "quoteProps": "consistent", /* a */ /* b */
  "with-dash": 1,
  overrides: [
    // Modules.
    {
      files: "*.mjs", // ES modules
      excludeFiles: ["vendor/**"],
      // Their options.
      options: {
        semi: true, // keep
        // end of options
      },
    }, // after the override
    // Markdown is dropped.
    { files: "*.md", options: { proseWrap: "always" } },
    {files: ["a.js", "!b.js"], options: {tabWidth: 8}},
    // end of overrides
  ],
  // end of config
};
`
	want := `{
  $schema: "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  // the whole config
  // Line length.
  printWidth: 100, // wide screens
  /* no semicolons */
  semi: false,
  /**
   * Ternaries.
   * Multi-line JSDoc.
   */
  ternaryStyle: "curious",
  quoteProps: "consistent", /* a */ /* b */
  overrides: [
    // Modules.
    {
      files: "*.mjs", // ES modules
      excludeFiles: [
        "vendor/**",
      ],
      // Their options.
      options: {
        semi: true, // keep
        // end of options
      },
    }, // after the override
    {
      files: [
        "a.js",
      ],
      excludeFiles: "b.js",
      options: {
        tabWidth: 8,
      },
    },
    // end of overrides
  ],
  // end of config
}
`
	res, err := Convert(".prettierrc.cjs", []byte(src), JSON5)
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Data) != want {
		t.Errorf("got:\n%s\nwant:\n%s", res.Data, want)
	}

	// An object or array with only comments keeps them.
	res, err = Convert(".prettierrc.json5", []byte("{\n  // nothing yet\n}\n"), JSON5)
	if err != nil {
		t.Fatal(err)
	}
	want = "{\n  $schema: \"" + SchemaUrl + "\",\n  // nothing yet\n}\n"
	if string(res.Data) != want {
		t.Errorf("got:\n%s\nwant:\n%s", res.Data, want)
	}
}

func TestConvertErrors(t *testing.T) {
	tests := []struct {
		name, src   string
		want        string // a part of the error message
		unsupported bool
	}{
		{"package.json", `{"prettier": "@company/prettier-config"}`, `package.json:1:14: unsupported Prettier config: it names the shared config "@company/prettier-config"`, true},
		{".prettierrc", "semi: false\n", "not JSON, and YAML is not supported", true},
		{".prettierrc.yaml", "semi: false\n", "YAML is not supported", true},
		{".prettierrc.toml", "semi = false\n", "TOML is not supported", true},
		{"prettier.config.ts", "export default {}", "TypeScript is not supported", true},
		{".prettierrc.js", `module.exports = require("@company/prettier-config");`, `.prettierrc.js:1:18: cannot evaluate require("@company/prettier-config")`, false},
		{".prettierrc.js", "module.exports = {\n  ...require(\"x\"),\n};", `.prettierrc.js:2:6: cannot evaluate require("x")`, false},
		{".prettierrc.js", "export default { semi: process.env.CI ? true : false }", "cannot evaluate process.env.CI ? true : false", false},
		{".prettierrc.js", "export default { semi: x }", "cannot evaluate x: it is not a top-level constant", false},
		{".prettierrc.js", "const a = b; const b = a; export default a", "a refers to itself", false},
		{".prettierrc.js", "module.exports.semi = false;", "set module.exports to an object", true},
		{".prettierrc.mjs", `export { default } from "./base.mjs";`, "exported from another module", true},
		{".prettierrc.js", "const x = {};", "no module.exports", false},
		{".prettierrc.json", `{"semi": false,}x`, ".prettierrc.json:1:17: unexpected x", false},
		{".prettierrc.json", `[1, 2]`, "the config is an array, not an object", false},
		{"package.json", `{"name": "x"}`, `no "prettier" key`, false},
		{".prettierrc.json5", `{printWidth: 1_20}`, `.prettierrc.json5:1:14: 1_20 is not allowed in JSON5`, false},
		{".prettierrc.json", `{"semi": false, x: y}`, `.prettierrc.json:1:20: y is not allowed in JSON5`, false},
		{".prettierrc.js", "export default { printWidth: 80n }", "BigInt 80n is not supported", false},
		{".prettierrc.js", "export default { semi() {} }", "methods are not supported", false},
		{".prettierrc.js", "export default { overrides: [1,,2] }", "array holes are not supported", false},
		{".prettierrc.js", "const a = 1; export default { overrides: [...a] }", "only arrays can be spread into an array", false},
		{".prettierrc.js", "export default { ...[1] }", "only objects can be spread into an object", false},
		{".prettierrc.js", "export default { semi: -true }", "- can only be applied to a number", false},
		{".prettierrc.js", "const s = 1; export default { parser: `${s}` }", "template literals with substitutions are not supported", false},
		{".prettierrc.js", `export default { parser: "\x4" }`, "invalid \\x escape sequence", false},
		{".prettierrc.js", "export default { [1]: 1 }", "computed property names must be strings", false},
		{".prettierrc.js", "export default /x/", "cannot evaluate /x/", false},
		{".prettierrc.js", `export default { ["print" + "Width"]: 1 }`, `cannot evaluate "print" + "Width"`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Convert(tt.name, []byte(tt.src), JSON)
			if err == nil {
				t.Fatalf("no error, want %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q, want %q", err, tt.want)
			}
			if errors.Is(err, ErrUnsupported) != tt.unsupported {
				t.Errorf("errors.Is(%q, ErrUnsupported) = %v", err, !tt.unsupported)
			}
		})
	}
}

func TestFind(t *testing.T) {
	write := func(dir, name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	dir := t.TempDir()
	if _, err := Find(dir); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Find in an empty directory: %v, want ErrNotFound", err)
	}

	write(dir, "package.json", `{"name": "x"}`)
	write(dir, "package.yaml", "name: x\n")
	write(dir, "prettier.config.mjs", "export default {}")
	write(dir, ".prettierrc.cjs", "module.exports = {}")
	if got, err := Find(dir); err != nil || got != filepath.Join(dir, ".prettierrc.cjs") {
		t.Errorf("Find = %q, %v, want .prettierrc.cjs", got, err)
	}

	write(dir, ".prettierrc.yml", "semi: false\n")
	if got, err := Find(dir); err != nil || got != filepath.Join(dir, ".prettierrc.yml") {
		t.Errorf("Find = %q, %v, want .prettierrc.yml", got, err)
	}

	write(dir, "package.yaml", "name: x\nprettier: \"@company/config\"\n")
	if got, err := Find(dir); err != nil || got != filepath.Join(dir, "package.yaml") {
		t.Errorf("Find = %q, %v, want package.yaml", got, err)
	}

	write(dir, "package.json", `{"name": "x", "prettier": {}}`)
	if got, err := Find(dir); err != nil || got != filepath.Join(dir, "package.json") {
		t.Errorf("Find = %q, %v, want package.json", got, err)
	}
}

func TestConvertFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".prettierrc.json")
	if err := os.WriteFile(path, []byte(`{"semi": false, "nope": 1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := ConvertFile(path, JSON)
	if err != nil {
		t.Fatal(err)
	}
	if string(res.Data) != "{\n  \"$schema\": \""+SchemaUrl+"\",\n  \"semi\": false\n}\n" {
		t.Errorf("Data = %q", res.Data)
	}
	if len(res.Warnings) != 1 || res.Warnings[0].String() != path+":1:17: nope: unknown option, left out" {
		t.Errorf("warnings = %v", res.Warnings)
	}
	if _, err := ConvertFile(filepath.Join(dir, "missing.json"), JSON); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("ConvertFile of a missing file: %v", err)
	}
}
