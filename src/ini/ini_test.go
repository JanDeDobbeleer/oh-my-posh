package ini

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoad(t *testing.T) {
	src := `# aws style comment
; another comment
[default]
region = us-east-1
output = json ; trailing comment

[profile dev]
region = "eu-west-1"
sso_start_url = https://example.awsapps.com/start

[core]
project = smoke-test
account = someone@example.com
`

	file, err := Load(src)
	assert.NoError(t, err)

	section, err := file.GetSection("default")
	assert.NoError(t, err)
	assert.Len(t, section.Keys(), 2)
	assert.Equal(t, "us-east-1", section.Key("region").Value())
	assert.Equal(t, "json", section.Key("output").Value())

	assert.Equal(t, "smoke-test", file.Section("core").Key("project").String())
	assert.Equal(t, "eu-west-1", file.Section("profile dev").Key("region").Value())

	_, err = file.GetSection("missing")
	assert.Error(t, err)
	assert.Equal(t, "", file.Section("missing").Key("anything").String())
}

func TestLoadGitConfig(t *testing.T) {
	src := `[core]
	repositoryformatversion = 0
	bare = false
[remote "origin"]
	url = https://github.com/jandedobbeleer/oh-my-posh.git
	fetch = +refs/heads/*:refs/remotes/origin/*
[branch "main"]
	remote = origin
	pushDefault = origin
`

	file, err := Load(src)
	assert.NoError(t, err)
	assert.Equal(t, "https://github.com/jandedobbeleer/oh-my-posh.git", file.Section(`remote "origin"`).Key("url").String())
	assert.Equal(t, "origin", file.Section(`branch "main"`).Key("remote").String())
	assert.Equal(t, "false", file.Section("core").Key("bare").String())
}

