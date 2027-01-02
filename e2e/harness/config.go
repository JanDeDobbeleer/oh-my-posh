package harness

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Overlay mutates a base config map to enable a specific feature. Overlays are combined
// by applying them in order to the same base map.
type Overlay func(cfg map[string]any)

// BaseConfig returns a fresh, deterministic v4 config as a map[string]any: no git/time/
// network segments, a single left-aligned prompt block whose template renders the last
// exit code as "E2E:<code>>". Callers may apply Overlay functions to enable additional
// features before marshaling with WriteConfig.
func BaseConfig() map[string]any {
	return map[string]any{
		"version":     4,
		"final_space": true,
		"upgrade": map[string]any{
			"notice": false,
			"auto":   false,
		},
		"blocks": []any{
			map[string]any{
				"type":      "prompt",
				"alignment": "left",
				"segments": []any{
					map[string]any{
						"type":     "text",
						"style":    "plain",
						"template": "E2E:{{ .Code }}>",
					},
				},
			},
		},
	}
}

// JobCount changes the prompt to display the number of shell jobs.
func JobCount(cfg map[string]any) {
	blocks, _ := cfg["blocks"].([]any)
	block, _ := blocks[0].(map[string]any)
	segments, _ := block["segments"].([]any)
	segment, _ := segments[0].(map[string]any)
	segment["template"] = "E2E:{{ .Jobs }}>"
}

// ExecutionTime appends the duration of the last command as "TOOK:<milliseconds>ms".
func ExecutionTime(cfg map[string]any) {
	blocks, _ := cfg["blocks"].([]any)
	block, _ := blocks[0].(map[string]any)
	segments, _ := block["segments"].([]any)

	block["segments"] = append(segments, map[string]any{
		"type":     "executiontime",
		"style":    "plain",
		"template": "TOOK:{{ .Ms }}ms",
		"options":  map[string]any{"always_enabled": true},
	})
}

// Transient enables the transient prompt feature. It replaces the primary prompt with
// "TR> " once a command has been accepted.
func Transient(cfg map[string]any) {
	cfg["transient_prompt"] = map[string]any{
		"type":     "text",
		"style":    "plain",
		"template": "TR> ",
	}
}

func TransientTiming(cfg map[string]any) {
	cfg["streaming"] = 100
	cfg["transient_prompt"] = map[string]any{
		"pre_render":     false,
		"right_template": "TR-R",
		"template":       "TR:{{ if not .PromptCreatedAt.IsZero }}known{{ end }}:{{ .PromptElapsedTime }}:{{ now.UnixMilli }}> ",
	}
}

// MultiLine prepends two prompt blocks, each on its own line, so the primary prompt spans
// three logical lines ending in "E2E:<code>>". The first line runs from "ML1" to "ML1END"
// and is wider than the 120-column pty, so it wraps onto a second screen row; the second
// renders "ML2".
func MultiLine(cfg map[string]any) {
	blocks, _ := cfg["blocks"].([]any)
	last, _ := blocks[0].(map[string]any)
	last["newline"] = true

	textBlock := func(template string, newline bool) map[string]any {
		return map[string]any{
			"type":      "prompt",
			"alignment": "left",
			"newline":   newline,
			"segments": []any{
				map[string]any{
					"type":     "text",
					"style":    "plain",
					"template": template,
				},
			},
		}
	}

	cfg["blocks"] = append([]any{textBlock("ML1"+strings.Repeat("-", 130)+"ML1END", false), textBlock("ML2", true)}, blocks...)
}

// RPrompt appends a right-aligned prompt block rendering the fixed marker "RMARK".
func RPrompt(cfg map[string]any) {
	blocks, _ := cfg["blocks"].([]any)

	blocks = append(blocks, map[string]any{
		"type": "rprompt",
		"segments": []any{
			map[string]any{
				"type":     "text",
				"style":    "plain",
				"template": "RMARK",
			},
		},
	})

	cfg["blocks"] = blocks
}

// Tooltips enables a single tooltip segment rendering the fixed marker "TIP" for the
// "git" tip word.
func Tooltips(cfg map[string]any) {
	cfg["tooltips"] = []any{
		map[string]any{
			"type":     "text",
			"style":    "plain",
			"template": "TIP",
			"tips":     []any{"git"},
		},
	}
}

func ViMode(cfg map[string]any) {
	blocks, _ := cfg["blocks"].([]any)
	block, _ := blocks[0].(map[string]any)
	segments, _ := block["segments"].([]any)

	segments = append(segments, map[string]any{
		"type":     "vimode",
		"style":    "plain",
		"template": "MODE:{{ .Mode }}",
	})

	block["segments"] = segments
}

// HiddenTooltips gives the left and right prompt a segment that hides its own tooltip, "DUP-LEFT" for
// "left" and "DUP-RIGHT" for "right". Both commands also have the unrelated tooltip "SHOWN".
func HiddenTooltips(cfg map[string]any) {
	text := func(alias, template string) map[string]any {
		return map[string]any{"type": "text", "style": "plain", "alias": alias, "template": template}
	}

	tooltip := func(alias, template string, hide bool, tips ...any) map[string]any {
		segment := text(alias, template)
		segment["tips"] = tips
		segment["hide_if_segment"] = hide
		return segment
	}

	blocks, _ := cfg["blocks"].([]any)
	cfg["blocks"] = append([]any{
		map[string]any{"type": "prompt", "alignment": "left", "segments": []any{text("left", "L ")}},
		map[string]any{"type": "rprompt", "segments": []any{text("right", "RMARK")}},
	}, blocks...)
	cfg["tooltips"] = []any{
		tooltip("left", "DUP-LEFT", true, "left"),
		tooltip("right", "DUP-RIGHT", true, "right"),
		tooltip("unrelated", "SHOWN", false, "left", "right"),
	}
}

// Full combines Transient, RPrompt and Tooltips.
func Full(cfg map[string]any) {
	Transient(cfg)
	RPrompt(cfg)
	Tooltips(cfg)
}

func Streaming(cfg map[string]any) {
	cfg["streaming"] = 100
}

// Colored appends a second text segment to the primary prompt block, rendering the
// fixed marker "CLR" in foreground "#ff0000" on background "#0000ff", for asserting
// rendered screen-cell colors.
func Colored(cfg map[string]any) {
	blocks, _ := cfg["blocks"].([]any)
	block, _ := blocks[0].(map[string]any)
	segments, _ := block["segments"].([]any)

	segments = append(segments, map[string]any{
		"type":       "text",
		"style":      "plain",
		"template":   "CLR",
		"foreground": "#ff0000",
		"background": "#0000ff",
	})

	block["segments"] = segments
}

// ShellIntegration enables shell_integration at the config root, which turns on FTCS
// (Final Term Control Sequence) marks around prompt rendering and command execution.
func ShellIntegration(cfg map[string]any) {
	cfg["shell_integration"] = true
}

// WriteConfig builds a config from BaseConfig with the given overlays applied, in order,
// marshals it to JSON, writes it to a file in t.TempDir(), and returns the absolute path.
func WriteConfig(t *testing.T, overlays ...Overlay) string {
	t.Helper()

	cfg := BaseConfig()
	for _, overlay := range overlays {
		overlay(cfg)
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatalf("marshaling config: %v", err)
	}

	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("writing config: %v", err)
	}

	return path
}
