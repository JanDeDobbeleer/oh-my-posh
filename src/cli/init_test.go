package cli

import (
	"path/filepath"
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/cmdtree"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/path"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetFullCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.Equal(t, home, path.Home())

	outsideHome := filepath.Join(t.TempDir(), "theme.omp.json")
	siblingOfHome := home + "-sibling"

	cases := []struct {
		Case     string
		Expected string
		Args     []string
	}{
		{Case: "no flags", Args: []string{"init", "bash"}, Expected: "omp init bash"},
		{Case: "local flag", Args: []string{"init", "bash", "--strict"}, Expected: "omp init bash --strict"},
		{Case: "path outside home", Args: []string{"init", "bash", "--config", outsideHome}, Expected: "omp init bash --config=" + filepath.ToSlash(outsideHome)},
		{
			Case:     "path in home",
			Args:     []string{"init", "bash", "--config", filepath.Join(home, "theme.omp.json")},
			Expected: "omp init bash --config=~/theme.omp.json",
		},
		{Case: "path next to home", Args: []string{"init", "bash", "--config", siblingOfHome}, Expected: "omp init bash --config=" + filepath.ToSlash(siblingOfHome)},
		{
			Case:     "URL",
			Args:     []string{"init", "bash", "--config", "https://example.com/theme.omp.json"},
			Expected: "omp init bash --config=https://example.com/theme.omp.json",
		},
		{Case: "theme name", Args: []string{"init", "bash", "--config", "jandedobbeleer"}, Expected: "omp init bash --config=jandedobbeleer"},
		{Case: "empty config", Args: []string{"init", "bash", "--config", ""}, Expected: "omp init bash"},
		{
			Case:     "config before the subcommand, with a local flag",
			Args:     []string{"--config", "jandedobbeleer", "init", "bash", "--strict"},
			Expected: "omp init bash --strict --config=jandedobbeleer",
		},
		{Case: "deprecated root init", Args: []string{"--init", "--config", "jandedobbeleer"}, Expected: "omp --init --config=jandedobbeleer"},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			var got, config string
			var strict, initialize bool

			record := func(cmd *cmdtree.Command, args []string) { got = getFullCommand(cmd, args) }

			root := &cmdtree.Command{Use: "omp", Run: record}
			root.PersistentFlags().StringVarP(&config, "config", "c", "", "")
			root.Flags().BoolVar(&initialize, "init", false, "")

			sub := &cmdtree.Command{Use: "init", Run: record}
			sub.Flags().BoolVar(&strict, "strict", false, "")
			root.AddCommand(sub)

			root.SetArgs(tc.Args)
			require.NoError(t, root.Execute())
			assert.Equal(t, tc.Expected, got)
		})
	}
}

func TestGetInitCommand(t *testing.T) {
	cases := []struct {
		Case     string
		Expected string
		Args     []string
	}{
		{Case: "no flags", Args: []string{"init", "bash"}, Expected: "omp init bash"},
		{
			Case:     "PowerShell calling itself",
			Args:     []string{"init", "pwsh", "--config=jandedobbeleer", "--print", "--strict", "--eval"},
			Expected: "omp init pwsh --strict --eval --config=jandedobbeleer",
		},
		{Case: "Elvish calling itself", Args: []string{"init", "elvish", "--config=", "--print"}, Expected: "omp init elvish"},
		{Case: "debug", Args: []string{"init", "bash", "--debug", "--strict"}, Expected: "omp init bash --strict"},
		{Case: "silent", Args: []string{"init", "bash", "--silent"}, Expected: "omp init bash"},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			var got string

			root := &cmdtree.Command{Use: "omp"}
			root.PersistentFlags().String("config", "", "")
			root.PersistentFlags().BoolVar(new(bool), "silent", false, "")

			sub := &cmdtree.Command{Use: "init", Run: func(cmd *cmdtree.Command, args []string) { got = getInitCommand(cmd, args) }}
			for _, name := range []string{"print", "debug", "strict", "eval"} {
				sub.Flags().BoolVar(new(bool), name, false, "")
			}

			root.AddCommand(sub)
			root.SetArgs(tc.Args)

			require.NoError(t, root.Execute())
			assert.Equal(t, tc.Expected, got)
		})
	}
}
