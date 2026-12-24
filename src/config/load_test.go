package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jandedobbeleer/oh-my-posh/src/segments/options"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeExtendsFixture(t *testing.T, path, contents string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o644))
}

// The distinguishing fields are all strings: merge() only skips a field when
// it is the Go zero value (see isZeroValue in merge.go), and for bool/int
// fields the zero value (false/0) is indistinguishable from "not set in this
// hop's JSON", so a bool or int field would always be clobbered by a later,
// unset hop. String fields don't have that problem, so they reliably prove
// which hop contributed which value.
func TestParseExtendsChainThreeLevels(t *testing.T) {
	dir := t.TempDir()

	writeExtendsFixture(t, filepath.Join(dir, "c.omp.json"), `{
	"accent_color": "#ff0000"
}`)

	writeExtendsFixture(t, filepath.Join(dir, "b.omp.json"), `{
	"extends": "c.omp.json",
	"pwd": "/from/b"
}`)

	aPath := filepath.Join(dir, "a.omp.json")
	writeExtendsFixture(t, aPath, `{
	"extends": "b.omp.json",
	"console_title_template": "hello"
}`)

	cfg, err := Parse(aPath)
	require.NoError(t, err)
	require.NotNil(t, cfg)

	assert.Equal(t, "#ff0000", string(cfg.AccentColor), "field from the deepest (C) config should be merged")
	assert.Equal(t, "/from/b", cfg.PWD, "field from the middle (B) config should be merged")
	assert.Equal(t, "hello", cfg.ConsoleTitleTemplate, "field from the top-level (A) config should be merged")
}

// TestParseExtendsRelativePathPerHop proves that a relative extends path
// declared inside a non-top-level config is resolved against that config's
// own directory, not the directory of the config that started the chain.
func TestParseExtendsRelativePathPerHop(t *testing.T) {
	dir := t.TempDir()

	// c.omp.json lives two directories deeper than a.omp.json, so resolving
	// b.omp.json's "extends" against a.omp.json's directory (the bug) would
	// look for it in the wrong place and fail to find it.
	writeExtendsFixture(t, filepath.Join(dir, "level1", "level2", "c.omp.json"), `{
	"accent_color": "#ff0000"
}`)

	writeExtendsFixture(t, filepath.Join(dir, "level1", "b.omp.json"), `{
	"extends": "level2/c.omp.json",
	"pwd": "/from/b"
}`)

	aPath := filepath.Join(dir, "a.omp.json")
	writeExtendsFixture(t, aPath, `{
	"extends": "level1/b.omp.json",
	"console_title_template": "hello"
}`)

	cfg, err := Parse(aPath)
	require.NoError(t, err)
	require.NotNil(t, cfg)

	assert.Equal(t, "#ff0000", string(cfg.AccentColor), "C's relative extends should resolve against B's own directory")
	assert.Equal(t, "/from/b", cfg.PWD)
	assert.Equal(t, "hello", cfg.ConsoleTitleTemplate)
}

// TestParseExtendsKeepsOverrides proves that the config that starts a chain
// overrides everything below it, whatever the configs in between mention.
func TestParseExtendsKeepsOverrides(t *testing.T) {
	const theme = `{"blocks": [
	{"type": "prompt", "alignment": "left", "segments": [{"type": "path"}, {"type": "git", "min_width": 5}]},
	{"type": "prompt", "alignment": "right", "segments": [{"type": "time", "options": {"time_format": "15:04"}}]}
]}`

	cases := []struct {
		files    map[string]string
		expected *Config
		name     string
	}{
		{
			name: "base config without blocks",
			files: map[string]string{
				"main.json": `{"extends": "base.json", "blocks": [{"type": "prompt", "alignment": "left", "segments": [{"type": "path"}]}]}`,
				"base.json": `{"palette": {"red": "#ff0000"}}`,
			},
			expected: &Config{Blocks: []*Block{
				{Type: Prompt, Alignment: Left, Segments: []*Segment{{Type: PATH}}},
			}},
		},
		{
			name: "config in between without blocks or settings",
			files: map[string]string{
				"main.json": `{"extends": "colors.json", "final_space": true, "blocks": [
	{"type": "prompt", "alignment": "left", "newline": true, "segments": [{"type": "git", "min_width": 10}]}
]}`,
				"colors.json": `{"extends": "base.json", "palette": {"red": "#ff0000"}}`,
				"base.json":   theme,
			},
			expected: &Config{FinalSpace: true, Blocks: []*Block{
				{Type: Prompt, Alignment: Left, Newline: true, Segments: []*Segment{{Type: PATH}, {Type: GIT, MinWidth: 10}}},
				{Type: Prompt, Alignment: Right, Segments: []*Segment{{Type: TIME, Options: options.Map{"time_format": "15:04"}}}},
			}},
		},
		{
			name: "config in between overrides by index",
			files: map[string]string{
				"main.json": `{"extends": "between.json", "blocks": [
	{"index": 1, "segments": [{"type": "path", "index": 1, "alias": "Folder"}]},
	{"type": "prompt", "alignment": "right", "segments": [{"type": "time", "min_width": 10}]}
]}`,
				"between.json": `{"extends": "base.json", "blocks": [
	{"index": 2, "segments": [{"type": "time", "index": 1, "max_width": 20}]},
	{"index": 1, "segments": [{"type": "git", "min_width": 0}]}
]}`,
				"base.json": theme,
			},
			expected: &Config{Blocks: []*Block{
				{Type: Prompt, Alignment: Left, Index: 1, Segments: []*Segment{{Type: PATH, Index: 1, Alias: "Folder"}, {Type: GIT}}},
				{Type: Prompt, Alignment: Right, Index: 2, Segments: []*Segment{
					{Type: TIME, Index: 1, MinWidth: 10, MaxWidth: 20, Options: options.Map{"time_format": "15:04"}},
				}},
			}},
		},
		{
			name: "legacy properties in TOML",
			files: map[string]string{
				"main.toml": `extends = "between.toml"
blocks = [{ type = "prompt", alignment = "right", segments = [{ type = "time", properties = { time_format = "15:04:05" } }] }]`,
				"between.toml": `extends = "base.toml"
blocks = [{ type = "prompt", alignment = "right", segments = [{ type = "time", options = { time_format = "3:04" } }] }]`,
				"base.toml": `blocks = [{ type = "prompt", alignment = "right", segments = [{ type = "time", properties = { cache_duration = "1h" } }] }]`,
			},
			expected: &Config{Blocks: []*Block{
				{Type: Prompt, Alignment: Right, Segments: []*Segment{
					{Type: TIME, Options: options.Map{"time_format": "15:04:05", "cache_duration": "1h"}},
				}},
			}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()

			var main string
			for name, contents := range tc.files {
				path := writeConfigFile(t, dir, name, contents)
				if strings.HasPrefix(name, "main.") {
					main = path
				}
			}

			cfg, err := Parse(main)
			require.NoError(t, err)

			assert.Equal(t, tc.expected.FinalSpace, cfg.FinalSpace)
			require.EqualExportedValues(t, tc.expected.Blocks, cfg.Blocks)
			assert.Equal(t, tc.expected.Blocks[0].Segments[0].Name(), cfg.Blocks[0].Segments[0].Name())
		})
	}
}

