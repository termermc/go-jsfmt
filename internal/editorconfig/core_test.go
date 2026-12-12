package editorconfig //nolint:testpackage

// This file is not from editorconfig-core-go. It runs the glob and parser cases of the
// EditorConfig core test suite (github.com/editorconfig/editorconfig-core-test, commit
// 895b3a6), copied unchanged into testdata/core with its license.

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestCore runs each new_ec_test and new_ec_test_multiline call of
// testdata/core/*/CMakeLists.txt: it loads the properties of the file named, with the .in file
// named as the configuration file, prints them as the editorconfig command does, one key=value
// line each, and matches the output against the regular expression. Multiline tests sort the
// lines first; the others print them sorted too, which is the order every test expects.
func TestCore(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join("testdata", "core", "*", "CMakeLists.txt"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no tests: %v", err)
	}

	for _, cmake := range dirs {
		data, err := os.ReadFile(cmake)
		if err != nil {
			t.Fatal(err)
		}

		dir := filepath.Dir(cmake)

		for _, call := range cmakeCalls(t, string(data)) {
			if call.command != "new_ec_test" && call.command != "new_ec_test_multiline" {
				continue
			}

			if len(call.args) != 4 {
				t.Fatalf("%s: %s has %d arguments", cmake, call.command, len(call.args))
			}

			name, ecFile, srcFile, pattern := call.args[0], call.args[1], call.args[2], call.args[3]

			t.Run(filepath.Base(dir)+"/"+name, func(t *testing.T) {
				if strings.Contains(srcFile, `\`) && runtime.GOOS == "windows" {
					t.Skip("a backslash in a file name is impossible on Windows")
				}

				if call.command == "new_ec_test_multiline" {
					pattern = "^[\r\n]*" + pattern + "$"
				}

				re, err := regexp.Compile(cmakeRegexp(pattern))
				if err != nil {
					t.Fatal(err)
				}

				config := Config{Name: ecFile}

				def, err := config.Load(filepath.Join(dir, srcFile))
				if err != nil {
					t.Fatal(err)
				}

				lines := make([]string, 0, len(def.Raw))
				for k, v := range def.Raw {
					lines = append(lines, k+"="+v+"\n")
				}

				slices.Sort(lines)

				if out := strings.Join(lines, ""); !re.MatchString(out) {
					t.Errorf("%s in %s: output %q does not match %q", srcFile, ecFile, out, pattern)
				}
			})
		}
	}
}

type cmakeCall struct {
	command string
	args    []string
}

// cmakeCalls returns the command calls of a CMake file, with their arguments evaluated as far as
// the test files need: quoted and unquoted arguments with escape sequences, and comments.
// Variable references are kept as written.
func cmakeCalls(t *testing.T, src string) []cmakeCall {
	t.Helper()

	var calls []cmakeCall

	i := 0
	for i < len(src) {
		switch c := src[i]; {
		case c == '#':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case isCMakeIdentifier(c):
			start := i
			for i < len(src) && isCMakeIdentifier(src[i]) {
				i++
			}

			command := src[start:i]
			for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
				i++
			}

			if i >= len(src) || src[i] != '(' {
				t.Fatalf("no ( after %s", command)
			}

			i++

			call := cmakeCall{command: command}
			depth := 0

		args:
			for i < len(src) {
				switch c := src[i]; {
				case c == ' ' || c == '\t' || c == '\n' || c == '\r':
					i++
				case c == '#':
					for i < len(src) && src[i] != '\n' {
						i++
					}
				case c == ')' && depth == 0:
					i++

					break args
				case c == '"':
					i++

					var b strings.Builder
					for i < len(src) && src[i] != '"' {
						if src[i] == '\\' && i+1 < len(src) {
							b.WriteString(cmakeEscape(src[i+1]))
							i += 2

							continue
						}

						b.WriteByte(src[i])
						i++
					}

					i++

					call.args = append(call.args, b.String())
				default:
					var b strings.Builder
					for i < len(src) {
						c := src[i]
						if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '"' || c == ')' && depth == 0 {
							break
						}

						switch c {
						case '(':
							depth++
						case ')':
							depth--
						case '\\':
							if i+1 < len(src) {
								b.WriteString(cmakeEscape(src[i+1]))
								i += 2

								continue
							}
						}

						b.WriteByte(c)
						i++
					}

					call.args = append(call.args, b.String())
				}
			}

			calls = append(calls, call)
		default:
			i++
		}
	}

	return calls
}

func isCMakeIdentifier(c byte) bool {
	return c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}

// cmakeEscape returns what the escape sequence \c stands for.
func cmakeEscape(c byte) string {
	switch c {
	case 't':
		return "\t"
	case 'n':
		return "\n"
	case 'r':
		return "\r"
	case ';':
		return `\;`
	}

	return string(c)
}

// cmakeRegexp translates a CMake regular expression into Go syntax: in CMake, a backslash in
// brackets is literal.
func cmakeRegexp(re string) string {
	var b strings.Builder

	inBrackets := false

	for i := 0; i < len(re); i++ {
		c := re[i]

		switch {
		case inBrackets && c == '\\':
			b.WriteString(`\\`)

			continue
		case inBrackets && c == ']' && !(re[i-1] == '[' || re[i-1] == '^' && re[i-2] == '['):
			inBrackets = false
		case !inBrackets && c == '[':
			inBrackets = true
		case !inBrackets && c == '\\' && i+1 < len(re):
			b.WriteByte(c)
			i++
			c = re[i]
		}

		b.WriteByte(c)
	}

	return b.String()
}
