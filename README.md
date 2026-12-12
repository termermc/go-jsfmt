# jsfmt

`jsfmt` is a JavaScript formatter written in Go, à la [Prettier](https://prettier.io).

It is designed as a mostly-compatible alternative to Prettier for Go projects that serve frontend JavaScript but don't 
want to use Node.js.

It supports almost all Prettier options and can convert most Prettier configs automatically.
See [docs/prettier.md](docs/prettier.md) to learn the differences between `jsfmt` and Prettier.

You can even [convert your Prettier config](#converting-a-prettier-config) automatically.

## TL;DR for Prettier Users

Install `jsfmt` in your Go project:

```sh
go get -u tool pkg.termer.net/jsfmt/cmd/jsfmt
```

If you already use Prettier with `prettier.config.mjs`:

```javascript
export default /** @type {import('prettier').Config} */ ({
	trailingComma: 'all',
	tabWidth: 4,
	useTabs: true,
	semi: false,
	singleQuote: true,
	endOfLine: 'lf',
})
```

Then convert it to `jsfmt.json5` automatically:

```sh
go tool jsfmt -from-prettier prettier.config.mjs > jsfmt.json5
```

And now you have:

```json5
{
  $schema: "https://pkg.termer.net/jsfmt/jsfmt.schema.json", 
  trailingComma: "all",
  tabWidth: 4,
  useTabs: true,
  semi: false,
  singleQuote: true,
  endOfLine: "lf",
}
```

Finally, run `go tool jsfmt -w .` to format all JS and JSON files in the current directory and its subdirectories.

## Installing

The best way to install `jsfmt` is as a Go 1.24 tool in a project:

```sh
go get -tool pkg.termer.net/jsfmt/cmd/jsfmt

# Call it
go tool jsfmt -w .
```

You can also install it globally:

```sh
go install pkg.termer.net/jsfmt/cmd/jsfmt@latest

# Call it
jsfmt -w .
```

## Using the command

```sh
jsfmt -w .                # format every .js, .mjs and .cjs file below the current directory
jsfmt -w -json .          # the same, and JSON, JSONC and JSON5 files
jsfmt -check .            # list the files that are not formatted; exit with status 1 if any
jsfmt -d .                # print the changes formatting would make, as a unified diff
jsfmt -l src              # list the files that are not formatted
jsfmt app.js              # print app.js formatted
jsfmt < app.js            # format standard input
jsfmt -stdin-path src/settings.jsonc < settings.jsonc
```

Paths can be files or directories.

- **Directories** are walked for `.js`, `.mjs` and `.cjs` files, and with `-json` for the JSON files listed under
  [JSON](#json). A walk skips `node_modules`, directories whose names start with a dot, and what `.gitignore` and
  `.jsfmtignore` files exclude (see [Ignoring files](#ignoring-files)).
- **Files named** are formatted whatever their extension: in the language their name implies, or else as JavaScript.
- **Standard input** is used when no paths are given. It is JavaScript unless `-stdin-path` names a file of another
  language; `-stdin-path` also decides which configuration applies.

What jsfmt does with the result:

| Flags | Result |
|---|---|
| none | the formatted output is written to standard output (single file or standard input only) |
| `-w` | each file whose formatting changes is rewritten; nothing is printed |
| `-l` | the names of the files whose formatting changes are printed |
| `-check` | as `-l`, and the exit status is 1 if any file is not formatted |
| `-d` | the changes are printed as a unified diff, in place of the names of `-l` and `-check`; combine with `-check` for the exit status, or with `-w` to write as well |

The exit status is 0 on success, 1 with `-check` if some files are not formatted, and 2 for invalid usage or an error
with any file, such as a syntax error. Errors are printed as `path:line:column: message`.

Other flags:

| Flag | Meaning |
|---|---|
| `-config file` | use this `jsfmt.json5` or `jsfmt.json` for every file instead of the nearest one |
| `-from-prettier` | convert a Prettier config into a `jsfmt.json5`; see [Converting a Prettier config](#converting-a-prettier-config) |
| `-no-editorconfig` | ignore `.editorconfig` files |
| `-no-gitignore` | in directories, also format files that `.gitignore` files exclude |
| `-json` | in directories, also format JSON, JSONC and JSON5 files |
| `-stdin-path path` | the path standard input stands for |
| `-range-start offset`, `-range-end offset` | format only the statements (or, in JSON, the value) that this range of bytes touches; single input only |
| `-cursor-offset offset` | print on standard error where this byte offset of the input is in the output; single input only, not with `-w` |
| `-j n` | format at most `n` files at once (default: the number of CPUs) |

Each formatting option also has a flag, named as the option in kebab case: `-print-width 100`, `-single-quote`,
`-semi=false`, `-trailing-comma es5`. Flags override every configuration file.
Run `jsfmt -h` for the full list.

## Options

| Option | Values | Default | Meaning |
|---|---|---|---|
| `printWidth` | integer | `80` | the line length to keep lines within |
| `tabWidth` | integer | `2` | spaces per indentation level |
| `useTabs` | boolean | `false` | indent with tabs |
| `endOfLine` | `lf`, `crlf`, `cr`, `auto` | `lf` | the line ending to write; `auto` keeps the one the file's first line has |
| `singleQuote` | boolean | `false` | prefer single quotes for strings |
| `bracketSpacing` | boolean | `true` | spaces inside object braces: `{ a }` |
| `objectWrap` | `preserve`, `collapse` | `preserve` | `preserve` keeps an object on several lines if its first property starts on a new line |
| `semi` | boolean | `true` | semicolons at the ends of statements |
| `arrowParens` | `always`, `avoid` | `always` | parentheses around a sole arrow function parameter |
| `trailingComma` | `all`, `es5`, `none` | `all` | trailing commas in lists broken over several lines |
| `quoteProps` | `as-needed`, `consistent`, `preserve` | `as-needed` | when to quote property names |
| `ternaryStyle` | `indented`, `curious` | `indented` | the layout of ternaries broken over several lines; `curious` is Prettier's experimental ternaries |
| `operatorPosition` | `end`, `start` | `end` | where binary operators go when an expression is broken |
| `requirePragma` | boolean | `false` | only format files that have an `@format` pragma |
| `insertPragma` | boolean | `false` | insert an `@format` pragma into the files formatted |
| `checkIgnorePragma` | boolean | `false` | leave files that have an `@noformat` pragma as they are |

The options mean what Prettier's options of the same names mean, except where
[docs/prettier.md](docs/prettier.md#options) says otherwise.

A pragma is a word in the first comment of a file, if it is a block comment (after an optional shebang line):

```js
/**
 * @format
 */
```

## Configuration

Each file's options come from these sources, each overriding the ones before it:

1. the defaults above;
2. `.editorconfig` files, unless `-no-editorconfig` is given;
3. the nearest `jsfmt.json5` or `jsfmt.json`;
4. the `overrides` of that file whose patterns match the file, in order;
5. option flags.

### jsfmt.json5 and jsfmt.json

jsfmt uses the configuration file nearest to each file: the one in its directory, or else in the nearest parent
directory that has one. Files further up are not merged in. `jsfmt.json5` is read as [JSON5](https://json5.org), so it
can have comments; in a directory that has both, `jsfmt.json5` is used, and jsfmt warns that `jsfmt.json` is ignored.

```json5
{
  $schema: "https://pkg.termer.net/jsfmt/jsfmt.schema.json",
  printWidth: 100,
  singleQuote: true,
  overrides: [
    // Generated files keep long lines.
    { files: "*.gen.js", options: { printWidth: 200 } },
    { files: ["static/**/*.js"], excludeFiles: "static/vendor/**", options: { semi: false } },
    // No trailing commas in JSONC, for tools that do not accept them.
    { files: "*.jsonc", options: { trailingComma: "none" } },
  ],
}
```

`files` and `excludeFiles` take a pattern or a list of patterns, in the syntax of `.editorconfig` section names:
`*`, `**`, `?`, `[abc]`, `[!abc]`, `{a,b}` and numeric ranges such as `{1..10}`. A pattern without a `/` matches a file
name in any directory; a pattern with a `/` is matched against the path relative to the directory of the configuration
file.

### Converting a Prettier config

`jsfmt -from-prettier` converts the Prettier config of a project into a `jsfmt.json5`:

```sh
jsfmt -from-prettier          # print the jsfmt.json5 for the Prettier config in this directory
jsfmt -from-prettier -w       # write it next to the Prettier config
jsfmt -from-prettier -w web   # the same for the Prettier config in web/
jsfmt -from-prettier .prettierrc.mjs   # convert this file
```

- **What it reads.** In a directory, it finds the config Prettier would use there, in Prettier's
  order: the `prettier` key of `package.json`, `.prettierrc` (if it is JSON), `.prettierrc.json`,
  `.prettierrc.json5`, and the JavaScript configs (`.prettierrc.js`, `prettier.config.mjs` and
  the other `.js`, `.mjs` and `.cjs` forms). Parent directories are not searched. A JavaScript
  config is read without being run: its exported value must be written out with literals,
  arrays, objects, spreads of those, and names of top-level declarations. YAML, TOML and
  TypeScript configs, and configs that name a shared config package, are reported as
  unsupported.
- **What it writes.** The options the Prettier config sets, in the same order, with their
  comments. `experimentalTernaries` and `experimentalOperatorPosition` become `ternaryStyle` and
  `operatorPosition`.
- **Warnings.** Whatever has no jsfmt counterpart is left out with a warning, with its line and
  column: options such as `plugins` and `proseWrap`, and overrides only for files jsfmt does not
  format, such as `*.md`.
- **The ignore file.** With `-w`, a `.prettierignore` next to the config is copied to
  `.jsfmtignore`, which has the same syntax.
- **Nothing is replaced.** With `-w`, jsfmt refuses if `jsfmt.json5` or `jsfmt.json` already
  exists there, and does not copy `.prettierignore` over an existing `.jsfmtignore`.

The result is checked to be a valid jsfmt configuration before it is printed or written.

### .editorconfig

jsfmt reads `.editorconfig` files from a file's directory up to the first one with `root = true`, or the root of the
file system, following the [EditorConfig](https://editorconfig.org) specification. Like Prettier, it maps these
properties:

| Property | Option |
|---|---|
| `indent_style` | `useTabs` |
| `indent_size`, `tab_width` | `tabWidth` |
| `max_line_length` | `printWidth`; `off` means no limit |
| `end_of_line` | `endOfLine` |
| `quote_type` | `singleQuote` |

## Ignoring files

A directory walk skips what `.gitignore` files exclude, following git's rules: the `.gitignore` files from the
repository root down to each directory apply, and so does `.git/info/exclude`.
The global excludes file is not read. Files named on the command line are formatted even if `.gitignore` excludes them.
`-no-gitignore` turns this off.

`.jsfmtignore` files list files that are in the repository but should not be formatted, such as vendored or generated
code:

```gitignore
static/vendor/
*.min.js
!static/vendor/ours.min.js
```

They have the syntax of `.gitignore` files and apply the same way: every `.jsfmtignore` from the repository root down to
a file's directory, with patterns relative to the directory of their file. Outside a git repository, those from the root
of the file system down apply. Unlike `.gitignore`, they also apply to files and directories named on the command line,
which jsfmt then skips without a message, or writes out unchanged when its output goes to standard output, and to
standard input with `-stdin-path`, which is written out unchanged. That way an editor that formats a file on save leaves
an ignored file alone.

## JSON

jsfmt formats JSON files in four ways, chosen by the file name:

| Language | Files | Formatting |
|---|---|---|
| JSON | `.json`, and files such as `.babelrc`, `.jshintrc`, `tsconfig.json`, `.webmanifest`, `.geojson` | keys and strings in double quotes, no trailing commas, comments kept |
| JSONC | `.jsonc`, VS Code and Sublime Text settings files such as `.code-workspace` | as JSON, but trailing commas follow `trailingComma` |
| JSON5 | `.json5` | as a JavaScript object: keys unquoted where possible (`quoteProps`), strings and trailing commas following the options |
| strict JSON | `package.json`, `package-lock.json`, `composer.json`, `.importmap` | as `JSON.stringify(value, null, 2)` writes it: every non-empty object and array is broken, one entry per line; comments are an error |

Notes:

- **Trailing commas in JSONC.** As in Prettier, `trailingComma` defaults to `all`, so JSONC files
  get trailing commas in lists broken over several lines. Some tools that read JSONC do not accept
  them; an override with `trailingComma: "none"` for `*.jsonc` removes them.
- **What JSON files accept.** JSON and JSONC files may use the JSON5 syntax that jsfmt can turn
  into JSON: comments, single-quoted strings, unquoted keys, trailing commas, and numbers such as
  `.5` and `5.`, which are written as `"..."`, `0.5` and `5`. JSON5 syntax that has no JSON form,
  such as `0x1F`, `Infinity`, `NaN`, a leading `+`, `\x` escapes and line continuations in
  strings, is an error. Strict JSON files accept only JSON.
- **A file of comments only** is accepted in JSONC, and is an error in other JSON files.
- **Pragmas** do not apply to JSON, as in Prettier: `requirePragma`, `insertPragma` and `checkIgnorePragma` are
  ignored for JSON files.
- **Walks.** Directory walks include JSON files only with `-json`. Lock files other than
  `package-lock.json`, such as `composer.lock`, are never formatted.

## Safety check

After formatting a file, jsfmt parses the result and compares it with the original: the program
(or JSON value) must be the same, apart from what formatting may change, such as quotes,
parentheses and the spelling of numbers, and every comment must be kept. If not, jsfmt reports an `internal error` for
that file and does not write it. Such an error is a bug in jsfmt.

## Using jsfmt from Go

```go
import "pkg.termer.net/jsfmt"

out, err := jsfmt.Format(src, jsfmt.DefaultOptions())
```

- `jsfmt.FormatRequest` formats with a language (`jsfmt.LanguageOf(path)` finds it from a file
  name), a range and a cursor, and reports whether the output changed and whether a pragma
  skipped the file. A syntax error is a `*jsfmt.SyntaxError`, with its line and column.
- `config.Resolver` (package `pkg.termer.net/jsfmt/config`) finds each file's options from
  `.editorconfig` and `jsfmt.json5`/`jsfmt.json` files, as the command does, and caches what it
  reads.
- `batch.Run` (package `pkg.termer.net/jsfmt/batch`) formats files and directory trees in
  parallel, as the command does, and reports each file's result through a callback.
- `cli.Main` (package `pkg.termer.net/jsfmt/cli`) is the command itself.

The formatting functions are safe to call from several goroutines at once.

## Development

```sh
go list ./... | grep -v 'prettierconfig\|json5' | xargs go test
```

The golden tests in `testdata/golden` format each input with each option set of `variants.json` and compare the result
with the `.golden` file Prettier wrote. To write the `.golden` files again, after adding an input or an option set, with
Prettier installed in some `node_modules`:

```sh
node testdata/golden/update.mjs path/to/node_modules/prettier
```

Node and Prettier are only needed for that: jsfmt never runs them.

The end-to-end test in `cmd/jsfmt` builds the command and runs it in a project with every kind of file it reads
(configuration, `.editorconfig`, ignore files, JavaScript and JSON), checking its output, exit statuses and the files it
writes. `go test -short` skips it.

Code taken from other projects is listed, with its changes, in [internal/VENDORED.md](internal/VENDORED.md).
