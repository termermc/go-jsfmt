// Package cli is the jsfmt command. cmd/jsfmt only calls Main; programs can embed the command
// the same way.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"pkg.termer.net/jsfmt"
	"pkg.termer.net/jsfmt/batch"
	"pkg.termer.net/jsfmt/config"
	"pkg.termer.net/jsfmt/internal/diff"
)

// Exit statuses of Main.
const (
	ExitOK        = 0 // success
	ExitUnchanged = 1 // with -check: some files are not formatted
	ExitError     = 2 // invalid usage, or an error with a file
)

const usage = `usage: jsfmt [flags] [path ...]

jsfmt formats JavaScript and JSON files. Paths can be files or directories; directories are
walked for .js, .mjs and .cjs files (and JSON, JSONC and JSON5 files with -json), skipping
node_modules, directories whose names start with a dot, and what .gitignore files exclude.
Paths named are formatted even if .gitignore files exclude them, in the language their name
implies, or else as JavaScript. With no paths, it formats standard input, as JavaScript unless
-stdin-path names another language.

Files and directories that .jsfmtignore files exclude are never formatted, even when named; a
file or standard input (by its -stdin-path) that is written to standard output is written out
unchanged. .jsfmtignore files have the
syntax of .gitignore files, and apply the same way, from the repository root down.

Without -w, -l, -check or -d, the formatted output is written to standard output, which needs a
single file or standard input. With -d, the changes are written as a unified diff instead, in
place of the file names of -l and -check; -check still sets the exit status.

Options come from .editorconfig files, then the nearest jsfmt.json5 or jsfmt.json, then option
flags.

jsfmt -from-prettier [-w] [dir | file] converts a Prettier config into a jsfmt.json5: the one
Prettier would use in dir (default: the current directory), or the file named. It prints the
result, or with -w writes it next to the Prettier config and copies .prettierignore to
.jsfmtignore. It never replaces an existing file. What jsfmt cannot express is reported as
warnings.

Flags:
`

// Main runs the jsfmt command with the arguments args (without the program name) and returns its
// exit status.
func Main(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	c := command{stdin: stdin, stdout: stdout, stderr: stderr}
	fs := flag.NewFlagSet("jsfmt", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(stderr, usage)
		fs.PrintDefaults()
	}
	fs.BoolVar(&c.write, "w", false, "write the result to each file instead of standard output")
	fs.BoolVar(&c.list, "l", false, "list files whose formatting differs")
	fs.BoolVar(&c.check, "check", false, "list files whose formatting differs, and exit with status 1 if there are any")
	fs.BoolVar(&c.diff, "d", false, "print the changes as a unified diff instead of the formatted output")
	fs.StringVar(&c.resolver.ConfigFile, "config", "", "use this `jsfmt.json` or jsfmt.json5 for every file instead of the nearest one")
	fs.BoolVar(&c.resolver.IgnoreEditorConfig, "no-editorconfig", false, "ignore .editorconfig files")
	fs.BoolVar(&c.fromPrettier, "from-prettier", false, "convert the Prettier config in a directory (default .), or the one named, into a jsfmt.json5; with -w, write it there")
	fs.BoolVar(&c.json, "json", false, "in directories, also format JSON, JSONC and JSON5 files")
	fs.BoolVar(&c.noGitignore, "no-gitignore", false, "in directories, also format files that .gitignore files exclude")
	fs.StringVar(&c.stdinPath, "stdin-path", "", "the `path` standard input is treated as for finding its options")
	fs.Var(optionalInt{&c.rangeStart}, "range-start", "format only from this byte `offset` (single input only)")
	fs.Var(optionalInt{&c.rangeEnd}, "range-end", "format only up to this byte `offset` (single input only)")
	fs.Var(optionalInt{&c.cursor}, "cursor-offset", "print where this byte `offset` moves to on standard error (single input, not with -w)")
	fs.IntVar(&c.workers, "j", 0, "number of files to format at once (default: the number of CPUs)")
	c.resolver.Settings.RegisterFlags(fs)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return ExitOK
		}
		return ExitError
	}
	c.paths = fs.Args()
	if err := c.validate(); err != nil {
		fmt.Fprintf(stderr, "jsfmt: %v\n", err)
		return ExitError
	}
	return c.run(ctx)
}

type command struct {
	stdin          io.Reader
	stdout, stderr io.Writer

	write, list, check   bool
	diff                 bool
	stdinPath            string
	rangeStart, rangeEnd *int
	cursor               *int
	workers              int
	noGitignore          bool
	json                 bool
	fromPrettier         bool
	paths                []string
	resolver             config.ResolverOptions
}

func (c *command) validate() error {
	if c.fromPrettier {
		switch {
		case len(c.paths) > 1:
			return errors.New("-from-prettier takes one directory or Prettier config file")
		case c.list || c.check || c.diff || c.rangeStart != nil || c.rangeEnd != nil || c.cursor != nil ||
			c.stdinPath != "" || c.resolver.ConfigFile != "" || c.resolver.Settings != (config.Settings{}):
			return errors.New("-from-prettier can only be used with -w")
		}
		return nil
	}
	single := len(c.paths) == 0
	if len(c.paths) == 1 {
		info, err := os.Stat(c.paths[0])
		single = err == nil && !info.IsDir()
	}
	switch {
	case c.write && len(c.paths) == 0:
		return errors.New("-w needs paths; it cannot write to standard input")
	case (c.rangeStart != nil || c.rangeEnd != nil || c.cursor != nil) && !single:
		return errors.New("-range-start, -range-end and -cursor-offset need a single file or standard input")
	case c.cursor != nil && c.write:
		return errors.New("-cursor-offset cannot be used with -w")
	case !c.write && !c.list && !c.check && !c.diff && !single:
		return errors.New("several files or a directory cannot be written to standard output; use -w, -l, -check or -d")
	case c.stdinPath != "" && len(c.paths) > 0:
		return errors.New("-stdin-path is only used with standard input")
	}
	return nil
}

