package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"pkg.termer.net/jsfmt"
)

// ResolverOptions configure a Resolver.
type ResolverOptions struct {
	// ConfigFile, if set, is the jsfmt.json to use for every file, instead of the nearest one.
	ConfigFile string

	// IgnoreEditorConfig skips .editorconfig files.
	IgnoreEditorConfig bool

	// Settings apply to every file, over all other sources, as from command-line flags.
	Settings Settings

	// Warn, if set, receives problems that do not stop a configuration file from being used,
	// such as invalid lines in an .editorconfig file. It is called once per file, possibly
	// from several goroutines at once.
	Warn func(error)
}

// Resolver finds the options of files. It is safe for concurrent use. It caches what it reads;
// call Reset when configuration files may have changed, as a language server would on a change.
type Resolver struct {
	opts ResolverOptions

	mu    sync.Mutex
	dirs  map[string]*lazy[*dirRules]
	ec    map[string]*lazy[*ecFile]
	jsons map[string]*lazy[*jsonRules]
}

// dirRules are the rules that apply to the files in one directory, collected once.
type dirRules struct {
	editorconfig []ecSection // in order: farthest file first, then file order
	json         *jsonRules  // nil if there is no jsfmt.json
}

// jsonRules are the rules of a jsfmt.json file.
type jsonRules struct {
	dir       string // patterns are relative to it
	settings  Settings
	overrides []overrideRule
}

type overrideRule struct {
	include, exclude []*regexp.Regexp
	settings         Settings
}

type lazy[T any] struct {
	once sync.Once
	v    T
	err  error
}

// NewResolver returns a Resolver. It fails if opts.Settings are invalid.
func NewResolver(opts ResolverOptions) (*Resolver, error) {
	if err := opts.Settings.Validate(); err != nil {
		return nil, err
	}
	if opts.ConfigFile != "" {
		abs, err := filepath.Abs(opts.ConfigFile)
		if err != nil {
			return nil, err
		}
		opts.ConfigFile = abs
	}
	r := &Resolver{opts: opts}
	r.Reset()
	return r, nil
}

// Reset forgets everything read from configuration files.
func (r *Resolver) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.dirs = map[string]*lazy[*dirRules]{}
	r.ec = map[string]*lazy[*ecFile]{}
	r.jsons = map[string]*lazy[*jsonRules]{}
}

// Resolve returns the options for the file at path. The file does not need to exist, so that
// unsaved files and standard input can be given a path to take their configuration from.
func (r *Resolver) Resolve(path string) (jsfmt.Options, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return jsfmt.Options{}, err
	}
	rules, err := r.dirRules(filepath.Dir(abs))
	if err != nil {
		return jsfmt.Options{}, err
	}

	o := jsfmt.DefaultOptions()
	if len(rules.editorconfig) > 0 {
		s := editorconfigSettings(rules.editorconfig, abs)
		s.Apply(&o)
	}
	if j := rules.json; j != nil {
		j.settings.Apply(&o)
		rel := relativePath(j.dir, abs)
		for _, ov := range j.overrides {
			if matchAny(ov.include, rel) && !matchAny(ov.exclude, rel) {
				ov.settings.Apply(&o)
			}
		}
	}
	r.opts.Settings.Apply(&o)
	return o, nil
}

func (r *Resolver) dirRules(dir string) (*dirRules, error) {
	return get(r, r.dirs, dir, func() (*dirRules, error) {
		rules := &dirRules{}
		if !r.opts.IgnoreEditorConfig {
			var files []*ecFile
			for d := dir; ; d = filepath.Dir(d) {
				f, err := r.editorconfig(d)
				if err != nil {
					return nil, err
				}
				if f != nil {
					files = append(files, f)
					if f.root {
						break
					}
				}
				if d == filepath.Dir(d) {
					break
				}
			}
			for i := len(files) - 1; i >= 0; i-- {
				rules.editorconfig = append(rules.editorconfig, files[i].sections...)
			}
		}

		if r.opts.ConfigFile != "" {
			j, err := r.jsonFile(r.opts.ConfigFile)
			if err != nil {
				return nil, err
			}
			rules.json = j
		} else {
			for d := dir; ; d = filepath.Dir(d) {
				path, err := configFileIn(d)
				if err != nil {
					return nil, err
				}
				if path != "" {
					j, err := r.jsonFile(path)
					if err != nil {
						return nil, err
					}
					rules.json = j
					break
				}
				if d == filepath.Dir(d) {
					break
				}
			}
		}
		return rules, nil
	})
}

func (r *Resolver) editorconfig(dir string) (*ecFile, error) {
	return get(r, r.ec, dir, func() (*ecFile, error) {
		f, warning, err := loadEditorconfig(dir)
		if warning != nil && r.opts.Warn != nil {
			r.opts.Warn(warning)
		}
		return f, err
	})
}

// configFileIn returns the path of the jsfmt.json or jsfmt.json5 in dir, or "" if it has neither.
func configFileIn(dir string) (string, error) {
	var found []string
	for _, name := range []string{FileName, FileNameJSON5} {
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			found = append(found, path)
		}
	}
	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("%s: both %s and %s exist; remove one", dir, FileName, FileNameJSON5)
}

func (r *Resolver) jsonFile(path string) (*jsonRules, error) {
	return get(r, r.jsons, path, func() (*jsonRules, error) {
		f, err := LoadFile(path)
		if err != nil {
			return nil, err
		}
		j := &jsonRules{dir: filepath.Dir(path), settings: f.Settings}
		for _, o := range f.Overrides {
			// LoadFile validated the patterns.
			j.overrides = append(j.overrides, overrideRule{
				include:  mustCompile(o.Files),
				exclude:  mustCompile(o.ExcludeFiles),
				settings: o.Options,
			})
		}
		return j, nil
	})
}

// get returns the value for key in m, computing it with f once, even when called concurrently.
func get[T any](r *Resolver, m map[string]*lazy[T], key string, f func() (T, error)) (T, error) {
	r.mu.Lock()
	l := m[key]
	if l == nil {
		l = &lazy[T]{}
		m[key] = l
	}
	r.mu.Unlock()
	l.once.Do(func() { l.v, l.err = f() })
	return l.v, l.err
}

func mustCompile(patterns Patterns) []*regexp.Regexp {
	var res []*regexp.Regexp
	for _, p := range patterns {
		re, err := compilePattern(p)
		if err != nil {
			panic(fmt.Sprintf("unvalidated pattern %q: %v", p, err))
		}
		res = append(res, re)
	}
	return res
}

func matchAny(res []*regexp.Regexp, rel string) bool {
	for _, re := range res {
		if re.MatchString(rel) {
			return true
		}
	}
	return false
}

// relativePath returns path relative to dir with forward slashes and a leading /, as patterns
// are matched against.
func relativePath(dir, path string) string {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		rel = path
	}
	return "/" + strings.TrimPrefix(filepath.ToSlash(rel), "/")
}
