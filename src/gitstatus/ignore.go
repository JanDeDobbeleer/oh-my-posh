package gitstatus

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/go-git/go-git/v5/plumbing/format/gitignore"

	"github.com/jandedobbeleer/oh-my-posh/src/ini"
)

// loadBasePatterns returns the ignore patterns that apply repo-wide, before
// any per-directory .gitignore is layered on during the worktree walk:
// the resolved global excludes file, then CommonGitDir/info/exclude. The
// matcher lets later patterns win, and git ranks info/exclude above
// core.excludesFile.
func loadBasePatterns(opts Options, cfg *ini.File, ignoreCase bool) []gitignore.Pattern {
	var patterns []gitignore.Pattern

	if global := resolveGlobalExcludesFile(cfg); global != "" {
		if ps := readIgnoreFile(global, "", ignoreCase); ps != nil {
			patterns = append(patterns, ps...)
		}
	}

	if ps := readIgnoreFile(filepath.Join(opts.CommonGitDir, "info", "exclude"), "", ignoreCase); ps != nil {
		patterns = append(patterns, ps...)
	}

	return patterns
}

// resolveGlobalExcludesFile resolves core.excludesfile in the order git
// itself uses: the repo's own config, then ~/.gitconfig, then
// $XDG_CONFIG_HOME/git/config; falling back to the default
// $XDG_CONFIG_HOME/git/ignore (or ~/.config/git/ignore) location when none
// of those set it explicitly.
func resolveGlobalExcludesFile(cfg *ini.File) string {
	if cfg != nil {
		if v := cfg.Section("core").Key("excludesfile").String(); v != "" {
			return expandHome(v)
		}
	}

	home, homeErr := os.UserHomeDir()
	if homeErr == nil {
		if v := coreExcludesFileFromFile(filepath.Join(home, ".gitconfig")); v != "" {
			return expandHome(v)
		}
	}

	xdgConfigHome := os.Getenv("XDG_CONFIG_HOME")
	if xdgConfigHome == "" && homeErr == nil {
		xdgConfigHome = filepath.Join(home, ".config")
	}

	if xdgConfigHome == "" {
		return ""
	}

	if v := coreExcludesFileFromFile(filepath.Join(xdgConfigHome, "git", "config")); v != "" {
		return expandHome(v)
	}

	return filepath.Join(xdgConfigHome, "git", "ignore")
}

func coreExcludesFileFromFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}

	cfg, err := ini.LoadGitConfig(string(data))
	if err != nil {
		return ""
	}

	return cfg.Section("core").Key("excludesfile").String()
}

func expandHome(p string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return p
	}

	if p == "~" {
		return home
	}

	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		return filepath.Join(home, rest)
	}

	return p
}

// splitPath turns a walk-relative path into the slice the gitignore package
// expects, both for the path to match and for the domain that keeps the
// patterns of a nested .gitignore beneath its directory.
func splitPath(rel string, ignoreCase bool) []string {
	if rel == "" {
		return nil
	}
	if ignoreCase {
		rel = lowerASCII(rel)
	}
	return strings.Split(rel, "/")
}

// lowerASCII folds only ASCII letters, like git does for core.ignorecase.
func lowerASCII(s string) string {
	var b []byte
	for i := range len(s) {
		if s[i] < 'A' || s[i] > 'Z' {
			continue
		}
		if b == nil {
			b = []byte(s)
		}
		b[i] += 'a' - 'A'
	}
	if b == nil {
		return s
	}
	return string(b)
}

// foldPattern rewrites a pattern to match lowercased paths the way git does
// with core.ignorecase. git compares an escaped letter and a single letter in
// brackets as written, and tries a bracket range against both cases.
func foldPattern(pattern string) string {
	var out strings.Builder
	for i := 0; i < len(pattern); {
		size := 1
		switch pattern[i] {
		case '\\':
			size = charSize(pattern[i:])
			out.WriteString(pattern[i : i+size])
		case '[':
			size = foldBrackets(&out, pattern[i:])
		default:
			out.WriteString(lowerASCII(pattern[i : i+1]))
		}
		i += size
	}
	return out.String()
}

