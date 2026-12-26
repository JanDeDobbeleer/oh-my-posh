package segments

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"
	"github.com/jandedobbeleer/oh-my-posh/src/segments/options"
	"github.com/stretchr/testify/assert"
)

func TestTalosctlSegment(t *testing.T) {
	cases := []struct {
		EnvError        error
		Case            string
		ActiveConfig    string
		EnvPath         string
		EnvConfig       string
		ExpectedString  string
		ExpectedEnabled bool
	}{
		{
			Case:            "happy path",
			ExpectedEnabled: true,
			ActiveConfig:    "context: context-name",
			ExpectedString:  "context-name",
		},
		{
			Case:            "no active config",
			ExpectedEnabled: false,
		},
		{
			Case:            "empty config",
			ActiveConfig:    "",
			ExpectedEnabled: false,
		},
		{
			Case:            "bad config",
			ActiveConfig:    "other-yaml: not-expected",
			ExpectedEnabled: false,
		},
		{
			Case:            "TALOSCONFIG overrides home config",
			ActiveConfig:    "context: home-context",
			EnvPath:         "/configs/talosconfig",
			EnvConfig:       "context: lab-cluster",
			ExpectedEnabled: true,
			ExpectedString:  "lab-cluster",
		},
		{
			Case:            "TALOSCONFIG without a home config",
			EnvPath:         "talosconfig",
			EnvConfig:       "context: lab-cluster",
			ExpectedEnabled: true,
			ExpectedString:  "lab-cluster",
		},
		{
			Case:            "TALOSCONFIG points to a missing file",
			ActiveConfig:    "context: home-context",
			EnvPath:         "missing",
			EnvError:        errors.New("no such file"),
			ExpectedEnabled: true,
			ExpectedString:  "home-context",
		},
		{
			Case:            "TALOSCONFIG points to an empty file",
			ActiveConfig:    "context: home-context",
			EnvPath:         "empty",
			ExpectedEnabled: false,
		},
	}

	for _, tc := range cases {
		env := new(mock.Environment)
		env.On("Home").Return("home")
		env.On("Getenv", "TALOSCONFIG").Return(tc.EnvPath)
		fcPath := filepath.Join("home", ".talos", "config")
		env.On("FileContent", fcPath).Return(tc.ActiveConfig)
		if tc.EnvPath != "" {
			env.On("StatFile", tc.EnvPath).Return(runtime.FileStat{}, tc.EnvError)
			env.On("FileContent", tc.EnvPath).Return(tc.EnvConfig)
		}

		talos := TalosCTL{}
		talos.Init(options.Map{}, env)

		assert.Equal(t, tc.ExpectedEnabled, talos.Enabled(), tc.Case)
		if tc.ExpectedEnabled {
			assert.Equal(t, tc.ExpectedString, renderTemplate(env, talos.Template(), talos), tc.Case)
		}
	}
}

func TestGetTalosctlActiveConfig(t *testing.T) {
	cases := []struct {
		Case           string
		ActiveConfig   string
		ExpectedString string
		ExpectedError  string
	}{
		{
			Case:           "happy path",
			ActiveConfig:   "context: context-name",
			ExpectedString: "context: context-name",
		},
		{
			Case:          "no active config",
			ActiveConfig:  "",
			ExpectedError: "no active config found",
		},
	}

	for _, tc := range cases {
		env := new(mock.Environment)
		env.On("Home").Return("home")
		configPath := filepath.Join("home", ".talos")
		contentPath := filepath.Join(configPath, "config")
		env.On("FileContent", contentPath).Return(tc.ActiveConfig)

		talos := TalosCTL{}
		talos.Init(options.Map{}, env)

		got, err := talos.getActiveConfig(configPath)
		assert.Equal(t, tc.ExpectedString, got, tc.Case)
		if len(tc.ExpectedError) > 0 {
			assert.EqualError(t, err, tc.ExpectedError, tc.Case)
		} else {
			assert.NoError(t, err, tc.Case)
		}
	}
}
