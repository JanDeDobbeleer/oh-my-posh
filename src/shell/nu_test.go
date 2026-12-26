package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNuFeatures(t *testing.T) {
	got := allFeatures.Lines(NU).String("// these are the features")

	want := `// these are the features
$env.TRANSIENT_PROMPT_COMMAND = {|| _omp_transient }
^$_omp_executable upgrade --auto
^$_omp_executable notice
$env.PROMPT_COMMAND_RIGHT = {|| _omp_get_prompt right }
if ('POSH_DISABLE_STREAMING' not-in $env) { _omp_enable_streaming }
_omp_enable_vimode`

	assert.Equal(t, want, got)
}

func TestNuEvalReplacesAutoloadScript(t *testing.T) {
	const userScript = "user.nu"

	tests := []struct {
		name  string
		files []string
	}{
		{name: "autoload script present", files: []string{nuAutoloadScript, userScript}},
		{name: "autoload script already removed", files: []string{userScript}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			previousPath := scriptPathCache
			t.Cleanup(func() {
				scriptPathCache = previousPath
				cache.Device.DeleteAll()
			})

			dir := t.TempDir()
			for _, file := range tc.files {
				require.NoError(t, os.WriteFile(filepath.Join(dir, file), nil, 0o600))
			}

			scriptPathCache = ""
			cache.Device.Set(nuAutoloadDir, dir, cache.INFINITE)

			env := new(mock.Environment)
			env.On("Flags").Return(&runtime.Flags{Shell: NU, Eval: true})
			env.On("GOOS").Return(runtime.LINUX)

			assert.NotEmpty(t, Init(env, 0, SecondaryPrompt{}))

			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			require.Len(t, entries, 1)
			assert.Equal(t, userScript, entries[0].Name())

			_, found := cache.Device.Get[string](nuAutoloadDir)
			assert.False(t, found, "the autoload directory must not be checked again on the next start")
		})
	}
}

func TestQuoteNuStr(t *testing.T) {
	tests := []struct {
		str      string
		expected string
	}{
		{str: "", expected: "''"},
		{str: `/tmp/"omp's dir"/oh-my-posh`, expected: `"/tmp/\"omp's dir\"/oh-my-posh"`},
		{str: `C:/tmp\omp's dir/oh-my-posh.exe`, expected: `"C:/tmp\\omp's dir/oh-my-posh.exe"`},
	}
	for _, tc := range tests {
		assert.Equal(t, tc.expected, quoteNuStr(tc.str), fmt.Sprintf("quoteNuStr: %s", tc.str))
	}
}
