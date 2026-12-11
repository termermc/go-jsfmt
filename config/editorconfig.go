package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"pkg.termer.net/jsfmt"
	"pkg.termer.net/jsfmt/internal/editorconfig"
)

// editorconfigName is the name of EditorConfig files.
const editorconfigName = ".editorconfig"

// ecSection is a section of an .editorconfig file.
type ecSection struct {
	dir     string         // directory of the file
	pattern *regexp.Regexp // compiled section name
	props   map[string]string
}

// ecFile is a parsed .editorconfig file.
type ecFile struct {
	root     bool
	sections []ecSection
}

// loadEditorconfig reads dir/.editorconfig. It returns nil if there is none. Problems in the file
// that do not stop it from being used, such as invalid lines, are returned as the warning.
func loadEditorconfig(dir string) (file *ecFile, warning error, err error) {
	path := dir + string(os.PathSeparator) + editorconfigName
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
		return nil, nil, nil
	} else if err != nil {
		return nil, nil, err
	}
	ec, warning, err := editorconfig.ParseGraceful(bytes.NewReader(data))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	var warnings []error
	if warning != nil {
		warnings = append(warnings, warning)
	}
	file = &ecFile{root: ec.Root}
	for _, def := range ec.Definitions {
		re, err := compilePattern(def.Selector)
		if err != nil {
			warnings = append(warnings, fmt.Errorf("section [%s]: %w", def.Selector, err))
			continue
		}
		file.sections = append(file.sections, ecSection{dir: dir, pattern: re, props: def.Raw})
	}
	if len(warnings) > 0 {
		warning = fmt.Errorf("%s: %w", path, errors.Join(warnings...))
	}
	return file, warning, nil
}

// editorconfigSettings merges the properties of the sections that match the file at path, in order,
// and maps them to settings the way Prettier does.
func editorconfigSettings(sections []ecSection, path string) Settings {
	props := map[string]string{}
	for _, sec := range sections {
		if !sec.pattern.MatchString(relativePath(sec.dir, path)) {
			continue
		}
		for k, v := range sec.props {
			if strings.EqualFold(v, "unset") {
				delete(props, k)
			} else {
				props[k] = strings.ToLower(v)
			}
		}
	}

	var s Settings
	style, size, tabWidth := props["indent_style"], props["indent_size"], props["tab_width"]
	if style == "tab" && size == "" {
		size = "tab"
	}
	if tabWidth == "" && positive(size) {
		tabWidth = size
	}
	switch {
	case style == "space":
		s.UseTabs = ptr(false)
	case style == "tab" || size == "tab":
		s.UseTabs = ptr(true)
	}
	if s.UseTabs != nil && !*s.UseTabs && positive(size) {
		s.TabWidth = ptr(atoi(size))
	} else if positive(tabWidth) {
		s.TabWidth = ptr(atoi(tabWidth))
	}
	switch v := props["max_line_length"]; {
	case v == "off":
		s.PrintWidth = ptr(jsfmt.NoPrintWidth)
	case positive(v):
		s.PrintWidth = ptr(atoi(v))
	}
	switch props["quote_type"] {
	case "single":
		s.SingleQuote = ptr(true)
	case "double":
		s.SingleQuote = ptr(false)
	}
	switch v := jsfmt.EndOfLine(props["end_of_line"]); v {
	case jsfmt.EndOfLineLF, jsfmt.EndOfLineCRLF, jsfmt.EndOfLineCR:
		s.EndOfLine = &v
	}
	return s
}

func positive(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 0
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func ptr[T any](v T) *T { return &v }
