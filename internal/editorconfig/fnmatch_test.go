package editorconfig //nolint:testpackage

import (
	"testing"
	"time"
)

func TestTranslate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		pattern  string
		expected string
	}{
		{"a*e.c", `a[^/]*e\.c`},
		{"a**z.c", `a.*z\.c`},
		{"d/**/z.c", `d(?:/|/.*/)z\.c`},
		{"som?.c", `som[^/]\.c`},
		{"[\\]ab].g", `[\]ab]\.g`},
		{"[ab]].g", `[ab]]\.g`},
		{"ab[/c", `ab\[/c`},
		{"*.{py,js,html}", `[^/]*\.(?:py|js|html)`},
		{"{single}.b", `\{single\}\.b`},
		{"{{,b,c{d}.i", `\{\{,b,c\{d\}\.i`},
		{"{3..120}", `([+-]?\d+)`},
		{"{0..2000000}.log", `([+-]?\d+)\.log`},
		{"{a\\,b,cd}", `(?:a,b|cd)`},
		{"{e,\\},f}", `(?:e|}|f)`},
		{"{a,{b,c}}", `(?:a|(?:b|c))`},
		{"{{a,b},c}", `(?:(?:a|b)|c)`},
		{"a[", `a[`},   // used to panic; the pattern is invalid
		{"a[!", `a[^`}, // likewise
	}

	for _, test := range tests {
		t.Run(test.pattern, func(t *testing.T) {
			t.Parallel()

			var ranges [][2]int

			result := translate(test.pattern, &ranges)
			if result != test.expected {
				t.Errorf("%s != %s", test.expected, result)
			}
		})
	}
}

func TestGlobNumericRange(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		pattern, name string
		want          bool
	}{
		{"{3..120}", "3", true},
		{"{3..120}", "120", true},
		{"{3..120}", "121", false},
		{"{3..120}", "2", false},
		{"{3..120}", "060", false},
		{"{0..2000000}.log", "0.log", true},
		{"{0..2000000}.log", "1999999.log", true},
		{"{0..2000000}.log", "2000001.log", false},
		{"{-5..5}", "-3", true},
		{"{-5..5}", "-6", false},
		{"a{1..3}b{10..20}", "a2b15", true},
		{"a{1..3}b{10..20}", "a2b25", false},
		{"{99999999999999999999..1}", "{99999999999999999999..1}", true},
	} {
		got, err := FnmatchCase(test.pattern, test.name)
		if err != nil {
			t.Fatal(err)
		}

		if got != test.want {
			t.Errorf("FnmatchCase(%q, %q) = %v, want %v", test.pattern, test.name, got, test.want)
		}
	}

	// A wide range used to build a regular expression with every number in it.
	start := time.Now()
	if _, err := Compile("{0..2000000}"); err != nil {
		t.Fatal(err)
	}

	if d := time.Since(start); d > 100*time.Millisecond {
		t.Errorf("compiling {0..2000000} took %v", d)
	}
}