func TestLoadGitConfigSyntax(t *testing.T) {
	cases := []struct {
		Case     string
		Src      string
		Section  string
		Key      string
		Expected string
	}{
		{Case: "camel case key", Src: "[core]\n\tfileMode = false\n", Section: "core", Key: "filemode", Expected: "false"},
		{Case: "upper case section", Src: "[Core]\n\texcludesFile = ~/.gitignore\n", Section: "core", Key: "excludesfile", Expected: "~/.gitignore"},
		{Case: "subsection keeps its case", Src: "[Branch \"Main\"]\n\tRemote = origin\n", Section: `branch "Main"`, Key: "remote", Expected: "origin"},
		{Case: "other subsection case", Src: "[branch \"Main\"]\n\tremote = origin\n", Section: `branch "main"`, Key: "remote", Expected: ""},
		{Case: "plain", Src: "[s]\n\tkey = refs/heads/main\n", Section: "s", Key: "key", Expected: "refs/heads/main"},
		{Case: "trailing comment", Src: "[s]\n\tkey = origin ; comment\n", Section: "s", Key: "key", Expected: "origin"},
		{Case: "trailing hash comment", Src: "[s]\n\tkey = origin # comment\n", Section: "s", Key: "key", Expected: "origin"},
		{Case: "quoted hash", Src: "[s]\n\tkey = " + `"refs/heads/fix/#123"` + "\n", Section: "s", Key: "key", Expected: "refs/heads/fix/#123"},
		{Case: "quoted semicolon", Src: "[s]\n\tkey = " + `"~/my;ignore"` + "\n", Section: "s", Key: "key", Expected: "~/my;ignore"},
		{Case: "quoted then comment", Src: "[s]\n\tkey = " + `"a#b" # comment` + "\n", Section: "s", Key: "key", Expected: "a#b"},
		{Case: "partially quoted", Src: "[s]\n\tkey = " + `refs/heads/"fix#1"` + "\n", Section: "s", Key: "key", Expected: "refs/heads/fix#1"},
		{Case: "quoted whitespace kept", Src: "[s]\n\tkey = " + `" padded "` + "\n", Section: "s", Key: "key", Expected: " padded "},
		{Case: "inner whitespace kept", Src: "[s]\n\tkey = two  words   \n", Section: "s", Key: "key", Expected: "two  words"},
		{Case: "escaped backslash", Src: "[s]\n\tkey = " + `"C:\\Users\\me\\.gitignore"` + "\n", Section: "s", Key: "key", Expected: `C:\Users\me\.gitignore`},
		{Case: "escaped quote", Src: "[s]\n\tkey = " + `"say \"hi\""` + "\n", Section: "s", Key: "key", Expected: `say "hi"`},
		{Case: "escaped tab", Src: "[s]\n\tkey = " + `a\tb` + "\n", Section: "s", Key: "key", Expected: "a\tb"},
		{Case: "single quotes are literal", Src: "[s]\n\tkey = 'value'\n", Section: "s", Key: "key", Expected: "'value'"},
		{Case: "continued value", Src: "[s]\n\tkey = one \\\ntwo\n", Section: "s", Key: "key", Expected: "one two"},
		{Case: "continued inside quotes", Src: "[s]\n\tkey = \"one \\\n # two = three; four\"\n", Section: "s", Key: "key", Expected: "one  # two = three; four"},
		{Case: "continued with CRLF", Src: "[s]\r\n\tkey = one \\\r\ntwo\r\n", Section: "s", Key: "key", Expected: "one two"},
		{Case: "comment ending in backslash", Src: "[s]\n\t# comment \\\n\tkey = value\n", Section: "s", Key: "key", Expected: "value"},
		{Case: "trailing comment ending in backslash", Src: "[s]\n\tkey = value # comment \\\n\tnext = 1\n", Section: "s", Key: "next", Expected: "1"},
		{Case: "escaped backslash at line end", Src: "[s]\n\tkey = path\\\\\n\tnext = 1\n", Section: "s", Key: "key", Expected: `path\`},
		{Case: "key after escaped backslash", Src: "[s]\n\tkey = path\\\\\n\tnext = 1\n", Section: "s", Key: "next", Expected: "1"},
		{Case: "valueless key", Src: "[s]\n\tflag\n", Section: "s", Key: "flag", Expected: "true"},
		{Case: "key after continued value", Src: "[s]\n\tkey = one \\\ntwo\n\tnext = 1\n", Section: "s", Key: "next", Expected: "1"},
		{Case: "key after valueless key", Src: "[s]\n\tflag\n\tnext = 1\n", Section: "s", Key: "next", Expected: "1"},
	}

	for _, tc := range cases {
		file, err := LoadGitConfig(tc.Src)
		if !assert.NoError(t, err, tc.Case) {
			continue
		}

		assert.Equal(t, tc.Expected, file.Section(tc.Section).Key(tc.Key).String(), tc.Case)
	}
}

func TestLoadVerbatim(t *testing.T) {
	file, err := LoadVerbatim("[s]\nkey = value ; kept\n")
	assert.NoError(t, err)
	assert.Equal(t, "value ; kept", file.Section("s").Key("key").Value())
}

func TestLoadErrors(t *testing.T) {
	_, err := Load("[s]\nkey without delimiter\n")
	assert.Error(t, err)

	_, err = Load("[unclosed\n")
	assert.Error(t, err)
}

func TestLoadFirstKeyWins(t *testing.T) {
	file, err := Load("[s]\nkey = first\nkey = second\n")
	assert.NoError(t, err)
	assert.Equal(t, "first", file.Section("s").Key("key").Value())
	assert.Len(t, file.Section("s").Keys(), 1)
}

func TestLoadBOMAndColonDelimiter(t *testing.T) {
	file, err := Load("\ufeff[s]\nkey: value\n")
	assert.NoError(t, err)
	assert.Equal(t, "value", file.Section("s").Key("key").Value())
}

func TestSections(t *testing.T) {
	file, err := Load("[remote \"origin\"]\nurl = a\n[remote \"upstream\"]\nurl = b\n")
	assert.NoError(t, err)

	var names []string
	for _, section := range file.Sections() {
		names = append(names, section.Name())
	}

	assert.Equal(t, []string{"", `remote "origin"`, `remote "upstream"`}, names)
}
