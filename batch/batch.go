// Package batch formats many files in parallel.
//
// Each file is formatted on one goroutine; files are spread over a pool of workers, one per
// available CPU by default. The result for each file depends only on that file and its
// configuration, so the output is deterministic even though the order files finish in is not.
package batch

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"pkg.termer.net/jsfmt"
	"pkg.termer.net/jsfmt/config"
	"pkg.termer.net/jsfmt/internal/gitignore"
)

// DefaultExtensions are the extensions of the files that Run formats in directories.
var DefaultExtensions = []string{".js", ".mjs", ".cjs"}

// Options configure Run.
type Options struct {
	// Resolver finds each file's options. Required.
	Resolver *config.Resolver

	// Workers is the number of files formatted at once. If it is not positive, it is
	// runtime.GOMAXPROCS(0), the number of CPUs available.
	Workers int

	// Write writes formatted output back to files that changed.
	Write bool

	// Extensions are the extensions of the JavaScript files to format in directories. If nil,
	// it is DefaultExtensions. Files given by path are formatted whatever their extension, in
	// the language jsfmt.LanguageOf finds, or else as JavaScript.
	Extensions []string

	// JSON also formats the JSON, JSONC and JSON5 files found in directories, by the names and
	// extensions jsfmt.LanguageOf knows.
	JSON bool

	// SkipDir reports whether to skip a directory found while walking. If nil, directories named
	// node_modules or starting with a dot are skipped. Directories given by path are never skipped.
	SkipDir func(path string, d fs.DirEntry) bool

	// IgnoreGitignore formats the files and walks the directories that .gitignore files
	// exclude. By default they are skipped when found while walking, following git's rules.
	// Paths given are formatted or walked either way.
	IgnoreGitignore bool

	// OnResult is called with the result of each file, in no particular order. Calls are not
	// concurrent: OnResult does not need to synchronize.
	OnResult func(FileResult)
}

// FileResult is the result of formatting one file.
type FileResult struct {
	Path    string        // as given or found by walking
	Source  []byte        // the file's content, if it was read
	Options jsfmt.Options // the options it was formatted with, if they were resolved
	Result  jsfmt.Result  // the formatted output, if Err is nil
	Written bool          // whether the output was written to the file
	Err     error         // the first error, from reading, resolving, formatting or writing
}

// Summary counts the files of a Run.
type Summary struct {
	Files   int // files processed
	Changed int // files whose formatting changed (and were written, if Options.Write)
	Skipped int // files skipped because of a pragma
	Errors  int // files with an error
}

// Run formats the files at paths and in the directories at paths, walked recursively.
// A file found more than once is formatted once. Paths that .jsfmtignore files exclude (see
// IgnoreFileName) are skipped without a result, whether given or found. Errors with files, including paths that do not
// exist, are reported through OnResult and counted in the Summary; Run itself only returns an
// error if opts are invalid or ctx is done.
func Run(ctx context.Context, paths []string, opts Options) (Summary, error) {
	if opts.Resolver == nil {
		return Summary{}, errors.New("batch: Options.Resolver is required")
	}
	if opts.Workers <= 0 {
		opts.Workers = runtime.GOMAXPROCS(0)
	}
	if opts.Extensions == nil {
		opts.Extensions = DefaultExtensions
	}
	if opts.SkipDir == nil {
		opts.SkipDir = defaultSkipDir
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		mu      sync.Mutex
		summary Summary
	)
	report := func(r FileResult) {
		mu.Lock()
		defer mu.Unlock()
		summary.Files++
		switch {
		case r.Err != nil:
			summary.Errors++
		case r.Result.Skipped != jsfmt.SkipNone:
			summary.Skipped++
		case r.Result.Changed:
			summary.Changed++
		}
		if opts.OnResult != nil {
			opts.OnResult(r)
		}
	}

	files := make(chan string)
	var wg sync.WaitGroup
	for range opts.Workers {
		wg.Go(func() {
			for path := range files {
				report(formatFile(path, &opts))
			}
		})
	}

	walk(ctx, paths, &opts, files, report)
	close(files)
	wg.Wait()
	return summary, ctx.Err()
}

