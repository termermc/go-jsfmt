package editorconfig

import (
	"strings"
	"testing"

	"pkg.termer.net/jsfmt/internal/editorconfig/internal/assert"
)

func TestLoadINI(t *testing.T) {
	t.Parallel()

	src := "\xef\xbb\xbf  ROOT = true \r\n" +
		"; comment\r\n" +
		"# comment\r" + // a lone CR ends a line too
		"[*.{js,mjs}]\n" +
		"  Indent_Style=tab # not a comment\n" +
		"indent_size = 2\n" +
		"indent_size = 4\n" +
		"no equals sign\n" +
		"= no key\n" +
		"[[ab]].g]\n" +
		"x = a = b\n" +
		"[*.{js,mjs}]\n" +
		"indent_size = 8\n"

	file, err := loadINI(strings.NewReader(src))
	assert.Nil(t, err)
	assert.Equal(t, map[string]string{"root": "true"}, file.preamble)
	assert.Equal(t, []iniSection{
		{name: "*.{js,mjs}", keys: map[string]string{"indent_style": "tab # not a comment", "indent_size": "4"}},
		{name: "[ab]].g", keys: map[string]string{"x": "a = b"}},
		{name: "*.{js,mjs}", keys: map[string]string{"indent_size": "8"}},
	}, file.sections)
	assert.Equal(t, "line 8: invalid line \"no equals sign\"\nline 9: invalid line \"= no key\"", file.warning.Error())

	ec, warning, err := ParseGraceful(strings.NewReader(src))
	assert.Nil(t, err)
	assert.Equal(t, file.warning.Error(), warning.Error())
	assert.Equal(t, true, ec.Root)

	// a later section with the same name takes precedence
	def, err := ec.GetDefinitionForFilename("a/b.js")
	assert.Nil(t, err)
	assert.Equal(t, "8", def.IndentSize)
	assert.Equal(t, "tab # not a comment", def.IndentStyle)
}
