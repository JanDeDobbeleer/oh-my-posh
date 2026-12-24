package cli

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDrivePath(t *testing.T) {
	cases := []struct {
		Path     string
		Expected string
		OK       bool
	}{
		{Path: "/c", Expected: `C:\`, OK: true},
		{Path: "/c/", Expected: `C:\`, OK: true},
		{Path: "/c/Users/me", Expected: `C:\Users\me`, OK: true},
		{Path: "/D/work", Expected: `D:\work`, OK: true},
		{Path: "/cygdrive/c/Users", Expected: `C:\Users`, OK: true},
		{Path: "/"},
		{Path: "/usr/bin"},
		{Path: "//server/share"},
		{Path: "/1/two"},
		{Path: `C:\Users`},
		{Path: ""},
	}

	for _, tc := range cases {
		got, ok := drivePath(tc.Path)
		assert.Equal(t, tc.OK, ok, tc.Path)
		assert.Equal(t, tc.Expected, got, tc.Path)
	}
}

func TestPosixPathConverter(t *testing.T) {
	calls := 0
	converter := newPosixPathConverter()
	converter.resolve = func(paths []string) ([]string, error) {
		calls++

		resolved := make([]string, len(paths))
		for i, path := range paths {
			resolved[i] = `C:\msys64` + path
		}

		return resolved, nil
	}

	request := func() *serveRequest {
		return &serveRequest{
			PWD: "/c/Users/me/repo",
			Env: map[string]string{
				"PATH":        "/usr/bin:/c/Program Files/Git/cmd:.",
				"HOME":        "/c/Users/me",
				"VIRTUAL_ENV": "/home/me/venv",
				"SHELL":       "C:/msys64/usr/bin/zsh.exe",
				"URL":         "https://ohmyposh.dev",
				"MIXED":       "/usr/bin:nope",
				"EMPTY":       "",
			},
		}
	}

	for range 2 {
		req := request()
		converter.convert(req)

		assert.Equal(t, `C:\Users\me\repo`, req.PWD)
		assert.Equal(t, map[string]string{
			"PATH":        `C:\msys64/usr/bin;C:\Program Files\Git\cmd;.`,
			"HOME":        `C:\Users\me`,
			"VIRTUAL_ENV": `C:\msys64/home/me/venv`,
			"SHELL":       "C:/msys64/usr/bin/zsh.exe",
			"URL":         "https://ohmyposh.dev",
			"MIXED":       "/usr/bin:nope",
			"EMPTY":       "",
		}, req.Env)
	}

	assert.Equal(t, 1, calls, "known paths must not be resolved again")
}

func TestPosixPathConverterLeavesNativeShellsAlone(t *testing.T) {
	converter := newPosixPathConverter()
	converter.resolve = func([]string) ([]string, error) {
		t.Fatal("unexpected resolve")
		return nil, nil
	}

	req := &serveRequest{PWD: `C:\Users\me`, Env: map[string]string{"PATH": `C:\Windows;D:\bin`, "FLAG": "/c"}}
	converter.convert(req)

	assert.Equal(t, `C:\Users\me`, req.PWD)
	assert.Equal(t, map[string]string{"PATH": `C:\Windows;D:\bin`, "FLAG": "/c"}, req.Env)
}

func TestPosixPathConverterRemembersFailures(t *testing.T) {
	calls := 0
	converter := newPosixPathConverter()
	converter.resolve = func([]string) ([]string, error) {
		calls++
		return nil, errors.New("no cygpath")
	}

	for range 2 {
		req := &serveRequest{PWD: "/usr/bin"}
		converter.convert(req)
		assert.Equal(t, "/usr/bin", req.PWD)
	}

	assert.Equal(t, 1, calls)
}