// TestParseExtendsCycleDoesNotHang proves that a circular extends chain
// (A extends B extends A) terminates instead of looping forever, and that
// the fields merged before the cycle was detected are still applied.
func TestParseExtendsCycleDoesNotHang(t *testing.T) {
	dir := t.TempDir()

	aPath := filepath.Join(dir, "a.omp.json")
	writeExtendsFixture(t, aPath, `{
	"extends": "b.omp.json",
	"console_title_template": "hello"
}`)

	writeExtendsFixture(t, filepath.Join(dir, "b.omp.json"), `{
	"extends": "a.omp.json",
	"pwd": "/from/b"
}`)

	type result struct {
		cfg *Config
		err error
	}

	done := make(chan result, 1)

	go func() {
		cfg, err := Parse(aPath)
		done <- result{cfg: cfg, err: err}
	}()

	select {
	case res := <-done:
		require.NoError(t, res.err)
		require.NotNil(t, res.cfg)

		assert.Equal(t, "hello", res.cfg.ConsoleTitleTemplate, "fields merged before the cycle was detected should survive")
		assert.Equal(t, "/from/b", res.cfg.PWD)
	case <-time.After(5 * time.Second):
		t.Fatal("Parse did not return, circular extends was not detected")
	}
}

func writeConfigFile(t *testing.T, dir, name, contents string) string {
	t.Helper()

	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	return file
}

// TestParseExtendsPreservesUnsetScalarFields exercises merge() through the
// real Parse() pipeline (not hand-built structs), because presence tracking
// only exists once a config has gone through read()'s decode step. It proves
// two things for a bool field (Config.FinalSpace) and an int field
// (Segment.MinWidth):
//   - a field the extending (override) config never mentions no longer
//     clobbers the base config's explicitly set value (the reported bug).
//   - a field the extending config explicitly sets - including to its zero
//     value - still overrides the base config's value, unchanged behavior.
//
// Config, Block, and Segment have no exported uint/float scalar field, so the
// explicit-zero-override case is demonstrated with Segment.MinWidth (an int)
// instead; the same presence-aware code path (skipField/isScalarKind in
// merge.go) handles bool/int/uint/float identically.
func TestParseExtendsPreservesUnsetScalarFields(t *testing.T) {
	const base = `{
		"version": 3,
		"final_space": true,
		"blocks": [
			{
				"type": "prompt",
				"alignment": "left",
				"segments": [
					{ "type": "path", "min_width": 5 }
				]
			}
		]
	}`

	cases := []struct {
		name               string
		override           string
		expectedFinalSpace bool
		expectedMinWidth   int
	}{
		{
			name: "omitted fields fall back to the base config's values",
			override: `{
				"version": 3,
				"extends": "base.json",
				"blocks": [
					{
						"type": "prompt",
						"alignment": "left",
						"segments": [
							{ "type": "path" }
						]
					}
				]
			}`,
			expectedFinalSpace: true,
			expectedMinWidth:   5,
		},
		{
			name: "explicit false/zero overrides still win",
			override: `{
				"version": 3,
				"extends": "base.json",
				"final_space": false,
				"blocks": [
					{
						"type": "prompt",
						"alignment": "left",
						"segments": [
							{ "type": "path", "min_width": 0 }
						]
					}
				]
			}`,
			expectedFinalSpace: false,
			expectedMinWidth:   0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()

			writeConfigFile(t, dir, "base.json", base)
			overridePath := writeConfigFile(t, dir, "override.json", tc.override)

			cfg, err := Parse(overridePath)
			require.NoError(t, err)

			assert.Equal(t, tc.expectedFinalSpace, cfg.FinalSpace)
			require.Len(t, cfg.Blocks, 1)
			require.Len(t, cfg.Blocks[0].Segments, 1)
			assert.Equal(t, tc.expectedMinWidth, cfg.Blocks[0].Segments[0].MinWidth)
		})
	}
}
