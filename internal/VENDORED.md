# Vendored code

Some code in this directory is vendored from other projects and subsequently modified.

| Directory | Source | Commit | Files taken |
|---|---|---|---|
| `internal/js` | [tdewolff/parse](https://github.com/tdewolff/parse) `js/` | `a93a75dbc300f6259cae2badc981e57ce596fee9` (v2.25.0+, 2026-11-16) | all `.go` files |
| `internal/parse` | [tdewolff/parse](https://github.com/tdewolff/parse) root package | same | `input.go`, `error.go`, `position.go`, `util.go` |
| `internal/parse/buffer` | [tdewolff/parse](https://github.com/tdewolff/parse) `buffer/` | same | `reader.go` |
| `internal/test` | [tdewolff/test](https://github.com/tdewolff/test) | `bbd0898f6a57f3299401aa97ab1b0e3b17ac5d08` | `test.go`, `readers.go`, `writers.go` |

