package editorconfig

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// findNumericRange matches a range of numbers, e.g. -2..5.
var findNumericRange = regexp.MustCompile(`^([+-]?\d+)\.\.([+-]?\d+)$`)

// numberPattern matches a number of a numeric range. The match is checked against the range
// after the regular expression matches, so that a range costs nothing to compile.
const numberPattern = `([+-]?\d+)`

// Glob is a compiled EditorConfig pattern.
type Glob struct {
	re     *regexp.Regexp
	ranges [][2]int // the numeric ranges, in the order of their groups in re
}

// MatchString reports whether the glob matches name in full. A number matched by a numeric
// range {num1..num2} must be in the range, and written without leading zeros, as in the C core.
func (g *Glob) MatchString(name string) bool {
	if len(g.ranges) == 0 {
		return g.re.MatchString(name)
	}

	m := g.re.FindStringSubmatch(name)
	if m == nil {
		return false
	}

	for i, r := range g.ranges {
		digits := strings.TrimLeft(m[i+1], "+-")
		if len(digits) > 1 && digits[0] == '0' {
			return false
		}

		n, err := strconv.Atoi(m[i+1])
		if err != nil || n < r[0] || n > r[1] {
			return false
		}
	}

	return true
}

// FnmatchCase tests whether the name matches the given pattern case included.
func FnmatchCase(pattern, name string) (bool, error) {
	g, err := Compile(pattern)
	if err != nil {
		return false, err
	}

	return g.MatchString(name), nil
}

// Compile compiles the pattern into a glob that matches the whole name.
func Compile(pattern string) (*Glob, error) {
	var ranges [][2]int

	r, err := regexp.Compile("^" + translate(pattern, &ranges) + "$")
	if err != nil {
		return nil, fmt.Errorf("error compiling %q: %w", pattern, err)
	}

	return &Glob{re: r, ranges: ranges}, nil
}

// bracesPaired reports whether the unescaped braces of pattern pair up, with no } before its {,
// as the C core checks. If they do not, every brace is literal.
func bracesPaired(pattern string) bool {
	depth := 0

	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth < 0 {
				return false
			}
		}
	}

	return depth == 0
}

// translate translates the pattern into a regular expression. The numeric ranges it has are
// appended to ranges, in the order of their capturing groups; there are no other capturing
// groups.
func translate(pattern string, ranges *[][2]int) string { //nolint:funlen,gocognit,gocyclo,cyclop,maintidx
	index := 0
	pat := []rune(pattern)
	length := len(pat)

	result := strings.Builder{}

	braceLevel := 0
	isEscaped := false
	inBrackets := false

	matchesBraces := bracesPaired(pattern)
	pathSeparator := "/"

	for index < length {
		r := pat[index]
		index++

		switch r {
		case '*':
			p := index
			if p < length && pat[p] == '*' {
				result.WriteString(".*")

				index++
			} else {
				fmt.Fprintf(&result, "[^%s]*", pathSeparator)
			}
		case '/':
			p := index
			if p+2 < length && pat[p] == '*' && pat[p+1] == '*' && pat[p+2] == '/' {
				fmt.Fprintf(&result, "(?:%s|%s.*%s)", pathSeparator, pathSeparator, pathSeparator)

				index += 3
			} else {
				result.WriteRune(r)
			}
		case '?':
			fmt.Fprintf(&result, "[^%s]", pathSeparator)
		case '[':
			if inBrackets { //nolint:nestif
				result.WriteString("\\[")
			} else {
				hasSlash := false
				res := strings.Builder{}

				p := index
				for p < length {
					if pat[p] == ']' && pat[p-1] != '\\' {
						break
					}

					res.WriteRune(pat[p])

					if pat[p] == '/' && pat[p-1] != '\\' {
						hasSlash = true

						break
					}

					p++
				}

				if hasSlash {
					result.WriteString("\\[" + res.String())

					index = p + 1
				} else {
					if index < length && (pat[index] == '!' || pat[index] == '^') {
						result.WriteString("[^")

						index++
					} else {
						result.WriteRune('[')
					}

					inBrackets = true
				}
			}
		case ']':
			if inBrackets && pat[index-2] == '\\' {
				result.WriteString("\\]")
			} else {
				result.WriteRune(r)

				inBrackets = false
			}
		case '{':
			hasComma := false
			p := index
			res := strings.Builder{}

			for p < length {
				if pat[p] == '}' && pat[p-1] != '\\' {
					break
				}

				res.WriteRune(pat[p])

				if pat[p] == ',' && pat[p-1] != '\\' {
					hasComma = true

					break
				}

				p++
			}

			switch {
			case !hasComma && p < length:
				inner := res.String()

				sub := findNumericRange.FindStringSubmatch(inner)

				var from, to int

				var errFrom, errTo error
				if len(sub) == 3 {
					from, errFrom = strconv.Atoi(sub[1])
					to, errTo = strconv.Atoi(sub[2])
				}

				if len(sub) == 3 && errFrom == nil && errTo == nil {
					*ranges = append(*ranges, [2]int{from, to})

					result.WriteString(numberPattern)
				} else {
					r := translate(inner, ranges)

					fmt.Fprintf(&result, "\\{%s\\}", r)
				}

				index = p + 1
			case matchesBraces:
				result.WriteString("(?:")

				braceLevel++
			default:
				result.WriteString("\\{")
			}
		case '}':
			if braceLevel > 0 {
				if isEscaped {
					result.WriteRune('}')

					isEscaped = false
				} else {
					result.WriteRune(')')

					braceLevel--
				}
			} else {
				result.WriteString("\\}")
			}
		case ',':
			if braceLevel == 0 || isEscaped {
				result.WriteRune(r)
			} else {
				result.WriteRune('|')
			}
		default:
			if r != '\\' || isEscaped {
				result.WriteString(regexp.QuoteMeta(string(r)))

				isEscaped = false
			} else {
				isEscaped = true
			}
		}
	}

	return result.String()
}
