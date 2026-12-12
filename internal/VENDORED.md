# Vendored code

Some code in this directory is vendored from other projects and subsequently modified.

| Directory | Source | Commit | Files taken |
|---|---|---|---|
| `internal/js` | [tdewolff/parse](https://github.com/tdewolff/parse) `js/` | `a93a75dbc300f6259cae2badc981e57ce596fee9` (v2.25.0+, 2026-11-16) | all `.go` files |
| `internal/parse` | [tdewolff/parse](https://github.com/tdewolff/parse) root package | same | `input.go`, `error.go`, `position.go`, `util.go` |
| `internal/parse/buffer` | [tdewolff/parse](https://github.com/tdewolff/parse) `buffer/` | same | `reader.go` |
| `internal/editorconfig` | [editorconfig/editorconfig-core-go](https://github.com/editorconfig/editorconfig-core-go) | `d67ff443dda39a3d5d5baaaafedccc02a4a14d9b` (v2.6.5, 2026-09-16) | root package `.go` files except `cmd/`, `testdata/`, `internal/assert/assert.go`, `LICENSE` |
| `internal/editorconfig/testdata/core` | [editorconfig/editorconfig-core-test](https://github.com/editorconfig/editorconfig-core-test) | `895b3a65d0d823dbd0acf2bc402376381995d1b1` (2025-04-21) | `glob/`, `parser/` and `LICENSE.txt`, unchanged |
| `internal/test` | [tdewolff/test](https://github.com/tdewolff/test) | `bbd0898f6a57f3299401aa97ab1b0e3b17ac5d08` | `test.go`, `readers.go`, `writers.go` |


## Changes from upstream in `internal/js`

The parser was changed from a minifier's parser into a formatter's parser:

- Scope tracking is removed. Every identifier occurrence is its own `*Var` node. As a result,
  redeclaration errors such as `let a; var a` are no longer reported.
- Every node has a byte range (`Loc`), and `Children(n)` lists a node's children in source order.
- Every comment, including a leading shebang line, is kept with its range in `AST.Comments`.
- Rewrites that lost source information are gone: arrow functions keep expression bodies, `for`
  bodies are not forced into blocks, quoted property keys stay quoted, shorthand properties and
  bindings are flagged, `new a()` keeps its parentheses, and every leading string literal in a body
  is a directive.
- Minifier-only code is removed: the `JS()` and `JSON()` printers, `walk.go`, `Prec` fields, and the
  `WhileToFor` option.
- ES2026 `using` and `await using` declarations are supported.
- Fixed: `return` outside functions (as in CommonJS), automatic semicolon insertion after an arrow
  function with a block body, and `for (async in x)`.

## Changes from upstream in `internal/editorconfig`

The changes remove the dependencies on `gopkg.in/ini.v1`, `golang.org/x/mod` and `github.com/google/go-cmp`:

- `.editorconfig` files are read by `ini.go`, written for this project, instead of `gopkg.in/ini.v1`.
  It follows the EditorConfig specification: there are no comments at the end of a line, keys are
  case-insensitive, and a section name that occurs twice is kept as two sections.
- Writing `.editorconfig` files is removed: `Editorconfig.Serialize`, `Write` and `Save`, and
  `Definition.InsertToIniFile`.
- The deprecated `ParseBytes` and `ParseFile` are removed.
- `Config.Version` and `ErrInvalidVersion` are removed (they needed `golang.org/x/mod/semver`). The
  current EditorConfig specification always applies.
- The test helper `internal/assert` compares with `reflect.DeepEqual` instead of `go-cmp`.
- `Compile` returns a compiled pattern, a `Glob`, so callers can compile it once.
- A pattern ending in `[` or `[!`, such as `a[`, no longer panics (operator precedence in `translate`).
- A numeric range such as `{1..10}` is matched with one group whose number is checked against the
  range after the match, as in the C core, instead of with every number of the range: `{0..2000000}`
  took 4 s to compile. As in the C core, a number with leading zeros does not match.
- Whether braces are paired is decided as in the C core: escaped braces do not count, and a `}`
  before its `{` makes every brace literal. Upstream counted `{` and `{{` with regular expressions.
- `core_test.go`, written for this project, runs the glob and parser cases of the EditorConfig core
  test suite from `testdata/core`.
