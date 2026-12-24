package config

import "fmt"

type BlockType string

type BlockAlignment string

// Overflow defines how to handle a right block that overflows with the previous block
type Overflow string

const (
	Prompt  BlockType = "prompt"
	RPrompt BlockType = "rprompt"

	Left  BlockAlignment = "left"
	Right BlockAlignment = "right"

	Break Overflow = "break"
	Hide  Overflow = "hide"
)

type Block struct {
	presentFields   map[string]bool
	Type            BlockType      `json:"type,omitempty" toml:"type,omitempty" yaml:"type,omitempty"`
	Alignment       BlockAlignment `json:"alignment,omitempty" toml:"alignment,omitempty" yaml:"alignment,omitempty"`
	Filler          string         `json:"filler,omitempty" toml:"filler,omitempty" yaml:"filler,omitempty"`
	Overflow        Overflow       `json:"overflow,omitempty" toml:"overflow,omitempty" yaml:"overflow,omitempty"`
	LeadingDiamond  string         `json:"leading_diamond,omitempty" toml:"leading_diamond,omitempty" yaml:"leading_diamond,omitempty"`
	TrailingDiamond string         `json:"trailing_diamond,omitempty" toml:"trailing_diamond,omitempty" yaml:"trailing_diamond,omitempty"`
	Segments        []*Segment     `json:"segments,omitempty" toml:"segments,omitempty" yaml:"segments,omitempty"`
	Newline         bool           `json:"newline,omitempty" toml:"newline,omitempty" yaml:"newline,omitempty"`
	Force           bool           `json:"force,omitempty" toml:"force,omitempty" yaml:"force,omitempty"`
	RestartCycle    bool           `json:"restart_cycle,omitempty" toml:"restart_cycle,omitempty" yaml:"restart_cycle,omitempty"`
	Index           int            `json:"index,omitempty" toml:"index,omitempty" yaml:"index,omitempty"`
}

func (b *Block) position() int {
	return b.Index
}

func (b *Block) key() string {
	// alignment is optional for an rprompt and has no effect on it, and only one can be rendered
	if b.Type == RPrompt {
		return string(b.Type)
	}

	return fmt.Sprintf("%s-%s", b.Type, b.Alignment)
}

// A nil presentFields map means presence was never recorded, in which case every
// field is treated as present, preserving merge's legacy unconditional-overwrite
// behavior for such blocks. name is the json tag key.
func (b *Block) fieldPresent(name string) bool {
	if b.presentFields == nil {
		return true
	}

	return b.presentFields[name]
}
