package editorconfig

// This file is not from editorconfig-core-go. It replaces gopkg.in/ini.v1, which upstream uses to read
// .editorconfig files, with a reader for the file format in the EditorConfig specification.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
)

// iniFile is the content of an .editorconfig file.
type iniFile struct {
	preamble map[string]string // keys before the first section, such as root
	sections []iniSection      // in file order; a section name can occur more than once
	warning  error             // invalid lines, joined
}

// iniSection is one section of an .editorconfig file.
type iniSection struct {
	name string
	keys map[string]string // lowercased keys; for a key set twice, the later value
}

// loadINI reads an .editorconfig file. Following the EditorConfig specification:
//   - Leading and trailing whitespace is ignored on every line, and so are blank lines.
//   - A line starting with # or ; is a comment. There are no comments at the end of a line:
//     in `indent_style = tab # comment` the value is `tab # comment`.
//   - A line starting with [ and ending with ] starts a section; its name is the text between them.
//   - A key-value line is split at its first =; both sides are trimmed and the key is lowercased.
//
// Any other line is reported in the warning of the result and otherwise ignored.
func loadINI(r io.Reader) (*iniFile, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("cannot read: %w", err)
	}

	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	file := &iniFile{preamble: make(map[string]string)}
	keys := file.preamble

	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)

		switch {
		case line == "" || line[0] == '#' || line[0] == ';':
		case line[0] == '[' && len(line) > 1 && line[len(line)-1] == ']':
			file.sections = append(file.sections, iniSection{
				name: line[1 : len(line)-1],
				keys: make(map[string]string),
			})
			keys = file.sections[len(file.sections)-1].keys
		default:
			key, value, ok := strings.Cut(line, "=")
			key = strings.ToLower(strings.TrimSpace(key))

			if !ok || key == "" {
				file.warning = errors.Join(file.warning, fmt.Errorf("line %d: invalid line %q", i+1, line))

				continue
			}

			keys[key] = strings.TrimSpace(value)
		}
	}

	return file, nil
}
