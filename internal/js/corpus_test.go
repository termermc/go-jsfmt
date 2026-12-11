package js

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pkg.termer.net/jsfmt/internal/parse"
)

// TestCorpus parses every .js, .mjs and .cjs file under the directory named by the JS_CORPUS
// environment variable and checks the byte ranges of every node. It is skipped when JS_CORPUS is unset.
//
//	JS_CORPUS=/usr/lib/node_modules go test -run TestCorpus -v ./internal/js
func TestCorpus(t *testing.T) {
	root := os.Getenv("JS_CORPUS")
	if root == "" {
		t.Skip()
	}
	n, failed := 0, 0
	filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !(strings.HasSuffix(path, ".js") || strings.HasSuffix(path, ".mjs") || strings.HasSuffix(path, ".cjs")) {
			return nil
		}
		b, _ := os.ReadFile(path)
		n++
		ast, err := Parse(parse.NewInputBytes(b), Options{})
		if err != nil {
			failed++
			t.Logf("%s: %v", path, strings.SplitN(err.Error(), "\n", 2)[0])
			return nil
		}
		t.Run(path, func(t *testing.T) { checkLocs(t, string(b), ast, ast.Loc) })
		return nil
	})
	t.Logf("%d files, %d failed to parse", n, failed)
}
