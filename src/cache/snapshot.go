package cache

import (
	"bytes"
	"encoding/gob"
	"fmt"

	"github.com/jandedobbeleer/oh-my-posh/src/log"
)

// RegisterTypes makes all segments known to gob. That takes longer than loading a store,
// so it waits until something that holds segments has to be decoded.
var RegisterTypes = func() {}

// Snapshot hands the template data of the primary prompt to the extra prompts. It encodes
// itself apart from the store it is in, so other prompts can load and save that store
// without knowing the segments' types.
type Snapshot struct {
	template *SimpleTemplate
	encoded  []byte
}

func NewSnapshot(template *SimpleTemplate) *Snapshot {
	return &Snapshot{template: template}
}

func (s *Snapshot) Template() (*SimpleTemplate, error) {
	if s.template != nil {
		return s.template, nil
	}

	RegisterTypes()

	template := new(SimpleTemplate)
	if err := gob.NewDecoder(bytes.NewReader(s.encoded)).Decode(template); err != nil {
		return nil, err
	}

	return template, nil
}

func (s *Snapshot) GobEncode() ([]byte, error) {
	if s.template == nil {
		return s.encoded, nil
	}

	for _, segment := range s.template.SegmentsCache {
		gob.Register(segment)
	}

	var data bytes.Buffer
	if err := gob.NewEncoder(&data).Encode(s.template); err != nil {
		// Returning the error would discard everything else in the store as well.
		log.Error(err)
		return nil, nil
	}

	return data.Bytes(), nil
}

func (s *Snapshot) GobDecode(data []byte) error {
	s.encoded = bytes.Clone(data)
	return nil
}

// Format shows the template instead of its encoding in the log and in `cache show`.
func (s *Snapshot) Format(state fmt.State, verb rune) {
	template, err := s.Template()
	if err != nil {
		fmt.Fprint(state, err)
		return
	}

	fmt.Fprintf(state, fmt.FormatString(state, verb), template)
}
