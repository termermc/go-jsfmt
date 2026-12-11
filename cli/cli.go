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
)

// Exit statuses of Main.
const (
	ExitOK        = 0 // success
	ExitUnchanged = 1 // with -check: some files are not formatted
	ExitError     = 2 // invalid usage, or an error with a file
)

const usage = `usage: jsfmt [flags] [path ...]

jsfmt formats JavaScript files. Paths can be files or directories; directories are walked
for .js, .mjs and .cjs files, skipping node_modules, directories whose names start with a dot,
and what .gitignore files exclude. Paths named are always formatted. With no paths, it formats
standard input.

Without -w, -l or -check, the formatted output is written to standard output, which needs a
single file or standard input.

Options come from .editorconfig files, then the nearest jsfmt.json or jsfmt.json5, then option flags.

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
	fs.StringVar(&c.resolver.ConfigFile, "config", "", "use this `jsfmt.json` or jsfmt.json5 for every file instead of the nearest one")
	fs.BoolVar(&c.resolver.IgnoreEditorConfig, "no-editorconfig", false, "ignore .editorconfig files")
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
	stdinPath            string
	rangeStart, rangeEnd *int
	cursor               *int
	workers              int
	noGitignore          bool
	paths                []string
	resolver             config.ResolverOptions
}

func (c *command) validate() error {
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
	case !c.write && !c.list && !c.check && !single:
		return errors.New("several files or a directory cannot be written to standard output; use -w, -l or -check")
	case c.stdinPath != "" && len(c.paths) > 0:
		return errors.New("-stdin-path is only used with standard input")
	}
	return nil
}

func (c *command) run(ctx context.Context) int {
	c.resolver.Warn = func(err error) {
		fmt.Fprintf(c.stderr, "jsfmt: warning: %v\n", err)
	}
	resolver, err := config.NewResolver(c.resolver)
	if err != nil {
		fmt.Fprintf(c.stderr, "jsfmt: invalid option flags: %v\n", err)
		return ExitError
	}

	if len(c.paths) == 0 || c.rangeStart != nil || c.rangeEnd != nil || c.cursor != nil {
		return c.runSingle(resolver)
	}

	failed := false
	summary, err := batch.Run(ctx, c.paths, batch.Options{
		Resolver:        resolver,
		Workers:         c.workers,
		Write:           c.write,
		IgnoreGitignore: c.noGitignore,
		OnResult: func(r batch.FileResult) {
			switch {
			case r.Err != nil:
				c.printError(r.Path, r.Err)
			case c.list || c.check:
				if r.Result.Changed {
					fmt.Fprintln(c.stdout, r.Path)
				}
			case !c.write:
				if _, err := c.stdout.Write(r.Result.Output); err != nil {
					c.printError("", err)
					failed = true
				}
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

	opts, err := resolver.Resolve(path)
	if err != nil {
		c.printError(name, err)
		return ExitError
	}
	req := jsfmt.Request{Source: src, Options: opts, Cursor: -1}
	if c.rangeStart != nil || c.rangeEnd != nil {
		req.Range = &jsfmt.Range{Start: 0, End: len(src)}
		if c.rangeStart != nil {
			req.Range.Start = *c.rangeStart
		}
		if c.rangeEnd != nil {
			req.Range.End = min(*c.rangeEnd, len(src))
		}
	}
	if c.cursor != nil {
		req.Cursor = *c.cursor
	}
	res, err := jsfmt.FormatRequest(req)
	if err != nil {
		c.printError(name, err)
		return ExitError
	}

	switch {
	case c.list || c.check:
		if res.Changed {
			fmt.Fprintln(c.stdout, name)
		}
	case c.write:
		if res.Changed {
			info, err := os.Stat(path)
			if err == nil {
				err = os.WriteFile(path, res.Output, info.Mode().Perm())
			}
			if err != nil {
				c.printError(name, err)
				return ExitError
			}
		}
	default:
		if _, err := c.stdout.Write(res.Output); err != nil {
			c.printError("", err)
			return ExitError
		}
	}
	if c.cursor != nil {
		fmt.Fprintln(c.stderr, res.Cursor)
	}
	if c.check && res.Changed {
		return ExitUnchanged
	}
	return ExitOK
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