func (c *command) run(ctx context.Context) int {
	if c.fromPrettier {
		return c.runFromPrettier()
	}
	c.resolver.Warn = func(err error) {
		fmt.Fprintf(c.stderr, "jsfmt: warning: %v\n", err)
	}
	resolver, err := config.NewResolver(c.resolver)
	if err != nil {
		fmt.Fprintf(c.stderr, "jsfmt: invalid option flags: %v\n", err)
		return ExitError
	}

	// Output to standard output is for a single input, which validate checks.
	toStdout := !c.write && !c.list && !c.check && !c.diff
	if len(c.paths) == 0 || toStdout || c.rangeStart != nil || c.rangeEnd != nil || c.cursor != nil {
		return c.runSingle(resolver)
	}

	failed := false
	summary, err := batch.Run(ctx, c.paths, batch.Options{
		Resolver:        resolver,
		Workers:         c.workers,
		Write:           c.write,
		IgnoreGitignore: c.noGitignore,
		JSON:            c.json,
		OnResult: func(r batch.FileResult) {
			if r.Err != nil {
				c.printError(r.Path, r.Err)
			} else if err := c.show(r.Path, r.Source, r.Result); err != nil {
				c.printError("", err)
				failed = true
			}
		},
	})
	if err != nil {
		fmt.Fprintf(c.stderr, "jsfmt: %v\n", err)
		return ExitError
	}
	switch {
	case summary.Errors > 0 || failed:
		return ExitError
	case c.check && summary.Changed > 0:
		return ExitUnchanged
	}
	return ExitOK
}

// runSingle formats standard input or a single file, with a range or a cursor if given.
func (c *command) runSingle(resolver *config.Resolver) int {
	name := "<standard input>"
	path := c.stdinPath
	var src []byte
	var err error
	if len(c.paths) == 0 {
		if path == "" {
			path = filepath.Join(".", "stdin.js")
		}
		src, err = io.ReadAll(c.stdin)
	} else {
		name, path = c.paths[0], c.paths[0]
		src, err = os.ReadFile(path)
	}
	if err != nil {
		c.printError(name, err)
		return ExitError
	}

	res, err := c.formatSingle(resolver, src, path)
	if err != nil {
		c.printError(name, err)
		return ExitError
	}

	if c.write && res.Changed {
		info, err := os.Stat(path)
		if err == nil {
			err = os.WriteFile(path, res.Output, info.Mode().Perm())
		}
		if err != nil {
			c.printError(name, err)
			return ExitError
		}
	}
	if err := c.show(name, src, res); err != nil {
		c.printError("", err)
		return ExitError
	}
	if c.cursor != nil {
		fmt.Fprintln(c.stderr, res.Cursor)
	}
	if c.check && res.Changed {
		return ExitUnchanged
	}
	return ExitOK
}

// formatSingle formats src, from the file at path, with a range or a cursor if given. A file
// that .jsfmtignore files exclude is left as is.
func (c *command) formatSingle(resolver *config.Resolver, src []byte, path string) (jsfmt.Result, error) {
	cursor := -1
	if c.cursor != nil {
		cursor = *c.cursor
	}
	if batch.IsIgnored(path) {
		return jsfmt.Result{Output: src, Cursor: cursor}, nil
	}
	opts, err := resolver.Resolve(path)
	if err != nil {
		return jsfmt.Result{}, err
	}
	lang := jsfmt.LanguageOf(path)
	if lang == "" {
		lang = jsfmt.JavaScript
	}
	req := jsfmt.Request{Source: src, Options: opts, Language: lang, Cursor: cursor}
	if c.rangeStart != nil || c.rangeEnd != nil {
		req.Range = &jsfmt.Range{Start: 0, End: len(src)}
		if c.rangeStart != nil {
			req.Range.Start = *c.rangeStart
		}
		if c.rangeEnd != nil {
			req.Range.End = min(*c.rangeEnd, len(src))
		}
	}
	return jsfmt.FormatRequest(req)
}

// show writes what the output flags ask for about the file name, whose source src formats to
// res: a diff, its name if it changed, or the formatted output.
func (c *command) show(name string, src []byte, res jsfmt.Result) error {
	var err error
	switch {
	case c.diff:
		if res.Changed {
			_, err = c.stdout.Write(diff.Unified(name+".orig", name, src, res.Output))
		}
	case c.list || c.check:
		if res.Changed {
			_, err = fmt.Fprintln(c.stdout, name)
		}
	case !c.write:
		_, err = c.stdout.Write(res.Output)
	}
	return err
}

func (c *command) printError(name string, err error) {
	if name == "" {
		fmt.Fprintf(c.stderr, "jsfmt: %v\n", err)
		return
	}
	var serr *jsfmt.SyntaxError
	if errors.As(err, &serr) {
		fmt.Fprintf(c.stderr, "%s:%v\n", name, err)
		return
	}
	var perr *os.PathError
	if errors.As(err, &perr) {
		fmt.Fprintf(c.stderr, "jsfmt: %v\n", err)
		return
	}
	fmt.Fprintf(c.stderr, "%s: %v\n", name, err)
}

// optionalInt is a flag that is nil until given.
type optionalInt struct{ p **int }

func (f optionalInt) String() string {
	if f.p == nil || *f.p == nil {
		return ""
	}
	return strconv.Itoa(**f.p)
}

func (f optionalInt) Set(s string) error {
	n, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	*f.p = &n
	return nil
}
