//go:build !windows

package gitstatus

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// git lists only regular files and symlinks, so a worktree holding a socket or
// a named pipe is still clean. A directory keeps collapsing to one untracked
// entry only when something git can list lives inside it.
func TestUntrackedSkipsSpecialFiles(t *testing.T) {
	skipIfNoGit(t)
	hermeticHome(t)

	cases := []struct {
		Make      func(t *testing.T, dir string)
		Name      string
		Untracked int
	}{
		{
			Name: "pipe at root",
			Make: func(t *testing.T, dir string) { mkfifoAt(t, filepath.Join(dir, "p")) },
		},
		{
			Name: "socket at root",
			Make: func(t *testing.T, dir string) { bindSocketAt(t, filepath.Join(dir, "s")) },
		},
		{
			Name:      "pipe beside a regular file",
			Untracked: 1,
			Make: func(t *testing.T, dir string) {
				writeFile(t, dir, "notes.txt", "n")
				mkfifoAt(t, filepath.Join(dir, "p"))
			},
		},
		{
			Name: "dir with only a pipe",
			Make: func(t *testing.T, dir string) { mkfifoAt(t, filepath.Join(dir, "sub", "p")) },
		},
		{
			Name: "dir with a pipe named .git",
			Make: func(t *testing.T, dir string) { mkfifoAt(t, filepath.Join(dir, "sub", ".git")) },
		},
		{
			Name: "dir with only a socket",
			Make: func(t *testing.T, dir string) { bindSocketAt(t, filepath.Join(dir, "sub", "s")) },
		},
		{
			Name:      "dir with a symlink",
			Untracked: 1,
			Make: func(t *testing.T, dir string) {
				require.NoError(t, os.MkdirAll(filepath.Join(dir, "sub"), 0o755))
				require.NoError(t, os.Symlink("../keep.txt", filepath.Join(dir, "sub", "l")))
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			dir := shortTempDir(t)
			initGitRepo(t, dir)
			writeFile(t, dir, "keep.txt", "k")
			runGit(t, dir, "add", ".")
			runGit(t, dir, "commit", "-q", "-m", "base")

			tc.Make(t, dir)

			assert.Equal(t, tc.Untracked, loadResult(t, dir).Working.Untracked)
			assertParity(t, dir, "")
		})
	}
}

// git assumes a repository when it cannot read a .git file.
func TestUntrackedUnreadableGitFile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read every file")
	}
	skipIfNoGit(t)
	hermeticHome(t)

	dir := t.TempDir()
	initGitRepo(t, dir)
	setupClean(t, dir)

	writeFile(t, dir, "sub/.git", "gitdir: ../missing\n")
	writeFile(t, dir, "sub/one.txt", "1\n")
	writeFile(t, dir, "sub/two.txt", "2\n")
	require.NoError(t, os.Chmod(filepath.Join(dir, "sub", ".git"), 0))

	assertParity(t, dir, "")
	assertParity(t, dir, "all")
}

func shortTempDir(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "g")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, os.RemoveAll(dir)) })

	return dir
}

func loadResult(t *testing.T, dir string) *Result {
	t.Helper()

	got, err := Load(Options{
		WorktreeGitDir: gitPath(t, dir, "--git-dir"),
		CommonGitDir:   gitPath(t, dir, "--git-common-dir"),
		RepoRoot:       gitPath(t, dir, "--show-toplevel"),
	})
	require.NoError(t, err)

	return got
}

func mkfifoAt(t *testing.T, path string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, syscall.Mkfifo(path, 0o644))
}

func bindSocketAt(t *testing.T, path string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", path)
	require.NoError(t, err)

	t.Cleanup(func() { listener.Close() })
}