// walk sends the files at paths to files until ctx is done.
func walk(ctx context.Context, paths []string, opts *Options, files chan<- string, report func(FileResult)) {
	seen := map[string]bool{}
	send := func(path string) bool {
		key, err := filepath.Abs(path)
		if err != nil {
			key = path
		}
		if seen[key] {
			return true
		}
		seen[key] = true
		select {
		case files <- path:
			return true
		case <-ctx.Done():
			return false
		}
	}

	for _, root := range paths {
		info, err := os.Stat(root)
		if err != nil {
			report(FileResult{Path: root, Err: err})
			continue
		}
		start := root
		if !info.IsDir() {
			start = filepath.Dir(root)
		}
		ignoreFile := gitignore.NewFileMatcher(start, IgnoreFileName)
		if ignoreFile.IgnoredPath(root, info.IsDir()) {
			continue
		}
		if !info.IsDir() {
			if !send(root) {
				return
			}
			continue
		}
		var ignore *gitignore.Matcher
		if !opts.IgnoreGitignore {
			ignore = gitignore.NewMatcher(root)
		}
		err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				report(FileResult{Path: path, Err: err})
				return nil
			}
			if d.IsDir() {
				if path != root && (opts.SkipDir(path, d) || ignore != nil && ignore.Ignored(path, true) || ignoreFile.Ignored(path, true)) {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			if !slices.Contains(opts.Extensions, filepath.Ext(path)) && !(opts.JSON && jsfmt.LanguageOf(path).IsJSON()) {
				return nil
			}
			if ignore != nil && ignore.Ignored(path, false) || ignoreFile.Ignored(path, false) {
				return nil
			}
			if !send(path) {
				return ctx.Err()
			}
			return nil
		})
		if err != nil {
			return
		}
	}
}

func defaultSkipDir(_ string, d fs.DirEntry) bool {
	return d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".")
}

// IgnoreFileName is the name of the files that list paths not to format, in the syntax of
// .gitignore files. Like .gitignore files, those from the root of the git repository down to a
// file's directory apply; outside a repository, those from the root of the file system down.
// Unlike .gitignore files, they apply to files and directories named as well as to what a walk
// finds.
const IgnoreFileName = ".jsfmtignore"

// IsIgnored reports whether the .jsfmtignore files exclude the file at path, or one of its
// parent directories.
func IsIgnored(path string) bool {
	return gitignore.NewFileMatcher(filepath.Dir(path), IgnoreFileName).IgnoredPath(path, false)
}

// formatFile reads, formats and possibly writes one file.
func formatFile(path string, opts *Options) FileResult {
	r := FileResult{Path: path}
	r.Source, r.Err = os.ReadFile(path)
	if r.Err != nil {
		return r
	}
	r.Options, r.Err = opts.Resolver.Resolve(path)
	if r.Err != nil {
		return r
	}
	r.Result, r.Err = jsfmt.FormatRequest(jsfmt.Request{Source: r.Source, Options: r.Options, Language: languageOf(path), Cursor: -1})
	if r.Err != nil {
		return r
	}
	if opts.Write && r.Result.Changed {
		r.Err = writeFile(path, r.Result.Output)
		r.Written = r.Err == nil
	}
	return r
}

// writeFile replaces the content of the file at path, keeping its permissions.
func writeFile(path string, data []byte) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, info.Mode().Perm())
}

// languageOf returns the language of the file at path: the one jsfmt.LanguageOf finds, or else
// JavaScript.
func languageOf(path string) jsfmt.Language {
	if l := jsfmt.LanguageOf(path); l != "" {
		return l
	}
	return jsfmt.JavaScript
}
