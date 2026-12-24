package cache

import (
	"bytes"
	"encoding/gob"
	"os"
	"path/filepath"
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/maps"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type (
	savedSegment  struct{ Name string }
	laterSegment  struct{ Name string }
	olderSegment  struct{ Name string }
	opaqueSegment struct{ name string }
)

const sessionFile = "session.cache"

func setupSessionFile(t *testing.T) {
	originalSession, originalCachePath, originalRegisterTypes := session, cachePath, RegisterTypes
	t.Cleanup(func() {
		session, cachePath, RegisterTypes = originalSession, originalCachePath, originalRegisterTypes
	})

	session, cachePath = nil, t.TempDir()
	Session.init(sessionFile, true)
}

func loadSessionFile() {
	session = nil
	Session.init(sessionFile, true)
}

// gob never forgets a type, so the one that was saved is always known to this process.
// Only renaming it on disk gives the store a type that still has to be registered.
func renameSavedSegment(t *testing.T, name string) {
	require.Len(t, name, len("savedSegment"), "gob stores the length of a name")

	filePath := filepath.Join(cachePath, sessionFile)
	data, err := os.ReadFile(filePath)
	require.NoError(t, err)
	require.Contains(t, string(data), "savedSegment")

	data = bytes.ReplaceAll(data, []byte("savedSegment"), []byte(name))
	require.NoError(t, os.WriteFile(filePath, data, 0o644))
}

func TestSnapshotSurvivesStore(t *testing.T) {
	cases := []struct {
		Segment   any
		Case      string
		Processes int
		Lost      bool
	}{
		{Case: "next process", Segment: &savedSegment{Name: "git"}, Processes: 1},
		{Case: "after a process that changed something else", Segment: &savedSegment{Name: "git"}, Processes: 2},
		{Case: "segment gob can't encode", Segment: &opaqueSegment{name: "git"}, Processes: 1, Lost: true},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			setupSessionFile(t)

			template := &SimpleTemplate{PWD: "~/project", SegmentsCache: maps.Simple[any]{"Git": tc.Segment}}
			Session.Set(TEMPLATECACHE, NewSnapshot(template), INFINITE)

			for process := range tc.Processes {
				Session.Set("process", process, INFINITE)
				Session.close()
				loadSessionFile()
			}

			process, OK := Session.Get[int]("process")
			require.True(t, OK, "the snapshot must not cost the rest of the store")
			assert.Equal(t, tc.Processes-1, process)

			snapshot, OK := Session.Get[*Snapshot](TEMPLATECACHE)
			require.True(t, OK)

			restored, err := snapshot.Template()
			if tc.Lost {
				assert.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, template, restored)
			assert.Contains(t, Session.Print(), `PWD:"~/project"`)
		})
	}
}

func TestOnlyReadingSnapshotNeedsSegmentTypes(t *testing.T) {
	setupSessionFile(t)

	registered := false
	RegisterTypes = func() {
		registered = true
		gob.Register(&laterSegment{})
	}

	template := &SimpleTemplate{SegmentsCache: maps.Simple[any]{"Git": &savedSegment{Name: "git"}}}
	Session.Set(TEMPLATECACHE, NewSnapshot(template), INFINITE)
	Session.close()
	renameSavedSegment(t, "laterSegment")
	loadSessionFile()

	snapshot, OK := Session.Get[*Snapshot](TEMPLATECACHE)
	require.True(t, OK)
	assert.False(t, registered)

	restored, err := snapshot.Template()
	require.NoError(t, err)
	assert.Equal(t, &laterSegment{Name: "git"}, restored.SegmentsCache["Git"])
}

func TestSessionOfOlderVersionIsKept(t *testing.T) {
	setupSessionFile(t)

	RegisterTypes = func() { gob.Register(&olderSegment{}) }
	gob.Register(&savedSegment{})

	Session.Set("config", "theme", INFINITE)
	Session.Set(TEMPLATECACHE, &SimpleTemplate{
		SegmentsCache: maps.Simple[any]{"Git": &savedSegment{Name: "git"}},
	}, INFINITE)
	Session.close()
	renameSavedSegment(t, "olderSegment")
	loadSessionFile()

	config, OK := Session.Get[string]("config")
	require.True(t, OK)
	assert.Equal(t, "theme", config)
}
