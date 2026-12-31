package gitstatus

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/go-git/go-git/v5/plumbing/format/gitignore"

	"github.com/jandedobbeleer/oh-my-posh/src/ini"
)

// loadBasePatterns returns the ignore patterns that apply repo-wide, before
// any per-directory .gitignore is layered on during the worktree walk:
// the resolved global excludes file, then CommonGitDir/info/exclude. The
// matcher lets later patterns win, and git ranks info/exclude above
// core.excludesFile.
func loadBasePatterns(opts Options, cfg *ini.File) []gitignore.Pattern {
	var patterns []gitignore.Pattern

	if global := resolveGlobalExcludesFile(cfg); global != "" {
		if ps := readIgnoreFile(global, nil); ps != nil {
			patterns = append(patterns, ps...)
		}
	}

	if ps := readIgnoreFile(filepath.Join(opts.CommonGitDir, "info", "exclude"), nil); ps != nil {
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

// splitDomain turns a walk-relative directory path into the domain slice
// gitignore.ParsePattern expects, so patterns from a nested .gitignore only
// match beneath that directory.
func splitDomain(rel string) []string {
	if rel == "" {
		return nil
	}
	return strings.Split(rel, "/")
}

// readIgnoreFile parses a gitignore-format file, returning nil when the file
// doesn't exist (a common, non-error case for every source in the chain).
func readIgnoreFile(path string, domain []string) []gitignore.Pattern {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	// git skips a leading byte order mark, which some Windows editors write
	content := strings.TrimPrefix(string(data), "\uFEFF")

	var out []gitignore.Pattern
	for line := range strings.SplitSeq(content, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, gitignore.ParsePattern(line, domain))
	}

	return out
}

// dirHasVisibleFile reports whether dir contains at least one non-ignored
// file anywhere beneath it, stopping at the first match. Used by the
// "normal" untracked mode to decide whether an untracked directory counts
// as a single untracked entry. Nested .gitignore files are layered like in
// the worktree walk, so a directory that ignores itself counts as empty. A
// nested repository always counts, whatever it contains.
func dirHasVisibleFile(dir, rel string, patterns []gitignore.Pattern) bool {
	if isNestedRepo(dir) {
		return true
	}

	if ps := readIgnoreFile(filepath.Join(dir, ".gitignore"), splitDomain(rel)); ps != nil {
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
		if matcher.Match(strings.Split(childRel, "/"), isDir) {
			continue
		}

		if isDir {
			if dirHasVisibleFile(filepath.Join(dir, de.Name()), childRel, patterns) {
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
