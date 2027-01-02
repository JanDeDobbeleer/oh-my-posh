package gitstatus

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLoadParity builds throwaway repos with the real git CLI and asserts
// that Load's Result matches what parsePorcelainV2 extracts from
// `git status --porcelain=2 --branch` for the same repo state.
func TestLoadParity(t *testing.T) {
	skipIfNoGit(t)
	hermeticHome(t)

	cases := []struct {
		Setup         func(t *testing.T, dir string)
		Name          string
		UntrackedMode string
	}{
		{Name: "clean", Setup: setupClean},
		{Name: "dirty mix", Setup: setupDirtyMix},
		{Name: "dirty mix, untracked mode all", Setup: setupDirtyMix, UntrackedMode: "all"},
		{Name: "dirty mix, untracked mode no", Setup: setupDirtyMix, UntrackedMode: "no"},
		{Name: "merge conflict both modified (UU)", Setup: setupConflictUU},
		{Name: "merge conflict both added (AA)", Setup: setupConflictAA},
		{Name: "every kind of merge conflict", Setup: setupConflictKinds},
		{Name: "detached HEAD", Setup: setupDetached},
		{Name: "ahead and behind", Setup: setupAheadBehind},
		{Name: "upstream gone", Setup: setupUpstreamGone},
		{Name: "ahead, branch name with #", Setup: setupAheadHashBranch},
		{Name: "unborn branch", Setup: setupUnborn},
		{Name: "intent to add", Setup: setupIntentToAdd},
		{Name: "assume unchanged", Setup: setupAssumeUnchanged},
		{Name: "tracked file replaced by directory", Setup: setupFileToDir},
		{Name: "tracked directory replaced by file", Setup: setupDirToFile},
		{Name: "index.skipHash zero trailer", Setup: setupSkipHash},
		{Name: "index version 4", Setup: setupIndexV4},
		{Name: "ignore files with a byte order mark", Setup: setupIgnoreBOM},
		{Name: "fully packed objects", Setup: setupPacked},
		{Name: "packed ahead and behind", Setup: setupPackedAheadBehind},
		{Name: "staged delete only", Setup: setupStagedDelete},
		{Name: "staged mode change", Setup: setupStagedModeChange},
		{Name: "conflict in fresh subdirectory", Setup: setupConflictInSubdir},
		{Name: "working mode change", Setup: setupWorkingModeChange},
		{Name: "working mode change, core.fileMode false", Setup: setupWorkingModeChangeFileModeOff},
		{Name: "nested repositories", Setup: setupNestedRepos},
		{Name: "nested repositories, untracked mode all", Setup: setupNestedRepos, UntrackedMode: "all"},
		{Name: "nested repositories, untracked mode no", Setup: setupNestedRepos, UntrackedMode: "no"},
		{Name: "linked worktree in the repository", Setup: setupInnerWorktree},
		{Name: "linked worktree in the repository, untracked mode all", Setup: setupInnerWorktree, UntrackedMode: "all"},
		{Name: "repository in a tracked directory", Setup: setupRepoInTrackedDir},
		{Name: "repository in a tracked directory, untracked mode all", Setup: setupRepoInTrackedDir, UntrackedMode: "all"},
		{Name: "directories with a broken .git", Setup: setupBrokenGitDirs},
		{Name: "directories with a broken .git, untracked mode all", Setup: setupBrokenGitDirs, UntrackedMode: "all"},
		{Name: "ignore patterns in another case, core.ignorecase true", Setup: setupIgnoreCase("true")},
		{Name: "ignore patterns in another case, core.ignorecase true, untracked mode all", Setup: setupIgnoreCase("true"), UntrackedMode: "all"},
		{Name: "ignore patterns in another case, core.ignorecase false", Setup: setupIgnoreCase("false")},
		{Name: "ignore patterns in another case, core.ignorecase false, untracked mode all", Setup: setupIgnoreCase("false"), UntrackedMode: "all"},
		{Name: "core.ignorecase true, single letter in brackets", Setup: setupIgnorePattern("true", "*.py[COD]", "a.pyc")},
		{Name: "core.ignorecase true, negated single letter in brackets", Setup: setupIgnorePattern("true", "[^Q]y.bin", "qy.bin")},
		{Name: "core.ignorecase true, range negated with an exclamation mark", Setup: setupIgnorePattern("true", "[!A-Z]*.txt", "notes.txt")},
		{Name: "core.ignorecase true, range up to a non-ASCII letter", Setup: setupIgnorePattern("true", "[A-é]*.txt", "notes.txt")},
		{Name: "core.ignorecase false, [!...] with a file outside the brackets", Setup: setupIgnorePattern("false", "[!0-9][!0-9]*.log", "debug.log")},
		{Name: "core.ignorecase false, [!...] with a file inside the brackets", Setup: setupIgnorePattern("false", "[!0-9]*.log", "1.log")},
		{Name: "core.ignorecase false, literal ! in brackets", Setup: setupIgnorePattern("false", "[[!]x.txt", "!x.txt")},
		{Name: "core.ignorecase false, escaped bracket before !", Setup: setupIgnorePattern("false", `\[!a]x.txt`, "[^a]x.txt")},
	}

	// Every case runs under both stat strategies: the in-walk comparison
	// (Windows default) and the flat lstat pool (everywhere else), so each
	// platform's CI exercises the other's code path too.
	for _, inWalk := range []bool{true, false} {
		name := "flat-stat"
		if inWalk {
			name = "stat-in-walk"
		}

		t.Run(name, func(t *testing.T) {
			previous := statInWalk
			statInWalk = inWalk
			t.Cleanup(func() { statInWalk = previous })

			for _, tc := range cases {
				t.Run(tc.Name, func(t *testing.T) {
					dir := t.TempDir()
					initGitRepo(t, dir)
					tc.Setup(t, dir)
					assertParity(t, dir, tc.UntrackedMode)
				})
			}
		})
	}
}

