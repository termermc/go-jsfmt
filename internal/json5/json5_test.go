package json5

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestUnescape(t *testing.T) {
	tests := map[string]string{
		`a\nb`:                "a\nb",
		`\x41\u0042\u{43}`:    "ABC",
		`\uD83D\uDE00`:        "\U0001F600",
		`\'\"\\\` + "`":       "'\"\\`",
		"a\\\nb":              "ab",
		`\uD83D`:              "\uFFFD",
		`\q`:                  "q",
		"a\r\nb":              "a\nb",
		`\0`:                  "\x00",
		"\\\u2028":            "",
		`\u{1F600}x`:          "\U0001F600x",
		`\b\f\v\t\r`:          "\b\f\v\t\r",
		`plain`:               "plain",
		`\uD83D\u0041`:        "\uFFFDA",
		`\x4`:                 "",
		`\u{110000}`:          "",
		`\`:                   "",
		`\u12`:                "",
		`\u{}`:                "",
		`\xZZ`:                "",
		`\uZZZZ`:              "",
		`\u{1F600`:            "",
		`trailing\` + "\r\nx": "trailingx",
	}
	invalid := map[string]bool{`\x4`: true, `\u{110000}`: true, `\`: true, `\u12`: true, `\u{}`: true, `\xZZ`: true, `\uZZZZ`: true, `\u{1F600`: true}
	for in, want := range tests {
		got, err := unescape([]byte(in), false)
		if invalid[in] {
			if err == nil {
				t.Errorf("unescape(%q) = %q, want an error", in, got)
			}
			continue
		}
		if err != nil || got != want {
			t.Errorf("unescape(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
}

func TestUnescapeStrict(t *testing.T) {
	if _, err := unescape([]byte(`\u{41}`), true); err == nil {
		t.Error(`unescape(\u{41}, strict) has no error`)
	}
	for _, in := range []string{`\1`, `\01`, `\8`} {
		if _, err := unescape([]byte(in), false); err == nil {
			t.Errorf("unescape(%q) has no error", in)
		}
	}
}

func TestToJSON(t *testing.T) {
	tests := []struct{ in, want string }{
		{`{}`, `{}`},
		{`[]`, `[]`},
		{"// comment\n{a: 1, 'b': \"x\", c: [true, false, null,], d: {e: -0x10, f: +.5, g: 5.,},} // end", `{"a":1,"b":"x","c":[true,false,null],"d":{"e":-16,"f":0.5,"g":5}}`},
		{`{default: "<&>", "quoted key": 'it\'s', $x: "\x41B", _y: 'a\
b'}`, `{"default":"<&>","quoted key":"it's","$x":"AB","_y":"ab"}`},
		{`{a: 1, a: 2, b: 3}`, `{"a":2,"b":3}`},
		{`/* only */ 12`, `12`},
		{`"text"`, `"text"`},
		{`1e3`, `1000`},
	}
	for _, tt := range tests {
		got, err := ToJSON([]byte(tt.in))
		if err != nil {
			t.Errorf("ToJSON(%q): %v", tt.in, err)
			continue
		}
		if string(got) != tt.want {
			t.Errorf("ToJSON(%q) = %s, want %s", tt.in, got, tt.want)
		}
	}
}

func TestToJSONErrors(t *testing.T) {
	tests := []struct{ in, want string }{
		{`{a: Infinity}`, `1:5: Infinity cannot be written as JSON`},
		{`{a: -NaN}`, `1:5: NaN cannot be written as JSON`},
		{"{\n  a: `x`}", "2:6: `x` is not allowed in JSON5"},
		{`{a: (1)}`, `1:5: (1) is not allowed in JSON5`},
		{`{a: b}`, `1:5: b is not allowed in JSON5`},
		{`{a: undefined}`, `1:5: undefined is not allowed in JSON5`},
		{`{...a}`, `1:2: ...a is not allowed in JSON5`},
		{`{a}`, `1:2: a is not allowed in JSON5`},
		{`{[a]: 1}`, `1:2: [a]: 1 is not allowed in JSON5`},
		{`{1: 1}`, `1:2: 1 is not allowed in JSON5`},
		{`{a() {}}`, `1:2: a() {} is not allowed in JSON5`},
		{`[...a]`, `1:2: ...a is not allowed in JSON5`},
		{`[1,,2]`, `array holes are not supported`},
		{`0b11`, `1:1: 0b11 is not allowed in JSON5`},
		{`0o7`, `1:1: 0o7 is not allowed in JSON5`},
		{`1_000`, `1:1: 1_000 is not allowed in JSON5`},
		{`10n`, `1:1: BigInt 10n is not supported`},
		{`- -1`, `1:1: - -1 is not allowed in JSON5`},
		{`-"a"`, `1:1: -"a" is not allowed in JSON5`},
		{`/x/`, `1:1: /x/ is not allowed in JSON5`},
		{`"\u{41}"`, `1:1: \u{…} escape sequences are not allowed in JSON5`},
		{`{a: 1} {b: 2}`, `1:8: unexpected {`},
		{`{a: 1}); x = (1`, `1:1: not a single JSON5 value`},
		{`{a: 1}, 2`, `1:1: {a: 1}, 2 is not allowed in JSON5`},
		{" \n", `1:1: empty document`},
	}
	for _, tt := range tests {
		_, err := ToJSON([]byte(tt.in))
		var jerr *Error
		if !errors.As(err, &jerr) {
			t.Errorf("ToJSON(%q): error %v is not an *Error", tt.in, err)
			continue
		}
		if !strings.Contains(err.Error(), tt.want) {
			t.Errorf("ToJSON(%q): error %q, want %q", tt.in, err, tt.want)
		}
	}
}

func TestParse(t *testing.T) {
	data := []byte("// head\n{\n  a: 1, /* x */\n  b: [Infinity],\n}\n")
	doc, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	for _, c := range doc.Comments {
		if got := string(data[c.Start:c.End]); got != c.Text {
			t.Errorf("comment range %d-%d is %q, not %q", c.Start, c.End, got, c.Text)
		}
		texts = append(texts, c.Text)
	}
	if strings.Join(texts, "|") != "// head|/* x */" {
		t.Errorf("comments = %q", texts)
	}
	a, _ := doc.Value.Get("a")
	if got := string(data[a.Start:a.End]); got != "a" {
		t.Errorf("key range of a is %q", got)
	}
	if got := string(data[a.Value.Start:a.Value.End]); got != "1" {
		t.Errorf("value range of a is %q", got)
	}
	if got := string(data[doc.Value.Start:doc.Value.End]); !strings.HasPrefix(got, "{") || !strings.HasSuffix(got, "}") {
		t.Errorf("object range is %q", got)
	}
	b, _ := doc.Value.Get("b")
	if !math.IsInf(b.Value.List[0].Number, 1) {
		t.Errorf("b = %v", b.Value.List)
	}
}