// foldBrackets writes the bracket expression at the start of s, adding the
// lowercase counterpart of every range that covers uppercase letters. It
// returns the length of the expression.
func foldBrackets(out *strings.Builder, s string) int {
	i := 1
	if i < len(s) && s[i] == '^' {
		i++
	}
	out.WriteString(s[:i])

	for first := true; i < len(s); first = false {
		if s[i] == ']' && !first {
			out.WriteByte(']')
			return i + 1
		}

		start := i
		i += charSize(s[i:])
		low := s[i-1]
		if i+1 >= len(s) || s[i] != '-' || s[i+1] == ']' {
			out.WriteString(s[start:i])
			continue
		}

		i++
		i += charSize(s[i:])
		out.WriteString(s[start:i])

		// the range ends in the middle of a multi-byte character, and adding
		// to it here would split that character
		if s[i-1] >= utf8.RuneSelf {
			continue
		}

		low, high := max(low, 'A'), min(s[i-1], 'Z')
		if low <= high {
			out.WriteString(lowerASCII(string([]byte{low, '-', high})))
		}
	}

	return i
}

// charSize returns the length of the first byte of s with its escape, if any.
func charSize(s string) int {
	if s[0] == '\\' && len(s) > 1 {
		return 2
	}
	return 1
}

// readIgnoreFile parses a gitignore-format file, returning nil when the file
// doesn't exist (a common, non-error case for every source in the chain).
// With ignoreCase the patterns only match paths split with ignoreCase too.
func readIgnoreFile(path, rel string, ignoreCase bool) []gitignore.Pattern {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	domain := splitPath(rel, ignoreCase)

	// git skips a leading byte order mark, which some Windows editors write
	content := strings.TrimPrefix(string(data), "\uFEFF")

	var out []gitignore.Pattern
	for line := range strings.SplitSeq(content, "\n") {
		line = caretNegation(strings.TrimRight(line, "\r"))
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if ignoreCase {
			line = foldPattern(line)
		}
		out = append(out, gitignore.ParsePattern(line, domain))
	}

	return out
}

// caretNegation rewrites [!...] to [^...]. git accepts both, but the matcher
// relies on filepath.Match, which takes the ! for one of the characters.
func caretNegation(pattern string) string {
	if !strings.Contains(pattern, "[!") {
		return pattern
	}

	out := []byte(pattern)
	inBrackets := false
	for i := 0; i < len(out); i++ {
		switch {
		case out[i] == '\\':
			i++
		case out[i] == ']':
			inBrackets = false
		case out[i] == '[' && !inBrackets:
			inBrackets = true
			if i+1 < len(out) && out[i+1] == '!' {
				out[i+1] = '^'
			}
		}
	}

	return string(out)
}

// dirHasVisibleFile reports whether dir contains at least one non-ignored
// file anywhere beneath it, stopping at the first match. Used by the
// "normal" untracked mode to decide whether an untracked directory counts
// as a single untracked entry. Nested .gitignore files are layered like in
// the worktree walk, so a directory that ignores itself counts as empty. A
// nested repository always counts, whatever it contains.
func dirHasVisibleFile(dir, rel string, patterns []gitignore.Pattern, ignoreCase bool) bool {
	if isNestedRepo(dir) {
		return true
	}

	if ps := readIgnoreFile(filepath.Join(dir, ".gitignore"), rel, ignoreCase); ps != nil {
		patterns = append(slices.Clip(patterns), ps...)
	}

	des, err := os.ReadDir(dir)
	if err != nil {
		return false
	}

	matcher := gitignore.NewMatcher(patterns)
	for _, de := range des {
		if de.Name() == gitDirName {
			continue
		}

		childRel := rel + "/" + de.Name()
		isDir := de.IsDir()
		if matcher.Match(splitPath(childRel, ignoreCase), isDir) {
			continue
		}

		if isDir {
			if dirHasVisibleFile(filepath.Join(dir, de.Name()), childRel, patterns, ignoreCase) {
				return true
			}
			continue
		}

		if isTrackableFile(de.Type()) {
			return true
		}
	}

	return false
}
