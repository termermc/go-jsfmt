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

// TestGolden formats each testdata/golden/NAME.js with each option set VARIANT of
// testdata/golden/variants.json, and compares the result with NAME.VARIANT.out, which Prettier
// wrote (see testdata/golden/update.mjs).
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
	inputs, err := filepath.Glob(filepath.Join(dir, "*.js"))
	if err != nil || len(inputs) == 0 {
		t.Fatalf("no inputs: %v", err)
	}
	for _, input := range inputs {
		src, err := os.ReadFile(input)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimSuffix(filepath.Base(input), ".js")
		for variant, settings := range variants {
			t.Run(name+"/"+variant, func(t *testing.T) {
				want, err := os.ReadFile(filepath.Join(dir, name+"."+variant+".out"))
				if err != nil {
					t.Fatal(err)
				}
				opts := jsfmt.DefaultOptions()
				settings.Apply(&opts)
				got, err := jsfmt.Format(src, opts)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("output differs from %s.%s.out at line %d", name, variant, firstDifferentLine(got, want))
				}
				// Formatting is idempotent.
				again, err := jsfmt.Format(got, opts)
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
