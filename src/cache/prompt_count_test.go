package cache

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPromptCount(t *testing.T) {
	cases := []struct {
		Case     string
		Prompts  []bool
		Expected []int
		Persist  bool
	}{
		{Case: "primary prompts", Persist: true, Prompts: []bool{true, true, true}, Expected: []int{1, 2, 3}},
		{Case: "other prompts share the primary's count", Persist: true, Prompts: []bool{true, false, true, false}, Expected: []int{1, 1, 2, 2}},
		{Case: "no primary prompt yet", Persist: true, Prompts: []bool{false}, Expected: []int{0}},
		{Case: "not persisted", Prompts: []bool{true, true, false}, Expected: []int{1, 1, 0}},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			setupPromptCount(t, tc.Persist)

			for i, isPrimary := range tc.Prompts {
				assert.Equal(t, tc.Expected[i], PromptCount(isPrimary))
			}
		})
	}
}

func TestPromptCountAtTheSameTime(t *testing.T) {
	setupPromptCount(t, true)

	const prompts = 50

	var wg sync.WaitGroup
	for range prompts {
		wg.Go(func() { PromptCount(true) })
	}

	wg.Wait()

	assert.Equal(t, prompts, PromptCount(false))
}

func setupPromptCount(t *testing.T, persisted bool) {
	t.Helper()

	previousPath, previousPersist := promptCountPath, persist
	t.Cleanup(func() { promptCountPath, persist = previousPath, previousPersist })

	promptCountPath = filepath.Join(t.TempDir(), "session.count")
	persist = persisted
}
