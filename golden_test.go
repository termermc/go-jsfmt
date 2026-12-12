package jsfmt_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pkg.termer.net/jsfmt"
	"pkg.termer.net/jsfmt/config"
)

// TestGolden formats each testdata/golden/NAME.EXT, in the language of its name, with each
// option set VARIANT of testdata/golden/variants.json, and compares the result with
// NAME.VARIANT.golden, which Prettier wrote (see testdata/golden/update.mjs).
func TestGolden(t *testing.T) {
	dir := filepath.Join("testdata", "golden")
	data, err := os.ReadFile(filepath.Join(dir, "variants.json"))
	if err != nil {
		t.Fatal(err)
	}
	var variants map[string]config.Settings
	if err := json.Unmarshal(data, &variants); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var inputs []string
	for _, e := range entries {
		switch e.Name() {
		case "variants.json", "update.mjs":
			continue
		}
		if jsfmt.LanguageOf(e.Name()) != "" {
			inputs = append(inputs, filepath.Join(dir, e.Name()))
		}
	}
	if len(inputs) == 0 {
		t.Fatal("no inputs")
	}
	for _, input := range inputs {
		src, err := os.ReadFile(input)
		if err != nil {
			t.Fatal(err)
		}
		base := filepath.Base(input)
		name := strings.TrimSuffix(base, filepath.Ext(base))
		lang := jsfmt.LanguageOf(base)
		for variant, settings := range variants {
			t.Run(name+"/"+variant, func(t *testing.T) {
				want, err := os.ReadFile(filepath.Join(dir, name+"."+variant+".golden"))
				if err != nil {
					t.Fatal(err)
				}
				opts := jsfmt.DefaultOptions()
				settings.Apply(&opts)
				format := func(src []byte) ([]byte, error) {
					res, err := jsfmt.FormatRequest(jsfmt.Request{Source: src, Options: opts, Language: lang, Cursor: -1})
					return res.Output, err
				}
				got, err := format(src)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("output differs from %s.%s.golden at line %d", name, variant, firstDifferentLine(got, want))
				}
				// Formatting is idempotent.
				again, err := format(got)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(again, got) {
					t.Errorf("formatting the output again changes line %d", firstDifferentLine(again, got))
				}
			})
		}
	}
}

func firstDifferentLine(a, b []byte) int {
	la, lb := bytes.Split(a, []byte("\n")), bytes.Split(b, []byte("\n"))
	for i := range min(len(la), len(lb)) {
		if !bytes.Equal(la[i], lb[i]) {
			return i + 1
		}
	}
	return min(len(la), len(lb)) + 1
}
