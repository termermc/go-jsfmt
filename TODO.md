# TODO

## JSON

- [ ] JSON files (`.json`): parse the file as one expression and check that it only uses JSON
      (objects, arrays, double-quoted strings, numbers, `true`, `false`, `null`). Print it with the
      JavaScript printer and JSON rules: no trailing commas, property and string quotes as written,
      no semicolons or pragmas.
- [ ] JSON5 files (`.json5`): the same, with JSON5 rules, keeping comments. `internal/json5`
      already reads JSON5 with the JavaScript parser. JSON with comments (`.jsonc`) is not
      supported.
- [ ] Choose the variant by file name in `batch`, and decide whether directory walks include JSON
      files by default.

## Configuration

- [ ] Fix the vendored EditorConfig matcher (`internal/editorconfig/fnmatch.go`):
      - `{0..2000000}` builds a regular expression with every number in it (4 s to compile)
      - brace handling counts `{` and `{{` as "a hack to pass the core-test suite"
- [ ] Port the glob and parser cases of the EditorConfig core test suite
      (github.com/editorconfig/editorconfig-core-test) into Go tests for `internal/editorconfig`.

## Command-line tool

- [ ] An ignore file (like `.prettierignore`) for files and directories not to format that git
      tracks. `internal/gitignore` can read it: it has the same syntax as `.gitignore`, which
      directory walks already follow.
- [ ] `-d`: print a diff instead of the formatted output.

## Later

- [ ] Language server: `jsfmt.FormatRequest` and `config.Resolver` (with `Reset` on configuration
      changes) are the pieces it needs; it also needs text edits from the formatted output.
- [ ] MCP server: format a source text, or files and directories with `batch.Run`.
