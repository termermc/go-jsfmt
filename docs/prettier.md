# Differences from Prettier

jsfmt follows [Prettier](https://prettier.io) 3.10.2. Its printer is a port of Prettier's
JavaScript printer and of the document printer under it, and its output is meant to be the same
as Prettier's for the same input and options. This page lists everything known to differ:
mostly scope, configuration and the command line, and a few cases where jsfmt deliberately
refuses or corrects what Prettier does.

## How the output was compared

- **JavaScript:** a corpus of 1348 files is formatted by both and compared byte for byte, under
  the default options and under option sets that change every option, including curious
  ternaries, operators at the start of lines, tabs, narrow widths and CRLF line endings. All 1348
  match under every set.
- **JSON:** a corpus of 870 JSON files, from npm packages and other software, is formatted as
  `.json`, `.jsonc` and `.json5`, under several option sets. All match, apart from the files that
  are not valid JSON, which both reject.
- **Cursor and range:** the cursor position was compared at every offset of test files and of
  sampled corpus files, and 348 random ranges (228 in JavaScript, 120 in JSON) were compared.
  They match, apart from the range case under [Range formatting](#range-formatting).
- **Golden tests:** `testdata/golden` keeps inputs and the output Prettier wrote for them, so the
  tests check the same thing without Node.

A difference in output not listed here is a bug.

## Languages

| | Prettier | jsfmt |
|---|---|---|
| JavaScript, up to ES2026 (including `using` declarations) | yes | yes |
| JSON, JSONC, JSON5, `package.json` | yes | yes (see [JSON](#json)) |
| JSX | yes | no: a syntax error |
| TypeScript, Flow | yes | no |
| CSS, Less, SCSS, HTML, Vue, Angular, Markdown, YAML, GraphQL, Handlebars | yes | no |
| Embedded code, such as CSS in `` css`...` `` and GraphQL in `` gql`...` `` template literals | formatted (`embeddedLanguageFormatting: "auto"`) | left as written |
| Plugins | yes | no |

A file named on the command line whose language is unknown, such as `notes.txt`, is formatted
as JavaScript by jsfmt; Prettier fails with "No parser could be inferred".

## Options

Options that jsfmt names differently:

| Prettier | jsfmt |
|---|---|
| `experimentalTernaries: true` | `ternaryStyle: "curious"` (`"indented"` is the default) |
| `experimentalOperatorPosition: "start"` | `operatorPosition: "start"` (`"end"` is the default) |

Prettier options that jsfmt does not have, because they concern languages it does not format or
things it does not do: `parser`, `filepath`, `plugins`, `embeddedLanguageFormatting`,
`bracketSameLine`, `jsxSingleQuote`, `singleAttributePerLine`, `proseWrap`,
`htmlWhitespaceSensitivity` and `vueIndentScriptAndStyle`. In a jsfmt configuration file they
are errors, like any unknown key.

`rangeStart`, `rangeEnd` and `cursorOffset` are command-line flags only
(`-range-start`, `-range-end`, `-cursor-offset`), not configuration options.

Every other option has the same name, values, default and meaning.

### Pragmas

| | Prettier | jsfmt |
|---|---|---|
| `requirePragma` formats files with | `@format` or `@prettier` | `@format` only |
| `checkIgnorePragma` skips files with | `@noformat` or `@noprettier` | `@noformat` only |
| `insertPragma` inserts | `@format` | `@format` |

Both ignore pragmas in JSON files.

## Configuration files

| | Prettier | jsfmt |
|---|---|---|
| File names | `.prettierrc` (JSON or YAML), `.prettierrc.json`, `.json5`, `.yaml`, `.yml`, `.toml`, `.js`, `.mjs`, `.cjs`, `.ts`, `.mts`, `.cts`, `prettier.config.*`, the `prettier` key of `package.json` or `package.yaml` | `jsfmt.json5`, else `jsfmt.json` |
| Shared configs (a package name as the config) | yes | no |
| Which file applies | the nearest | the nearest; `jsfmt.json5` wins over `jsfmt.json` in the same directory, with a warning |
| `overrides` patterns | [micromatch](https://github.com/micromatch/micromatch) globs | [EditorConfig](https://spec.editorconfig.org/#glob-expressions) patterns |
| Unknown keys | a warning; the key is ignored | an error |
| Invalid values | an error | an error |
| Option flags | override configuration files (`--config-precedence cli-override`, the default) | always override configuration files |

`jsfmt -from-prettier -w` converts a Prettier config into a `jsfmt.json5`, as the README
describes, and copies `.prettierignore` to `.jsfmtignore`.

In `overrides`, a pattern without a `/` matches a file name in any directory and a pattern with
a `/` is relative to the configuration file's directory, in both. Patterns that use only `*`,
`**`, `?`, `[...]`, `[!...]` and `{a,b}` mean the same in both. jsfmt also has numeric ranges
such as `{1..10}`, and lacks micromatch's extensions, such as extglobs (`+(a|b)`, `!(a)`) and
POSIX classes (`[[:alpha:]]`).

### .editorconfig

Both map the same properties (`indent_style`, `indent_size`, `tab_width`, `max_line_length`,
`end_of_line`, `quote_type`) in the same way. They differ in which files they read:

- Prettier reads `.editorconfig` files up to the project root, the nearest directory with a
  `.git` or `.hg` directory, or one with `root = true`, whichever comes first.
- jsfmt reads them up to the first one with `root = true`, or the root of the file system,
  as the EditorConfig specification says. A `.editorconfig` above the repository is therefore
  read unless one inside it has `root = true`.

## Ignoring files

| | Prettier | jsfmt |
|---|---|---|
| Ignore file | `.prettierignore` | `.jsfmtignore` |
| Which ignore files are read | the `.gitignore` and `.prettierignore` in the working directory only (or the files given with `--ignore-path`) | every `.gitignore` and `.jsfmtignore` from the repository root down to each file's directory, and `.git/info/exclude`, as git reads them |
| Files named on the command line that `.gitignore` excludes | skipped, or written out unchanged when output goes to standard output | formatted |
| Files named on the command line that the tool's own ignore file excludes | skipped, or written out unchanged when output goes to standard output | the same |
| Standard input whose `--stdin-filepath`/`-stdin-path` `.gitignore` excludes | written out unchanged | formatted |
| Standard input whose path the tool's own ignore file excludes | written out unchanged | the same |
| Option to change or turn off | `--ignore-path` | `-no-gitignore` turns off `.gitignore`; `.jsfmtignore` cannot be turned off or renamed |

## Directory walks

| | Prettier | jsfmt |
|---|---|---|
| Files formatted | every file of a language Prettier knows | `.js`, `.mjs` and `.cjs`; with `-json`, the JSON files jsfmt knows |
| Directories skipped | `node_modules` (unless `--with-node-modules`), `.git`, `.sl`, `.svn`, `.hg`, `.jj` | `node_modules` and every directory whose name starts with a dot, such as `.github` and `.vscode` |

A directory named on the command line is walked even if its name starts with a dot.

## Command line

| Prettier | jsfmt |
|---|---|
| `prettier --write .` | `jsfmt -w .` |
| `prettier --check .` | `jsfmt -check .` |
| `prettier --list-different .` (`-l`) | `jsfmt -l .` |
| none | `jsfmt -d .`: print the changes as a unified diff |
| `--stdin-filepath path` | `-stdin-path path` |
| `--config path` | `-config path` |
| `--no-editorconfig` | `-no-editorconfig` |
| `--ignore-path path` | none |
| `--print-width 100` and other option flags | `-print-width 100`, in the same kebab case; Go's flags take one dash or two |
| `--no-semi`, `--no-bracket-spacing` | `-semi=false`, `-bracket-spacing=false` |
| `--experimental-ternaries` | `-ternary-style curious` |
| `--experimental-operator-position start` | `-operator-position start` |
| none | `-j n`: how many files to format at once |
| none | `-json`: include JSON files in directory walks |
| none | `-no-gitignore` |
| none | `-from-prettier`: convert a Prettier config into a `jsfmt.json5` |

Behavior that differs:

- **`-l` exit status.** Prettier's `--list-different` exits with status 1 if a file is not
  formatted. jsfmt's `-l` exits with status 0, like `gofmt -l`; `-check` sets the status.
- **`-check` output.** Prettier prints `[warn]` lines and a summary. jsfmt prints the name of
  each file that is not formatted, one per line, on standard output, and nothing else.
- **`-w` output.** Prettier prints each file name as it writes it. jsfmt prints nothing.
- **Several files without `-w`, `-l`, `-check` or `-d`.** Prettier prints every file's formatted
  contents, one after another. jsfmt refuses with an error, since the result cannot be split back
  into files.
- **Errors.** jsfmt prints syntax errors as `path:line:column: message`. The exit statuses are
  the same: 0, 1 for `-check` with unformatted files, 2 for errors.

`-cursor-offset` prints the new cursor offset on standard error, as Prettier's `--cursor-offset`
does.

## JSON

The formatting of each JSON language is the same as Prettier's, but jsfmt checks the input
more strictly. Prettier's `json` and `jsonc` parsers accept any JavaScript literal and print it
as written, which can write a file that is not JSON. jsfmt accepts only the JSON5 syntax that it
can turn into JSON:

| Input in a `.json` or `.jsonc` file | Prettier | jsfmt |
|---|---|---|
| comments, trailing commas | kept, or removed as the options say | the same |
| `'single'` quotes, unquoted keys | double-quoted | the same |
| `.5`, `5.` | `0.5`, `5` | the same |
| `0x1F`, `Infinity`, `NaN`, `+1`, `1_000` | printed as written | an error |
| `"\x41"`, a line continuation in a string | printed as written | an error |

In strict JSON files (`package.json`, `package-lock.json`, `composer.json`), Prettier also
prints `.5` and `0x1F` as written; jsfmt accepts only JSON.

Both accept a file of comments only in JSONC, and reject one in JSON and JSON5.

## Range formatting

jsfmt widens a range the way Prettier does: to the statements that its ends touch, or, in JSON,
to the innermost value that holds both ends. One case differs. When a range starts in the first
statement and ends in the last one, without covering the whole file, Prettier formats the whole
file and leaves out its final newline. jsfmt formats the same statements and keeps the newline.

## Safety check

jsfmt parses every result and compares it with the input: the program or JSON value must be the
same, apart from what formatting may change, and every comment must be kept. If not, it reports
an `internal error` and leaves the file unchanged. Prettier does this only with `--debug-check`.

## Programming interface

Prettier is used from JavaScript; jsfmt from Go, through the packages `jsfmt` (`Format`,
`FormatRequest`), `config` (`Resolver`, the equivalent of `resolveConfig`), `batch` and `cli`.
In place of Prettier's `getFileInfo`, `jsfmt.LanguageOf` gives a file's language and
`batch.IsIgnored` whether `.jsfmtignore` files exclude it. In place of `clearConfigCache`, the
`Resolver` caches what it reads, and its `Reset` method clears the cache. There is no equivalent
of `getSupportInfo`.
