// Package ini is a minimal INI reader covering what the aws, gcp and git
// segments need: sections in file order, first key wins, values cut at the
// first # or ; and surrounded quotes trimmed, unless loaded verbatim or as git
// config.
package ini

import (
	"errors"
	"strings"
)

type File struct {
	sections map[string]*Section
	order    []*Section
}

type Section struct {
	name  string
	keys  map[string]*Key
	order []*Key
}

type Key struct {
	name  string
	value string
}

// Load parses src, cutting values at the first # or ; by default.
func Load(src string) (*File, error) {
	return parse(src, false, false)
}

// LoadVerbatim parses src keeping values as-is, without cutting at inline
// comment markers.
func LoadVerbatim(src string) (*File, error) {
	return parse(src, true, false)
}

// LoadGitConfig parses a git config file. Git matches section and key names
// case-insensitively (`git config core.fileMode false` writes fileMode), but
// not the quoted subsection, so section and key names are stored lowercased
// with the subsection left as written.
func LoadGitConfig(src string) (*File, error) {
	return parse(src, false, true)
}

func parse(src string, verbatim, gitConfig bool) (*File, error) {
	file := &File{sections: make(map[string]*Section)}

	src = strings.TrimPrefix(src, "\ufeff")
	if gitConfig {
		src = joinGitLines(src)
	}

	current := file.section("")

	for line := range strings.Lines(src) {
		line = strings.TrimSpace(line)

		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}

		if line[0] == '[' {
			name, _, found := strings.CutLast(line, "]")
			if !found {
				return nil, errors.New("unclosed section: " + line)
			}

			name = strings.TrimSpace(name[1:])
			if gitConfig {
				name = gitSectionName(name)
			}

			current = file.section(name)
			continue
		}

		delim := strings.IndexAny(line, "=:")
		if delim < 0 {
			if !gitConfig {
				return nil, errors.New("key-value delimiter not found: " + line)
			}

			// git reads a key without a value as boolean true
			delim = len(line)
			line += "=true"
		}

		name := strings.TrimSpace(line[:delim])
		value := line[delim+1:]

		switch {
		case gitConfig:
			name = strings.ToLower(name)
			value = parseGitValue(value)
		default:
			value = parseValue(value, verbatim)
		}

		if _, ok := current.keys[name]; ok {
			continue
		}

		key := &Key{name: name, value: value}
		current.keys[name] = key
		current.order = append(current.order, key)
	}

	return file, nil
}

func parseValue(value string, verbatim bool) string {
	value = strings.TrimSpace(value)

	if !verbatim {
		if i := strings.IndexAny(value, "#;"); i > -1 {
			value = strings.TrimSpace(value[:i])
		}
	}

	if len(value) > 1 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}

	return value
}

// parseGitValue exists because git quotes any value holding # or ;, such as the
// merge ref of a branch named fix/#123, and escapes backslashes. Cutting at the
// first # or ; like parseValue would truncate those values.
func parseGitValue(raw string) string {
	raw = strings.TrimSpace(raw)

	var value strings.Builder
	end := 0
	quoted := false

	for i := 0; i < len(raw); i++ {
		c := raw[i]

		switch {
		case c == '"':
			quoted = !quoted
			end = value.Len()
			continue
		case c == '\\' && i+1 < len(raw):
			i++
			c = gitEscape(raw[i])
		case quoted:
		case c == '#' || c == ';':
			return value.String()[:end]
		case c == ' ' || c == '\t':
			value.WriteByte(c)
			continue
		}

		value.WriteByte(c)
		end = value.Len()
	}

	return value.String()[:end]
}

// joinGitLines joins values that git continues on the next line with a trailing
// backslash, such as a multi-line alias. A backslash that is itself escaped or
// part of a comment doesn't continue the line.
func joinGitLines(src string) string {
	if !strings.Contains(src, "\\\n") && !strings.Contains(src, "\\\r\n") {
		return src
	}

	var joined strings.Builder
	quoted := false
	comment := false

	for i := 0; i < len(src); i++ {
		c := src[i]

		switch {
		case c == '\n':
			quoted = false
			comment = false
		case comment:
		case c == '\\':
			rest := src[i+1:]
			if strings.HasPrefix(rest, "\n") {
				i++
				continue
			}

			if strings.HasPrefix(rest, "\r\n") {
				i += 2
				continue
			}

			if rest != "" {
				joined.WriteByte(c)
				i++
				c = src[i]
			}
		case c == '"':
			quoted = !quoted
		case !quoted && (c == '#' || c == ';'):
			comment = true
		}

		joined.WriteByte(c)
	}

	return joined.String()
}

func gitEscape(c byte) byte {
	switch c {
	case 'n':
		return '\n'
	case 't':
		return '\t'
	case 'b':
		return '\b'
	default:
		return c
	}
}

func gitSectionName(name string) string {
	section, subsection, found := strings.Cut(name, `"`)
	if !found {
		return strings.ToLower(name)
	}

	return strings.ToLower(section) + `"` + subsection
}

func (f *File) section(name string) *Section {
	if section, ok := f.sections[name]; ok {
		return section
	}

	section := &Section{name: name, keys: make(map[string]*Key)}
	f.sections[name] = section
	f.order = append(f.order, section)

	return section
}

// Sections returns all sections in file order, including the unnamed default
// section.
func (f *File) Sections() []*Section {
	return f.order
}

// GetSection returns the named section, or an error when it doesn't exist.
func (f *File) GetSection(name string) (*Section, error) {
	if section, ok := f.sections[name]; ok {
		return section, nil
	}

	return nil, errors.New("section does not exist: " + name)
}

// Section returns the named section, or an empty one when it doesn't exist.
func (f *File) Section(name string) *Section {
	if section, ok := f.sections[name]; ok {
		return section
	}

	return &Section{name: name, keys: make(map[string]*Key)}
}

func (s *Section) Name() string {
	return s.name
}

// Keys returns the section's keys in file order.
func (s *Section) Keys() []*Key {
	return s.order
}

// Key returns the named key, or an empty one when it doesn't exist.
func (s *Section) Key(name string) *Key {
	if key, ok := s.keys[name]; ok {
		return key
	}

	return &Key{name: name}
}

func (k *Key) Name() string {
	return k.name
}

func (k *Key) Value() string {
	return k.value
}

func (k *Key) String() string {
	return k.value
}
