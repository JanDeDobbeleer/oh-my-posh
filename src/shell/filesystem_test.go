package shell

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStrictUsesSeparateInitScript(t *testing.T) {
	defaultFlags := &runtime.Flags{Shell: BASH, ConfigPath: "default.omp.json"}
	strictFlags := &runtime.Flags{Shell: BASH, ConfigPath: "default.omp.json", Strict: true}

	assert.NotEqual(t, cacheKey(defaultFlags), cacheKey(strictFlags))
	assert.NotEqual(t, InitScriptName(defaultFlags), InitScriptName(strictFlags))
	assert.Contains(t, InitScriptName(strictFlags), ".strict.sh")
}

func TestInitScriptFollowsFeatures(t *testing.T) {
	previousPath := scriptPathCache
	t.Cleanup(func() {
		scriptPathCache = previousPath
		cache.Device.DeleteAll()
	})

	scriptPathCache = filepath.Join(t.TempDir(), "init.zsh")

	env := new(mock.Environment)
	env.On("Flags").Return(&runtime.Flags{Shell: ZSH})
	env.On("GOOS").Return(runtime.LINUX)
	env.On("Getenv", "BLE_SESSION_ID").Return("")
	env.On("IsCygwin").Return(false)

	for _, feats := range []Features{Notice, Notice | RPrompt, RPrompt} {
		Init(env, feats, SecondaryPrompt{})

		script, err := os.ReadFile(scriptPathCache)
		require.NoError(t, err)
		assert.Equal(t, generateScript(env, feats), string(script))
	}
}
