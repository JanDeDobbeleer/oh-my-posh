package gitstatus

import (
	"os"
	"path/filepath"
	"strings"
)

// isNestedRepo mirrors git's is_nonbare_repository_dir. A .git that does not
// lead to a repository, such as the one left in a worktree whose main
// repository moved, makes dir an ordinary directory.
func isNestedRepo(dir string) bool {
	gitDir := filepath.Join(dir, gitDirName)

	fi, err := os.Stat(gitDir)
	if err != nil {
		return false
	}

	if fi.IsDir() {
		return isGitDir(gitDir)
	}

	target, ok, err := readPathFile(gitDir, dir, "gitdir: ")
	if err != nil {
		// git cannot rule out a repository either, and assumes there is one
		return true
	}

	return ok && isGitDir(target)
}

func isGitDir(gitDir string) bool {
	if !isValidHead(filepath.Join(gitDir, "HEAD")) {
		return false
	}

	// a linked worktree keeps its objects and refs in the main repository
	common, ok, _ := readPathFile(filepath.Join(gitDir, "commondir"), gitDir, "")
	if !ok {
		common = gitDir
	}

	return isDir(filepath.Join(common, "objects")) && isDir(filepath.Join(common, "refs"))
}

// isValidHead mirrors git's validate_headref: a branch does not have to exist,
// but HEAD has to name one or hold a commit hash.
func isValidHead(path string) bool {
	if target, err := os.Readlink(path); err == nil {
		return strings.HasPrefix(filepath.ToSlash(target), "refs/")
	}

	head, err := readRegularFile(path)
	if err != nil {
		return false
	}

	if ref, isRef := strings.CutPrefix(head, "ref:"); isRef {
		return strings.HasPrefix(strings.TrimLeft(ref, " \t\r\n"), "refs/")
	}

	// a SHA-256 hash is longer, its first 40 characters are enough here
	_, ok := parseHash(head[:min(len(head), 40)])
	return ok
}

// readPathFile reads the path stored after prefix in file, resolved against
// base when relative.
func readPathFile(file, base, prefix string) (path string, ok bool, err error) {
	content, err := readRegularFile(file)
	if err != nil {
		return "", false, err
	}

	target, ok := strings.CutPrefix(strings.TrimRight(content, "\r\n"), prefix)
	if !ok || target == "" {
		return "", false, nil
	}

	target = filepath.FromSlash(target)
	if filepath.IsAbs(target) {
		return target, true, nil
	}

	return filepath.Join(base, target), true, nil
}

// readRegularFile reads anything else as empty because opening a named pipe
// blocks.
func readRegularFile(path string) (string, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return "", err
	}

	if !fi.Mode().IsRegular() {
		return "", nil
	}

	data, err := os.ReadFile(path)
	return string(data), err
}

func isDir(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.IsDir()
}