// TestLoadFallsBackOnInexactRename covers the C4 contract decision: a
// staged rename whose content also changed leaves an unpaired add and an
// unpaired delete, which git may pair through similarity detection. The
// engine cannot, so it must error into the exec fallback instead of
// reporting A+D where git reports R.
func TestLoadFallsBackOnInexactRename(t *testing.T) {
	skipIfNoGit(t)
	hermeticHome(t)

	dir := t.TempDir()
	initGitRepo(t, dir)

	writeFile(t, dir, "old-name.txt", "a body large enough for gits similarity detection to pair the rename\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	runGit(t, dir, "mv", "old-name.txt", "new-name.txt")
	writeFile(t, dir, "new-name.txt", "a body large enough for gits similarity detection to pair the rename, edited\n")
	runGit(t, dir, "add", "new-name.txt")

	_, err := Load(Options{
		WorktreeGitDir: gitPath(t, dir, "--git-dir"),
		CommonGitDir:   gitPath(t, dir, "--git-common-dir"),
		RepoRoot:       gitPath(t, dir, "--show-toplevel"),
	})
	assert.Error(t, err)
}

// TestLoadParityTypechangeSymlink replaces a tracked file with a symlink:
// porcelain reports T, which both engines must count as nothing. Skipped on
// Windows, where creating symlinks requires elevated privileges.
func TestLoadParityTypechangeSymlink(t *testing.T) {
	if runtime.GOOS == goosWindows {
		t.Skip("symlink creation requires privileges on Windows")
	}
	skipIfNoGit(t)
	hermeticHome(t)

	dir := t.TempDir()
	initGitRepo(t, dir)

	writeFile(t, dir, "target.txt", "target\n")
	writeFile(t, dir, "swap.txt", "file\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	require.NoError(t, os.Remove(filepath.Join(dir, "swap.txt")))
	require.NoError(t, os.Symlink("target.txt", filepath.Join(dir, "swap.txt")))

	assertParity(t, dir, "")
}

// TestLoadParityLinkedWorktree exercises a `git worktree add` checkout,
// where WorktreeGitDir (HEAD/index) and CommonGitDir (objects/refs) live in
// different places on disk.
func TestLoadParityLinkedWorktree(t *testing.T) {
	skipIfNoGit(t)
	hermeticHome(t)

	main := t.TempDir()
	initGitRepo(t, main)
	writeFile(t, main, "a.txt", "a\n")
	runGit(t, main, "add", ".")
	runGit(t, main, "commit", "-q", "-m", "base")

	worktree := filepath.Join(t.TempDir(), "wt")
	runGit(t, main, "worktree", "add", "-q", "-b", "wt", worktree)

	writeFile(t, worktree, "b.txt", "b\n")
	runGit(t, worktree, "add", "b.txt")
	writeFile(t, worktree, "untracked.txt", "u\n")

	assertParity(t, worktree, "")
}

// TestLoadParityExcludePrecedence negates a global excludes pattern from
// info/exclude, which git ranks above core.excludesFile.
func TestLoadParityExcludePrecedence(t *testing.T) {
	skipIfNoGit(t)
	hermeticHome(t)

	dir := t.TempDir()
	initGitRepo(t, dir)

	writeFile(t, dir, "a.txt", "a\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	writeFile(t, os.Getenv("XDG_CONFIG_HOME"), "git/ignore", "*.log\n")
	writeFile(t, gitPath(t, dir, "--git-dir"), "info/exclude", "!keep.log\n")
	writeFile(t, dir, "keep.log", "kept\n")
	writeFile(t, dir, "drop.log", "dropped\n")

	assertParity(t, dir, "")
}

// TestLoadParityGlobalExcludesFile sets the global excludes file with the
// key name spelled as in the git docs, which `git config` writes verbatim:
// git matches config key names case-insensitively.
func TestLoadParityGlobalExcludesFile(t *testing.T) {
	skipIfNoGit(t)

	cases := []struct {
		Name string
		Dir  string
	}{
		{Name: "plain path", Dir: "ignores"},
		{Name: "path git writes quoted", Dir: "git;ignores#1"},
	}

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			hermeticHome(t)

			dir := t.TempDir()
			initGitRepo(t, dir)

			writeFile(t, dir, "a.txt", "a\n")
			runGit(t, dir, "add", ".")
			runGit(t, dir, "commit", "-q", "-m", "base")

			excludesDir := filepath.Join(t.TempDir(), tc.Dir)
			writeFile(t, excludesDir, "ignore", "*.log\n")
			runGit(t, dir, "config", "--global", "core.excludesFile", filepath.Join(excludesDir, "ignore"))
			writeFile(t, dir, "drop.log", "dropped\n")

			assertParity(t, dir, "")
		})
	}
}

