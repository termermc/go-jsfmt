package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"pkg.termer.net/jsfmt/internal/editorconfig"
	"pkg.termer.net/jsfmt/internal/json5"
)

// FileName is the name of the configuration file.
const FileName = "jsfmt.json"

// FileNameJSON5 is the name of the configuration file in JSON5 (https://spec.json5.org), which allows
// comments. A directory may have one of FileName and FileNameJSON5, not both.
const FileNameJSON5 = "jsfmt.json5"

// File is a jsfmt.json file, as described by jsfmt.schema.json.
type File struct {
	Schema string `json:"$schema,omitempty"`
	Settings
	Overrides []Override `json:"overrides,omitempty"`
}

// Override is an entry of the overrides of a File.
type Override struct {
	Files        Patterns `json:"files"`
	ExcludeFiles Patterns `json:"excludeFiles,omitempty"`
	Options      Settings `json:"options"`
}

// Patterns are EditorConfig patterns. In JSON, a single pattern can be a string.
// A pattern without a / matches a file name in any directory; a pattern with a / is matched
// against the path relative to the directory of the jsfmt.json file.
type Patterns []string

func (p *Patterns) UnmarshalJSON(data []byte) error {
	var one string
	if err := json.Unmarshal(data, &one); err == nil {
		*p = Patterns{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(data, &many); err != nil {
		return errors.New("must be a pattern or a list of patterns")
	}
	*p = many
	return nil
}

// ParseFile parses and validates the content of a jsfmt.json file.
func ParseFile(data []byte) (*File, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f File
	if err := dec.Decode(&f); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("unexpected data after the top-level object")
	}
	if err := f.validate(); err != nil {
		return nil, err
	}
	return &f, nil
}

// LoadFile reads, parses and validates a jsfmt.json file. A file whose name ends in .json5 is read as
// JSON5.
func LoadFile(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if filepath.Ext(path) == ".json5" {
		if data, err = json5.ToJSON(data); err != nil {
			return nil, fmt.Errorf("%s:%w", path, err)
		}
	}
	f, err := ParseFile(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return f, nil
}

func (f *File) validate() error {
	var errs []error
	if err := f.Settings.Validate(); err != nil {
		errs = append(errs, err)
	}
	for i, o := range f.Overrides {
		prefix := fmt.Sprintf("overrides[%d]", i)
		if len(o.Files) == 0 {
			errs = append(errs, fmt.Errorf("%s: files is required", prefix))
		}
		if err := o.Options.Validate(); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", prefix, err))
		}
		for _, p := range append(append(Patterns{}, o.Files...), o.ExcludeFiles...) {
			if _, err := compilePattern(p); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", prefix, err))
			}
		}
	}
	return errors.Join(errs...)
}

// compilePattern compiles an EditorConfig pattern into a regular expression that matches a path
// relative to the pattern's directory, with a leading /, such as "/src/a.js".
func compilePattern(pattern string) (*regexp.Regexp, error) {
	if pattern == "" {
		return nil, errors.New("empty pattern")
	}
	if !strings.HasPrefix(pattern, "/") {
		if strings.Contains(pattern, "/") {
			pattern = "/" + pattern
		} else {
			pattern = "/**/" + pattern
		}
	}
	return editorconfig.Compile(pattern)
}
