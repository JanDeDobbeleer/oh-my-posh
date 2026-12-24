package config

import (
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/maps"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Extra prompts read the primary prompt's segments from a snapshot, and one that can't be
// encoded costs them all segments.
func TestSnapshotKeepsEverySegment(t *testing.T) {
	for segmentType, newWriter := range Segments {
		t.Run(string(segmentType), func(t *testing.T) {
			writer := newWriter()

			encoded, err := cache.NewSnapshot(&cache.SimpleTemplate{
				SegmentsCache: maps.Simple[any]{"Segment": writer},
			}).GobEncode()
			require.NoError(t, err)

			snapshot := new(cache.Snapshot)
			require.NoError(t, snapshot.GobDecode(encoded))

			restored, err := snapshot.Template()
			require.NoError(t, err)
			assert.IsType(t, writer, restored.SegmentsCache["Segment"])
		})
	}
}