// TestLoadParityGlobalConfigMultilineValue keeps core.excludesFile in a global
// config that also holds an alias continued over several lines.
func TestLoadParityGlobalConfigMultilineValue(t *testing.T) {
	skipIfNoGit(t)
	hermeticHome(t)

	dir := t.TempDir()
	initGitRepo(t, dir)

	writeFile(t, dir, "a.txt", "a\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	excludes := filepath.Join(t.TempDir(), "ignore")
	writeFile(t, filepath.Dir(excludes), "ignore", "*.log\n")

	config := "[alias]\n\tlg = log \\\n\t\t--oneline\n[core]\n\texcludesFile = " + filepath.ToSlash(excludes) + "\n"
	writeFile(t, os.Getenv("HOME"), ".gitconfig", config)
	writeFile(t, dir, "drop.log", "dropped\n")

	assertParity(t, dir, "")
}

// assertParity loads the native status for dir and compares it against what
// parsePorcelainV2 derives from a real `git status` invocation in the same
// directory.
func assertParity(t *testing.T, dir, untrackedMode string) {
	t.Helper()

	opts := Options{
		WorktreeGitDir: gitPath(t, dir, "--git-dir"),
		CommonGitDir:   gitPath(t, dir, "--git-common-dir"),
		RepoRoot:       gitPath(t, dir, "--show-toplevel"),
		UntrackedMode:  untrackedMode,
	}

	got, err := Load(opts)
	require.NoError(t, err)

	mode := untrackedMode
	if mode == "" {
		mode = "normal"
	}

	output := runGit(t, dir, "status", "-u"+mode, "--branch", "--porcelain=2")
	want := parsePorcelainV2(output)

	assert.Equal(t, want, got)
}

func setupClean(t *testing.T, dir string) {
	writeFile(t, dir, "a.txt", "a\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "init")
}

func setupDirtyMix(t *testing.T, dir string) {
	writeFile(t, dir, "same-size.txt", "hello\n")
	writeFile(t, dir, "diff-size.txt", "short\n")
	writeFile(t, dir, "to-delete.txt", "bye\n")
	writeFile(t, dir, "staged-modify.txt", "orig\n")
	writeFile(t, dir, "rename-src.txt", "rename me please, needs enough content to be detected as a rename by gits similarity heuristic\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	// unstaged modify, same byte size
	writeFile(t, dir, "same-size.txt", "world\n")
	// unstaged modify, different byte size
	writeFile(t, dir, "diff-size.txt", "a much longer replacement body than before\n")
	// unstaged delete
	require.NoError(t, os.Remove(filepath.Join(dir, "to-delete.txt")))

	// staged add; a staged delete alongside would trip the rename-ambiguity
	// fallback, so pure deletion coverage lives in its own scenario
	writeFile(t, dir, "staged-add.txt", "new\n")
	runGit(t, dir, "add", "staged-add.txt")
	// staged modify
	writeFile(t, dir, "staged-modify.txt", "changed\n")
	runGit(t, dir, "add", "staged-modify.txt")
	// staged rename (content untouched, so exact-hash pairing applies)
	runGit(t, dir, "mv", "rename-src.txt", "rename-dst.txt")

	// untracked file
	writeFile(t, dir, "untracked.txt", "u\n")
	// untracked dir
	writeFile(t, dir, "untracked-dir/inner.txt", "u\n")

	// ignored dir with files
	writeFile(t, dir, ".gitignore", "ignored-dir/\n")
	writeFile(t, dir, "ignored-dir/inner.txt", "ignored\n")

	// nested .gitignore with negation
	writeFile(t, dir, "nested/.gitignore", "*.log\n!keep.log\n")
	writeFile(t, dir, "nested/debug.log", "log\n")
	writeFile(t, dir, "nested/keep.log", "keep\n")
}

func setupConflictUU(t *testing.T, dir string) {
	writeFile(t, dir, "conflict.txt", "base\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	runGit(t, dir, "checkout", "-q", "-b", "feature")
	writeFile(t, dir, "conflict.txt", "feature\n")
	runGit(t, dir, "commit", "-q", "-am", "feature change")

	runGit(t, dir, "checkout", "-q", "main")
	writeFile(t, dir, "conflict.txt", "main\n")
	runGit(t, dir, "commit", "-q", "-am", "main change")

	runGitAllowFail(t, dir, "merge", "-q", "feature")
}

func setupConflictAA(t *testing.T, dir string) {
	writeFile(t, dir, "base.txt", "base\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	runGit(t, dir, "checkout", "-q", "-b", "feature")
	writeFile(t, dir, "newfile.txt", "from feature\n")
	runGit(t, dir, "add", "newfile.txt")
	runGit(t, dir, "commit", "-q", "-m", "feature adds newfile")

	runGit(t, dir, "checkout", "-q", "main")
	writeFile(t, dir, "newfile.txt", "from main\n")
	runGit(t, dir, "add", "newfile.txt")
	runGit(t, dir, "commit", "-q", "-m", "main adds newfile")

	runGitAllowFail(t, dir, "merge", "-q", "feature")
}

func setupConflictKinds(t *testing.T, dir string) {
	for _, name := range []string{"both-modified", "deleted-by-them", "deleted-by-us", "renamed"} {
		writeFile(t, dir, name, name+"\n")
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	runGit(t, dir, "checkout", "-q", "-b", "feature")
	writeFile(t, dir, "both-added", "feature\n")
	writeFile(t, dir, "both-modified", "feature\n")
	writeFile(t, dir, "deleted-by-us", "feature\n")
	runGit(t, dir, "rm", "-q", "deleted-by-them")
	runGit(t, dir, "mv", "renamed", "renamed-by-them")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "feature")

	runGit(t, dir, "checkout", "-q", "main")
	writeFile(t, dir, "both-added", "main\n")
	writeFile(t, dir, "both-modified", "main\n")
	writeFile(t, dir, "deleted-by-them", "main\n")
	runGit(t, dir, "rm", "-q", "deleted-by-us")
	runGit(t, dir, "mv", "renamed", "renamed-by-us")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "main")

	runGitAllowFail(t, dir, "merge", "-q", "feature")

	status := runGit(t, dir, "status", "--porcelain=2")
	for _, kind := range []string{"DD", "AU", "UD", "UA", "DU", "AA", "UU"} {
		require.Contains(t, status, "u "+kind+" ")
	}
}

func setupFileToDir(t *testing.T, dir string) {
	writeFile(t, dir, "swap", "file\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	require.NoError(t, os.Remove(filepath.Join(dir, "swap")))
	writeFile(t, dir, "swap/inner.txt", "now a directory\n")
}

func setupDirToFile(t *testing.T, dir string) {
	writeFile(t, dir, "swap/one.txt", "1\n")
	writeFile(t, dir, "swap/two.txt", "2\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	require.NoError(t, os.RemoveAll(filepath.Join(dir, "swap")))
	writeFile(t, dir, "swap", "now a file\n")
}

// setupSkipHash writes the index with index.skipHash (git >= 2.40), which
// replaces the trailing checksum with 20 zero bytes.
func setupSkipHash(t *testing.T, dir string) {
	runGit(t, dir, "config", "index.skipHash", "true")

	writeFile(t, dir, "a.txt", "a\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	writeFile(t, dir, "a.txt", "changed\n")
	writeFile(t, dir, "untracked.txt", "u\n")
}

// setupIndexV4 forces the prefix-compressed index format (git writes v2 by
// default) with a mix of staged, dirty, and untracked files whose paths
// share long prefixes.
func setupIndexV4(t *testing.T, dir string) {
	runGit(t, dir, "config", "index.version", "4")

	writeFile(t, dir, "deeply/nested/directory/one.txt", "1\n")
	writeFile(t, dir, "deeply/nested/directory/two.txt", "2\n")
	writeFile(t, dir, "deeply/nested/other/three.txt", "3\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	writeFile(t, dir, "deeply/nested/directory/two.txt", "changed\n")
	writeFile(t, dir, "deeply/nested/staged.txt", "staged\n")
	runGit(t, dir, "add", "deeply/nested/staged.txt")
	writeFile(t, dir, "deeply/nested/untracked.txt", "u\n")
}

// setupPacked repacks every object into a single pack (with deltas) and
// stages a change afterwards, so the staging tree diff and commit reads all
// go through the pack reader instead of loose objects.
func setupPacked(t *testing.T, dir string) {
	for i := range 5 {
		writeFile(t, dir, "file.txt", strings.Repeat("line\n", 50+i))
		runGit(t, dir, "add", ".")
		runGit(t, dir, "commit", "-q", "-m", "rev")
	}
	writeFile(t, dir, "dir/nested.txt", "nested\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "nested")

	runGit(t, dir, "repack", "-a", "-d", "-q")
	runGit(t, dir, "prune-packed")

	// staged change invalidates the cache-tree fast path: the tree diff must
	// read HEAD's trees from the pack
	writeFile(t, dir, "staged.txt", "staged\n")
	runGit(t, dir, "add", "staged.txt")
	writeFile(t, dir, "file.txt", "dirty\n")
}

// setupPackedAheadBehind diverges from a packed upstream so the
// ahead/behind walk reads its commits from the pack.
func setupPackedAheadBehind(t *testing.T, dir string) {
	setupAheadBehind(t, dir)
	runGit(t, dir, "repack", "-a", "-d", "-q")
	runGit(t, dir, "prune-packed")
}

// setupStagedDelete stages a deletion with no staged addition alongside, so
// the exact-rename pairing has nothing to pair and no fallback triggers.
func setupStagedDelete(t *testing.T, dir string) {
	writeFile(t, dir, "keep.txt", "keep\\n")
	writeFile(t, dir, "doomed.txt", "doomed\\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	runGit(t, dir, "rm", "-q", "doomed.txt")
}

// setupStagedModeChange stages an executable-bit flip via update-index,
// which works on every platform because no filesystem mode is involved.
func setupStagedModeChange(t *testing.T, dir string) {
	writeFile(t, dir, "script.sh", "#!/bin/sh\\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	runGit(t, dir, "update-index", "--chmod=+x", "script.sh")
}

// setupConflictInSubdir produces a both-added conflict on a path whose
// directory holds no other tracked file, so the untracked-directory
// collapsing must still recognize it as tracked.
func setupConflictInSubdir(t *testing.T, dir string) {
	writeFile(t, dir, "base.txt", "base\\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	runGit(t, dir, "checkout", "-q", "-b", "feature")
	writeFile(t, dir, "sub/only.txt", "from feature\\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "feature adds sub")

	runGit(t, dir, "checkout", "-q", "main")
	writeFile(t, dir, "sub/only.txt", "from main\\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "main adds sub")

	runGitAllowFail(t, dir, "merge", "-q", "feature")
}

// setupWorkingModeChange flips the on-disk executable bit of a tracked
// file. Meaningful only where the filesystem records the bit; on Windows
// core.filemode=false makes it a no-op clean scenario, which is itself
// worth asserting.
func setupWorkingModeChange(t *testing.T, dir string) {
	writeFile(t, dir, "script.sh", "#!/bin/sh\\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	require.NoError(t, os.Chmod(filepath.Join(dir, "script.sh"), 0o755))
}

// setupWorkingModeChangeFileModeOff sets core.fileMode the way the git docs
// spell it: git rewrites the existing filemode line as fileMode, and git
// matches config key names case-insensitively, so the mode change is ignored.
func setupWorkingModeChangeFileModeOff(t *testing.T, dir string) {
	setupWorkingModeChange(t, dir)
	runGit(t, dir, "config", "core.fileMode", "false")
}

// setupNestedRepos creates repositories git reports as one untracked entry
// each, without looking at their files or ignore rules.
func setupNestedRepos(t *testing.T, dir string) {
	writeFile(t, dir, ".gitignore", "ignored/\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	for _, name := range []string{"empty", "files", "ignores-itself", "ignored", "parent/child"} {
		runGit(t, dir, "init", "-q", name)
	}
	writeFile(t, dir, "files/one.txt", "1\n")
	writeFile(t, dir, "files/two.txt", "2\n")
	writeFile(t, dir, "ignores-itself/.gitignore", "*\n")
	writeFile(t, dir, "ignored/one.txt", "1\n")
	writeFile(t, dir, "parent/one.txt", "1\n")

	runGit(t, dir, "init", "-q", "detached")
	writeFile(t, dir, "detached/.git/HEAD", strings.Repeat("a", 40)+"\n")
	writeFile(t, dir, "detached/one.txt", "1\n")
	writeFile(t, dir, "detached/two.txt", "2\n")
}

func setupInnerWorktree(t *testing.T, dir string) {
	writeFile(t, dir, "one.txt", "1\n")
	writeFile(t, dir, "two.txt", "2\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	runGit(t, dir, "worktree", "add", "-q", "-b", "feature", "worktrees/feature")
}

func setupRepoInTrackedDir(t *testing.T, dir string) {
	writeFile(t, dir, "vendor/tracked.txt", "tracked\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	runGit(t, dir, "init", "-q", "vendor")
	writeFile(t, dir, "vendor/untracked.txt", "u\n")
}

// setupBrokenGitDirs creates directories whose .git leads nowhere: git hides
// that .git but reports the files next to it.
func setupBrokenGitDirs(t *testing.T, dir string) {
	setupClean(t, dir)

	writeFile(t, dir, "stale-worktree/.git", "gitdir: ../missing\n")
	writeFile(t, dir, "stale-worktree/one.txt", "1\n")
	writeFile(t, dir, "stale-worktree/two.txt", "2\n")
	writeFile(t, dir, "only-git-file/.git", "gitdir: ../missing\n")
	writeFile(t, dir, "only-git-dir/.git/config", "\n")

	for name, head := range map[string]string{"empty-head": "", "junk-head": "junk\n", "ref-outside-refs": "ref: main\n"} {
		runGit(t, dir, "init", "-q", name)
		writeFile(t, dir, name+"/.git/HEAD", head)
		writeFile(t, dir, name+"/.gitignore", "*\n")
	}
}

func setupDetached(t *testing.T, dir string) {
	writeFile(t, dir, "a.txt", "a\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "one")

	writeFile(t, dir, "b.txt", "b\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "two")

	runGit(t, dir, "checkout", "-q", "HEAD~1")
}

func setupAheadBehind(t *testing.T, dir string) {
	remote := t.TempDir()
	runGit(t, remote, "init", "-q", "--bare", "-b", "main")

	writeFile(t, dir, "a.txt", "a\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "one")
	runGit(t, dir, "remote", "add", "origin", remote)
	runGit(t, dir, "push", "-q", "-u", "origin", "main")

	// a local commit not yet pushed: this repo is ahead by one
	writeFile(t, dir, "b.txt", "b\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "ahead")

	// a second clone pushes a commit this repo doesn't know about yet
	other := t.TempDir()
	runGit(t, other, "clone", "-q", remote, ".")
	runGit(t, other, "config", "user.email", "test@example.com")
	runGit(t, other, "config", "user.name", "Test")
	writeFile(t, other, "c.txt", "c\n")
	runGit(t, other, "add", ".")
	runGit(t, other, "commit", "-q", "-m", "behind")
	runGit(t, other, "push", "-q", "origin", "main")

	// fetch the remote's new tip into refs/remotes/origin/main without
	// touching local main: this repo is now both ahead and behind
	runGit(t, dir, "fetch", "-q", "origin")
}

// setupAheadHashBranch covers the double quotes git writes around a config
// value holding a #.
func setupAheadHashBranch(t *testing.T, dir string) {
	remote := t.TempDir()
	runGit(t, remote, "init", "-q", "--bare", "-b", "main")

	writeFile(t, dir, "a.txt", "a\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "one")
	runGit(t, dir, "remote", "add", "origin", remote)
	runGit(t, dir, "checkout", "-q", "-b", "fix/#1")
	runGit(t, dir, "push", "-q", "-u", "origin", "fix/#1")

	writeFile(t, dir, "b.txt", "b\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "ahead")
}

func setupUpstreamGone(t *testing.T, dir string) {
	remote := t.TempDir()
	runGit(t, remote, "init", "-q", "--bare", "-b", "main")

	writeFile(t, dir, "a.txt", "a\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "one")
	runGit(t, dir, "remote", "add", "origin", remote)
	runGit(t, dir, "push", "-q", "-u", "origin", "main")

	// simulate a deleted remote branch: the tracking config survives, but
	// the remote-tracking ref it points at no longer resolves
	runGit(t, dir, "update-ref", "-d", "refs/remotes/origin/main")
}

// setupIgnoreBOM starts every kind of ignore file with a byte order mark. git
// skips the mark there, but not on a later line.
func setupIgnoreBOM(t *testing.T, dir string) {
	const bom = "\uFEFF"

	runGit(t, dir, "config", "core.excludesFile", filepath.Join(dir, "excludes"))
	writeFile(t, dir, "excludes", bom+"global.txt\n")
	writeFile(t, dir, ".git/info/exclude", bom+"local.txt\n")
	writeFile(t, dir, ".gitignore", bom+"build/\n"+bom+"later.txt\n")
	writeFile(t, dir, "sub/.gitignore", bom+"nested.txt\n")
	writeFile(t, dir, "untracked/.gitignore", bom+"*\n")
	runGit(t, dir, "add", "excludes", ".gitignore", "sub")
	runGit(t, dir, "commit", "-q", "-m", "base")

	for _, name := range []string{"global.txt", "local.txt", "build/app", "later.txt", "sub/nested.txt"} {
		writeFile(t, dir, name, "x\n")
	}
}

func setupUnborn(t *testing.T, dir string) {
	writeFile(t, dir, "staged.txt", "s\n")
	runGit(t, dir, "add", "staged.txt")
	writeFile(t, dir, "untracked.txt", "u\n")
}

func setupIntentToAdd(t *testing.T, dir string) {
	writeFile(t, dir, "a.txt", "a\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	writeFile(t, dir, "intent.txt", "new content\n")
	runGit(t, dir, "add", "-N", "intent.txt")
}

func setupAssumeUnchanged(t *testing.T, dir string) {
	writeFile(t, dir, "modified.txt", "base\n")
	writeFile(t, dir, "deleted.txt", "base\n")
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "base")

	writeFile(t, dir, "staged.txt", "staged\n")
	runGit(t, dir, "add", "staged.txt")
	runGit(t, dir, "update-index", "--assume-unchanged", "modified.txt", "deleted.txt", "staged.txt")

	writeFile(t, dir, "modified.txt", "modified\n")
	require.NoError(t, os.Remove(filepath.Join(dir, "deleted.txt")))
}

// setupIgnoreCase covers every source of ignore patterns, each with a pattern
// whose case differs from the path on disk.
func setupIgnoreCase(ignoreCase string) func(t *testing.T, dir string) {
	return func(t *testing.T, dir string) {
		runGit(t, dir, "config", "core.ignorecase", ignoreCase)
		runGit(t, dir, "config", "core.excludesFile", filepath.Join(dir, "excludes"))

		writeFile(t, dir, "excludes", "*.TMP\n")
		writeFile(t, dir, ".git/info/exclude", "Local.txt\n")
		writeFile(t, dir, ".gitignore", "Build/\n*.LOG\n!KEEP.log\n[A-C]x.bin\nSrc/Out/*.o\né.txt\n"+
			"[A-z]z.bin\n[0-Z]w.bin\n\\Zoo.txt\n")
		writeFile(t, dir, "src/Lib/.gitignore", "/Gen\n")
		writeFile(t, dir, "src/Lib/lib.go", "package lib\n")
		runGit(t, dir, "add", ".")
		runGit(t, dir, "commit", "-q", "-m", "base")

		writeFile(t, dir, "build/app", "x\n")
		writeFile(t, dir, "debug.log", "x\n")
		writeFile(t, dir, "keep.log", "x\n")
		writeFile(t, dir, "scratch.tmp", "x\n")
		writeFile(t, dir, "LOCAL.txt", "x\n")
		writeFile(t, dir, "bx.bin", "x\n")
		writeFile(t, dir, "dx.bin", "x\n")
		writeFile(t, dir, "É.txt", "git folds ASCII letters only\n")
		writeFile(t, dir, "src/out/a.o", "x\n")
		writeFile(t, dir, "src/out/a.c", "x\n")
		writeFile(t, dir, "src/Lib/gen/a.go", "x\n")
		writeFile(t, dir, "logs/run.log", "x\n")
		writeFile(t, dir, "logs/old/run.log", "x\n")
		writeFile(t, dir, "trace/run.LOG", "x\n")
		for _, name := range []string{"_z.bin", "bz.bin", "_w.bin", "bw.bin", "zoo.txt"} {
			writeFile(t, dir, name, "x\n")
		}
	}
}

// setupIgnorePattern pairs one pattern with one file: parity compares
// counts, so two wrong matches in one repository can cancel each other out.
func setupIgnorePattern(ignoreCase, pattern, file string) func(t *testing.T, dir string) {
	return func(t *testing.T, dir string) {
		runGit(t, dir, "config", "core.ignorecase", ignoreCase)
		writeFile(t, dir, ".gitignore", pattern+"\n")
		runGit(t, dir, "add", ".")
		runGit(t, dir, "commit", "-q", "-m", "base")

		writeFile(t, dir, file, "x\n")
	}
}

// --- test infrastructure -----------------------------------------------

func skipIfNoGit(t testing.TB) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found on PATH")
	}
}

// hermeticHome points HOME/USERPROFILE/XDG_CONFIG_HOME at a fresh, empty
// directory for the duration of the test, so neither the native engine nor
// the real git CLI pick up the developer machine's actual global gitconfig
// or excludes file.
func hermeticHome(t testing.TB) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
}

func initGitRepo(t testing.TB, dir string) {
	t.Helper()
	runGit(t, dir, "init", "-q", "-b", "main", ".")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "core.autocrlf", "false")
}

func writeFile(t testing.TB, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, []byte(content), 0o644))
}

func runGit(t testing.TB, dir string, args ...string) string {
	t.Helper()
	out, err := gitCommand(dir, args...)
	require.NoErrorf(t, err, "git %s failed: %s", strings.Join(args, " "), out)
	return out
}

// runGitAllowFail runs git and returns its output even on a non-zero exit,
// for commands like `git merge` that legitimately fail on conflict.
func runGitAllowFail(t testing.TB, dir string, args ...string) string {
	t.Helper()
	out, _ := gitCommand(dir, args...)
	return out
}

func gitCommand(dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func gitPath(t testing.TB, dir, arg string) string {
	t.Helper()
	out := runGit(t, dir, "rev-parse", "--path-format=absolute", arg)
	return filepath.FromSlash(strings.TrimSpace(out))
}
