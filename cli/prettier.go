package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"pkg.termer.net/jsfmt/batch"
	"pkg.termer.net/jsfmt/config"
	"pkg.termer.net/jsfmt/internal/json5"
	"pkg.termer.net/jsfmt/internal/prettierconfig"
)

// prettierIgnoreName is the name of Prettier's ignore file, which has the syntax of .jsfmtignore.
const prettierIgnoreName = ".prettierignore"

// runFromPrettier converts the Prettier config in a directory, or the Prettier config file named,
// into a jsfmt.json5: written to standard output, or with -w next to the Prettier config, with
// its .prettierignore copied to .jsfmtignore.
func (c *command) runFromPrettier() int {
	target := "."
	if len(c.paths) == 1 {
		target = c.paths[0]
	}
	info, err := os.Stat(target)
	if err != nil {
		c.printError("", err)
		return ExitError
	}
	src := target
	if info.IsDir() {
		src, err = prettierconfig.Find(target)
		if errors.Is(err, prettierconfig.ErrNotFound) {
			fmt.Fprintf(c.stderr, "jsfmt: no Prettier config in %s (parent directories are not searched)\n", target)
			return ExitError
		} else if err != nil {
			c.printError("", err)
			return ExitError
		}
	}

	dir := filepath.Dir(src)
	if c.write {
		// Write nothing if a jsfmt configuration is already there: neither file may be replaced,
		// and a new jsfmt.json5 would hide a jsfmt.json.
		for _, name := range []string{config.FileNameJSON5, config.FileName} {
			existing := filepath.Join(dir, name)
			if _, err := os.Stat(existing); err == nil {
				fmt.Fprintf(c.stderr, "jsfmt: %s exists; remove it first to convert %s\n", existing, src)
				return ExitError
			}
		}
	}

	res, err := prettierconfig.ConvertFile(src, prettierconfig.JSON5)
	if err != nil {
		c.printError("", err)
		return ExitError
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(c.stderr, "jsfmt: warning: %s\n", w)
	}
	// The result must be a configuration jsfmt reads.
	data, err := json5.ToJSON(res.Data)
	if err == nil {
		_, err = config.ParseFile(data)
	}
	if err != nil {
		fmt.Fprintf(c.stderr, "jsfmt: internal error: the converted configuration is invalid: %v\n", err)
		return ExitError
	}

	ignore := filepath.Join(dir, prettierIgnoreName)
	_, err = os.Stat(ignore)
	hasIgnore := err == nil

	if !c.write {
		if _, err := c.stdout.Write(res.Data); err != nil {
			c.printError("", err)
			return ExitError
		}
		if hasIgnore {
			fmt.Fprintf(c.stderr, "jsfmt: %s has the syntax of %s; -w copies it\n", ignore, batch.IgnoreFileName)
		}
		return ExitOK
	}

	out := filepath.Join(dir, config.FileNameJSON5)
	if err := writeNew(out, res.Data); err != nil {
		c.printError("", err)
		return ExitError
	}
	fmt.Fprintf(c.stderr, "jsfmt: wrote %s from %s\n", out, src)

	if hasIgnore {
		jsfmtIgnore := filepath.Join(dir, batch.IgnoreFileName)
		data, err := os.ReadFile(ignore)
		if err == nil {
			err = writeNew(jsfmtIgnore, data)
		}
		switch {
		case errors.Is(err, fs.ErrExist):
			fmt.Fprintf(c.stderr, "jsfmt: %s exists; %s was not copied\n", jsfmtIgnore, ignore)
		case err != nil:
			c.printError("", err)
			return ExitError
		default:
			fmt.Fprintf(c.stderr, "jsfmt: wrote %s from %s\n", jsfmtIgnore, ignore)
		}
	}
	return ExitOK
}

// writeNew writes a file that must not exist yet.
func writeNew(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
