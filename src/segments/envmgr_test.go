package segments

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"
	"github.com/jandedobbeleer/oh-my-posh/src/segments/options"
	"github.com/stretchr/testify/assert"
	testifymock "github.com/stretchr/testify/mock"
)

func TestEnvmgr(t *testing.T) {
	custom := filepath.Join("custom", "envmgr")
	linux := filepath.Join("home", ".config", "envmgr")

	cases := []struct {
		Env             map[string]string
		Case            string
		GOOS            string
		FileDir         string
		File            string
		ExpectedString  string
		FileSize        int64
		ExpectedEnabled bool
	}{
		{Case: "nothing to show"},
		{
			Case:            "profile only",
			Env:             map[string]string{"ENVMGR_PROFILE": "dev"},
			ExpectedEnabled: true,
			ExpectedString:  "envmgr:dev",
		},
		{
			Case:            "profile and read server",
			Env:             map[string]string{"ENVMGR_PROFILE": "dev"},
			File:            "home read\n",
			ExpectedEnabled: true,
			ExpectedString:  "envmgr:dev cfg:home",
		},
		{
			Case:            "write access",
			File:            "home-admin write\r\nother read\n",
			ExpectedEnabled: true,
			ExpectedString:  "<red>cfg:home-admin!</>",
		},
		{
			Case:            "server without access",
			File:            "home",
			ExpectedEnabled: true,
			ExpectedString:  "cfg:home",
		},
		{
			Case:            "server variable wins over URL and file",
			Env:             map[string]string{"ENVMGR_CONFIG_SERVER": "lab", "ENVMGR_CONFIG_URL": "https://example.com"},
			File:            "home write",
			ExpectedEnabled: true,
			ExpectedString:  "cfg:lab",
		},
		{
			Case:            "URL is named, never shown",
			Env:             map[string]string{"ENVMGR_CONFIG_URL": "https://user:key@example.com"},
			File:            "home write",
			ExpectedEnabled: true,
			ExpectedString:  "cfg:env-url",
		},
		{
			Case:            "names are filtered",
			Env:             map[string]string{"ENVMGR_PROFILE": "d<red>e v{{.}}\x1b"},
			File:            "h$(o)me</> write",
			ExpectedEnabled: true,
			ExpectedString:  "envmgr:dredev. <red>cfg:home!</>",
		},
		{
			Case: "names with nothing left are hidden",
			Env:  map[string]string{"ENVMGR_PROFILE": "<>"},
			File: "$$ write",
		},
		{Case: "empty file", File: ""},
		{Case: "blank first line", File: "\nhome write"},
		{Case: "oversized file is not read", File: "home write", FileSize: 4097},
		{
			Case:            "ENVMGR_HOME",
			Env:             map[string]string{"ENVMGR_HOME": custom},
			FileDir:         custom,
			File:            "home",
			ExpectedEnabled: true,
			ExpectedString:  "cfg:home",
		},
		{
			Case:            "XDG_CONFIG_HOME",
			Env:             map[string]string{"XDG_CONFIG_HOME": "xdg"},
			FileDir:         filepath.Join("xdg", "envmgr"),
			File:            "home",
			ExpectedEnabled: true,
			ExpectedString:  "cfg:home",
		},
		{
			Case:            "Windows default home",
			GOOS:            runtime.WINDOWS,
			Env:             map[string]string{"APPDATA": "roaming"},
			FileDir:         filepath.Join("roaming", "envmgr"),
			File:            "home",
			ExpectedEnabled: true,
			ExpectedString:  "cfg:home",
		},
		{Case: "Windows without APPDATA", GOOS: runtime.WINDOWS, File: "home"},
		{
			Case:            "macOS default home",
			GOOS:            runtime.DARWIN,
			FileDir:         filepath.Join("home", "Library", "Application Support", "envmgr"),
			File:            "home",
			ExpectedEnabled: true,
			ExpectedString:  "cfg:home",
		},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			goos := tc.GOOS
			if goos == "" {
				goos = runtime.LINUX
			}

			dir := tc.FileDir
			if dir == "" {
				dir = linux
			}

			size := tc.FileSize
			if size == 0 {
				size = int64(len(tc.File))
			}

			env := new(mock.Environment)
			for _, key := range []string{"ENVMGR_PROFILE", "ENVMGR_CONFIG_SERVER", "ENVMGR_CONFIG_URL", "ENVMGR_HOME", "XDG_CONFIG_HOME", "APPDATA"} {
				env.On("Getenv", key).Return(tc.Env[key])
			}
			env.On("GOOS").Return(goos)
			env.On("Home").Return("home")

			file := filepath.Join(dir, "config-server.current")
			env.On("StatFile", file).Return(runtime.FileStat{Size: size}, nil)
			env.On("StatFile", testifymock.Anything).Return(runtime.FileStat{}, errors.New("not found"))
			env.On("FileContent", file).Return(tc.File)

			envmgr := &Envmgr{}
			envmgr.Init(options.Map{}, env)

			assert.Equal(t, tc.ExpectedEnabled, envmgr.Enabled())

			if !tc.ExpectedEnabled {
				return
			}

			assert.Equal(t, tc.ExpectedString, renderTemplate(env, envmgr.Template(), envmgr))
		})
	}
}
