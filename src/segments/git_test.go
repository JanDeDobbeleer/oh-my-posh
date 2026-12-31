package segments

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/ini"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"
	"github.com/jandedobbeleer/oh-my-posh/src/segments/options"
	"github.com/jandedobbeleer/oh-my-posh/src/template"

	"github.com/stretchr/testify/assert"
	testify_ "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	branchName      = "main"
	dotGit          = "dev/.git"
	dotGitSubmodule = "dev/.git/modules/submodule"
)

func TestWorktreeAdminIndex(t *testing.T) {
	cases := []struct {
		Case string
		Path string
		// Expected is the common git directory a caller slices out, or "" when Path is
		// not a worktree administrative directory.
		Expected string
	}{
		{Case: "admin dir", Path: "/repo/.git/worktrees/feat", Expected: "/repo/.git"},
		{Case: "trailing separator", Path: "/repo/.git/worktrees/feat/", Expected: "/repo/.git"},
		{Case: "dot component", Path: "/repo/.git/worktrees/feat/.", Expected: "/repo/.git"},
		{Case: "doubled separator", Path: "/repo/.git/worktrees//feat", Expected: "/repo/.git"},
		{Case: "nested worktrees keeps the last", Path: "/a/.git/worktrees/x/.git/worktrees/y", Expected: "/a/.git/worktrees/x/.git"},
		{Case: "two components after worktrees", Path: "/repo/.git/worktrees/a/b", Expected: ""},
		{Case: "repo under a worktrees component", Path: "/home/me/worktrees/proj/.bare", Expected: ""},
		{Case: "no name after worktrees", Path: "/repo/.git/worktrees/", Expected: ""},
		{Case: "no worktrees segment", Path: "/repo/.git", Expected: ""},
		{Case: "empty", Path: "", Expected: ""},
		// Shape alone cannot reject this one: the remainder is a single component. Task 2's
		// metadata back-reference check is what keeps it out of the worktree branch.
		{Case: "bare layout in a dir named worktrees", Path: "/home/me/worktrees/.bare", Expected: "/home/me"},
	}

	for _, tc := range cases {
		var got string
		if index := worktreeAdminIndex(tc.Path); index > -1 {
			got = filepath.ToSlash(filepath.Clean(tc.Path))[:index]
		}

		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestEnabledGitNotFound(t *testing.T) {
	env := new(mock.Environment)
	env.On("InWSLSharedDrive").Return(false)
	env.On("HasParentFilePath", ".git", true).Return((*runtime.FileInfo)(nil), errors.New("no .git found (mock)"))
	env.On("GOOS").Return("")
	env.On("IsWsl").Return(false)

	g := &Git{}
	g.Init(options.Map{}, env)

	assert.False(t, g.Enabled())
}

func TestEnabledInWorkingDirectory(t *testing.T) {
	fileInfo := &runtime.FileInfo{
		Path:         "/dir/hello",
		ParentFolder: "/dir",
		IsDir:        true,
	}
	env := new(mock.Environment)
	env.On("InWSLSharedDrive").Return(false)
	env.On("HasCommand", "git").Return(true)
	env.On("GOOS").Return("")
	env.On("FileContent", "/dir/hello/HEAD").Return("")
	env.MockGitCommand(fileInfo.Path, "1234567890abcdef1234567890abcdef12345678", "rev-parse", "HEAD")
	env.MockGitCommand(fileInfo.Path, "", "describe", "--tags", "--exact-match")
	env.On("IsWsl").Return(false)
	env.On("HasParentFilePath", ".git", true).Return(fileInfo, nil)
	env.On("PathSeparator").Return("/")
	env.On("Home").Return(poshHome)
	env.On("Getenv", poshGitEnv).Return("")
	env.On("DirMatchesOneOf", testify_.Anything, testify_.Anything).Return(false)

	g := &Git{}
	g.Init(options.Map{}, env)

	assert.True(t, g.Enabled())
	assert.Equal(t, fileInfo.Path, g.mainSCMDir)
}

func TestResolveEmptyGitPath(t *testing.T) {
	base := "base"
	assert.Equal(t, base, resolveGitPath(base, ""))
}

func TestEnabledInWorktree(t *testing.T) {
	// Field order below is what fieldalignment wants, so the groups a reader would expect
	// together are not adjacent. The comments travel with the fields instead.
	cases := []struct {
		// nil reserves directory-role assertions for a later decision.
		ExpectedWorkingFolder *string
		ExpectedRootFolder    *string
		ExpectedRealFolder    *string
		// For a worktree topology, the discovered parent is the worktree root and must
		// match the metadata back-reference. See DiscoveredGitFile below.
		DiscoveredParent  string
		MetadataAddon     string
		MetadataContent   string
		ExpectedProbedDir string
		// TargetConfig is the config file found in the directory the pointer names. The
		// modules classifier reads core.worktree out of it to tell a submodule git dir
		// from a --separate-git-dir target, which has no core.worktree at all.
		TargetConfig string
		Case         string
		Pointer      string
		// DiscoveredGitFile is the .git file HasParentFilePath found, whose parent is
		// DiscoveredParent above.
		DiscoveredGitFile string
		// RawGitFile overrides the whole .git file body. Use it when the test is about
		// the file's syntax rather than the pointer it carries; leave it empty and the
		// loop writes "gitdir: <Pointer>".
		RawGitFile         string
		ExpectedIsWorkTree bool
		ExpectedEnabled    bool
	}{
		{
			Case:                  "worktree",
			ExpectedEnabled:       true,
			ExpectedIsWorkTree:    true,
			Pointer:               TestRootPath + "dev/.git/worktrees/folder_worktree",
			DiscoveredGitFile:     TestRootPath + "dev/worktree/.git",
			DiscoveredParent:      TestRootPath + "dev/worktree",
			MetadataAddon:         "gitdir",
			MetadataContent:       TestRootPath + "dev/worktree.git\n",
			ExpectedProbedDir:     TestRootPath + "dev/.git/worktrees/folder_worktree",
			ExpectedWorkingFolder: new(TestRootPath + "dev/.git/worktrees/folder_worktree"),
			ExpectedRealFolder:    new(TestRootPath + "dev/worktree"),
			ExpectedRootFolder:    new(TestRootPath + dotGit),
		},
		{
			// The discovered .git file sits in the submodule's own checkout, and the git
			// dir points back at it through core.worktree. Both are what git writes.
			Case:                  "submodule",
			ExpectedEnabled:       true,
			Pointer:               "../.git/modules/submodule",
			DiscoveredGitFile:     TestRootPath + "dev/sub/.git",
			DiscoveredParent:      TestRootPath + "dev/sub",
			ExpectedProbedDir:     TestRootPath + dotGitSubmodule,
			TargetConfig:          "[core]\n\tworktree = ../../../sub",
			ExpectedWorkingFolder: new(TestRootPath + dotGitSubmodule),
			ExpectedRealFolder:    new(TestRootPath + dotGitSubmodule),
			ExpectedRootFolder:    new(TestRootPath + dotGitSubmodule),
		},
		{
			Case:                  "submodule with root working folder",
			ExpectedEnabled:       true,
			Pointer:               TestRootPath + dotGitSubmodule,
			DiscoveredGitFile:     TestRootPath + "dev/sub/.git",
			DiscoveredParent:      TestRootPath + "dev/sub",
			ExpectedProbedDir:     TestRootPath + dotGitSubmodule,
			TargetConfig:          "[core]\n\tworktree = ../../../sub",
			ExpectedWorkingFolder: new(TestRootPath + dotGitSubmodule),
			ExpectedRealFolder:    new(TestRootPath + dotGitSubmodule),
			ExpectedRootFolder:    new(TestRootPath + dotGitSubmodule),
		},
		{
			// Directory-role assertions are reserved for a later decision.
			Case:               "submodule with worktrees",
			ExpectedEnabled:    true,
			ExpectedIsWorkTree: true,
			Pointer:            TestRootPath + "dev/.git/modules/module/path/worktrees/location",
			DiscoveredGitFile:  TestRootPath + dotGit,
			DiscoveredParent:   TestRootPath + "dev",
			MetadataAddon:      "gitdir",
			MetadataContent:    TestRootPath + "dev/worktree.git\n",
			ExpectedProbedDir:  TestRootPath + "dev/.git/modules/module/path/worktrees/location",
		},
		{
			// Directory-role assertions are reserved for a later decision.
			Case:              "separate git dir",
			ExpectedEnabled:   true,
			Pointer:           TestRootPath + "dev/separate/.git/posh",
			DiscoveredGitFile: TestRootPath + dotGit,
			DiscoveredParent:  TestRootPath + "dev",
			ExpectedProbedDir: TestRootPath + "dev/separate/.git/posh",
		},
		{
			// The pointer's spelling contains a "modules" component, but the directory
			// before it is an ordinary folder, not a superproject git dir. This is a
			// separate git dir, so repoRootDir must be the working tree root and not the
			// git dir the pointer names.
			Case:              "separate git dir under a modules path component",
			ExpectedEnabled:   true,
			Pointer:           TestRootPath + "srv/modules/project.git",
			DiscoveredGitFile: TestRootPath + "work/project/.git",
			DiscoveredParent:  TestRootPath + "work/project",
			ExpectedProbedDir: TestRootPath + "srv/modules/project.git",
			// A --separate-git-dir target records no core.worktree.
			TargetConfig:       "[core]\n\trepositoryformatversion = 0",
			ExpectedRealFolder: new(TestRootPath + "work/project/"),
		},
		{
			// A submodule's name is its path, so it can hold separators. Rejecting this
			// is what a "one component after modules" rule would do.
			Case:                  "submodule at a nested path",
			ExpectedEnabled:       true,
			Pointer:               "../../.git/modules/vendor/libfoo",
			DiscoveredGitFile:     TestRootPath + "dev/vendor/libfoo/.git",
			DiscoveredParent:      TestRootPath + "dev/vendor/libfoo",
			ExpectedProbedDir:     TestRootPath + "dev/.git/modules/vendor/libfoo",
			TargetConfig:          "[core]\n\tworktree = ../../../../vendor/libfoo",
			ExpectedWorkingFolder: new(TestRootPath + "dev/.git/modules/vendor/libfoo"),
			ExpectedRealFolder:    new(TestRootPath + "dev/.git/modules/vendor/libfoo"),
			ExpectedRootFolder:    new(TestRootPath + "dev/.git/modules/vendor/libfoo"),
		},
		{
			// When the superproject itself uses --separate-git-dir, the folder in front of
			// modules is not called .git. Rejecting this is what a ".git/modules" rule
			// would do.
			Case:                  "submodule of a separate-git-dir superproject",
			ExpectedEnabled:       true,
			Pointer:               "../../sepgit/modules/sub",
			DiscoveredGitFile:     TestRootPath + "dev/sep/sub/.git",
			DiscoveredParent:      TestRootPath + "dev/sep/sub",
			ExpectedProbedDir:     TestRootPath + "dev/sepgit/modules/sub",
			TargetConfig:          "[core]\n\tworktree = ../../../sep/sub",
			ExpectedWorkingFolder: new(TestRootPath + "dev/sepgit/modules/sub"),
			ExpectedRealFolder:    new(TestRootPath + "dev/sepgit/modules/sub"),
			ExpectedRootFolder:    new(TestRootPath + "dev/sepgit/modules/sub"),
		},
		{
			// A submodule checked out at modules/foo doubles the segment. Rejecting this
			// is what keying on the last modules occurrence would do, because the prefix
			// then lands on .git/modules, which is a container and not a git dir.
			Case:                  "submodule checked out below a modules folder",
			ExpectedEnabled:       true,
			Pointer:               "../../.git/modules/modules/foo",
			DiscoveredGitFile:     TestRootPath + "dev/modules/foo/.git",
			DiscoveredParent:      TestRootPath + "dev/modules/foo",
			ExpectedProbedDir:     TestRootPath + "dev/.git/modules/modules/foo",
			TargetConfig:          "[core]\n\tworktree = ../../../../modules/foo",
			ExpectedWorkingFolder: new(TestRootPath + "dev/.git/modules/modules/foo"),
			ExpectedRealFolder:    new(TestRootPath + "dev/.git/modules/modules/foo"),
			ExpectedRootFolder:    new(TestRootPath + "dev/.git/modules/modules/foo"),
		},
		{
			// core.worktree present but pointing at another checkout: the git dir is not
			// this checkout's, so it must not be treated as its submodule.
			Case:               "module dir whose core.worktree points elsewhere",
			ExpectedEnabled:    true,
			Pointer:            TestRootPath + "dev/.git/modules/stale",
			DiscoveredGitFile:  TestRootPath + "dev/sub/.git",
			DiscoveredParent:   TestRootPath + "dev/sub",
			ExpectedProbedDir:  TestRootPath + "dev/.git/modules/stale",
			TargetConfig:       "[core]\n\tworktree = ../../../elsewhere",
			ExpectedRealFolder: new(TestRootPath + "dev/sub/"),
		},
		{
			Case:                  "worktree with relative gitdir path",
			ExpectedEnabled:       true,
			ExpectedIsWorkTree:    true,
			Pointer:               TestRootPath + "dev/.git/worktrees/folder_worktree",
			DiscoveredGitFile:     TestRootPath + "dev/worktree/.git",
			DiscoveredParent:      TestRootPath + "dev/worktree",
			MetadataAddon:         "gitdir",
			MetadataContent:       "../../../worktree/.git\n",
			ExpectedProbedDir:     TestRootPath + "dev/.git/worktrees/folder_worktree",
			ExpectedWorkingFolder: new(TestRootPath + "dev/.git/worktrees/folder_worktree"),
			ExpectedRealFolder:    new(TestRootPath + "dev/worktree"),
			ExpectedRootFolder:    new(TestRootPath + dotGit),
		},
		{
			Case:                  "worktree with relative gitdir path, no trailing newline",
			ExpectedEnabled:       true,
			ExpectedIsWorkTree:    true,
			Pointer:               TestRootPath + "dev/.git/worktrees/folder_worktree",
			DiscoveredGitFile:     TestRootPath + "dev/worktree/.git",
			DiscoveredParent:      TestRootPath + "dev/worktree",
			MetadataAddon:         "gitdir",
			MetadataContent:       "../../../worktree/.git",
			ExpectedProbedDir:     TestRootPath + "dev/.git/worktrees/folder_worktree",
			ExpectedWorkingFolder: new(TestRootPath + "dev/.git/worktrees/folder_worktree"),
			ExpectedRealFolder:    new(TestRootPath + "dev/worktree"),
			ExpectedRootFolder:    new(TestRootPath + dotGit),
		},
		{
			// Shape matches, but metadata does not point back to the discovered .git file.
			Case:              "bare layout in a dir named worktrees",
			ExpectedEnabled:   true,
			Pointer:           TestRootPath + "me/worktrees/.bare",
			DiscoveredGitFile: TestRootPath + "me/worktrees/.git",
			DiscoveredParent:  TestRootPath + "me/worktrees",
			MetadataAddon:     "gitdir",
			ExpectedProbedDir: TestRootPath + "me/worktrees/.bare",
		},
		{
			Case:               "worktree metadata is whitespace only",
			ExpectedEnabled:    true,
			ExpectedIsWorkTree: false,
			Pointer:            TestRootPath + "dev/.git/worktrees/folder_worktree",
			DiscoveredGitFile:  TestRootPath + "dev/.git/worktrees/folder_worktree/.git",
			DiscoveredParent:   TestRootPath + "dev/.git/worktrees/folder_worktree",
			MetadataAddon:      "gitdir",
			MetadataContent:    " \n",
			ExpectedProbedDir:  TestRootPath + "dev/.git/worktrees/folder_worktree",
		},
		{
			Case:               "worktree metadata points somewhere else",
			ExpectedEnabled:    true,
			ExpectedIsWorkTree: false,
			Pointer:            TestRootPath + "dev/.git/worktrees/folder_worktree",
			DiscoveredGitFile:  TestRootPath + "dev/worktree/.git",
			DiscoveredParent:   TestRootPath + "dev/worktree",
			MetadataAddon:      "gitdir",
			MetadataContent:    TestRootPath + "dev/moved-elsewhere/.git\n",
			ExpectedProbedDir:  TestRootPath + "dev/.git/worktrees/folder_worktree",
		},
		{
			Case:               "worktree metadata spelled with a trailing separator",
			ExpectedEnabled:    true,
			ExpectedIsWorkTree: true,
			Pointer:            TestRootPath + "dev/.git/worktrees/folder_worktree",
			DiscoveredGitFile:  TestRootPath + "dev/worktree/.git",
			DiscoveredParent:   TestRootPath + "dev/worktree",
			MetadataAddon:      "gitdir",
			MetadataContent:    TestRootPath + "dev/worktree/.git\n",
			ExpectedProbedDir:  TestRootPath + "dev/.git/worktrees/folder_worktree",
		},
		{
			Case:               "worktree metadata is garbage that resolves nowhere",
			ExpectedEnabled:    true,
			ExpectedIsWorkTree: false,
			Pointer:            TestRootPath + "dev/.git/worktrees/folder_worktree",
			DiscoveredGitFile:  TestRootPath + "dev/worktree/.git",
			DiscoveredParent:   TestRootPath + "dev/worktree",
			MetadataAddon:      "gitdir",
			MetadataContent:    "not-a-path-at-all\n",
			ExpectedProbedDir:  TestRootPath + "dev/.git/worktrees/folder_worktree",
		},
		{
			// Both spelling forms must reject a shape match whose metadata does not match.
			Case:              "repo under a worktrees path component, absolute spelling",
			ExpectedEnabled:   true,
			Pointer:           TestRootPath + "me/worktrees/proj/.bare",
			DiscoveredGitFile: TestRootPath + "me/worktrees/proj/.git",
			DiscoveredParent:  TestRootPath + "me/worktrees/proj",
			ExpectedProbedDir: TestRootPath + "me/worktrees/proj/.bare",
		},
		{
			Case:               "genuine worktree whose common dir is under a worktrees component",
			ExpectedEnabled:    true,
			ExpectedIsWorkTree: true,
			Pointer:            TestRootPath + "me/worktrees/proj/.git/worktrees/feat",
			DiscoveredGitFile:  TestRootPath + "me/checkouts/feat/.git",
			DiscoveredParent:   TestRootPath + "me/checkouts/feat",
			MetadataAddon:      "gitdir",
			MetadataContent:    TestRootPath + "me/checkouts/feat/.git\n",
			ExpectedProbedDir:  TestRootPath + "me/worktrees/proj/.git/worktrees/feat",
		},
		{
			Case:              "bare layout, dot-slash relative pointer",
			ExpectedEnabled:   true,
			Pointer:           "./.bare",
			DiscoveredGitFile: TestRootPath + "repo/.git",
			DiscoveredParent:  TestRootPath + "repo",
			ExpectedProbedDir: TestRootPath + "repo/.bare",
		},
		{
			Case:              "bare layout, bare relative pointer",
			ExpectedEnabled:   true,
			Pointer:           ".bare",
			DiscoveredGitFile: TestRootPath + "repo/.git",
			DiscoveredParent:  TestRootPath + "repo",
			ExpectedProbedDir: TestRootPath + "repo/.bare",
		},
		{
			Case:              "relative pointer into a subdirectory",
			ExpectedEnabled:   true,
			Pointer:           "sub/git",
			DiscoveredGitFile: TestRootPath + "repo/.git",
			DiscoveredParent:  TestRootPath + "repo",
			ExpectedProbedDir: TestRootPath + "repo/sub/git",
		},
		{
			// Absolute pointers retain their trailing separator; filepath.Join cleans relative ones.
			Case:               "absolute pointer ending in a separator",
			ExpectedEnabled:    true,
			ExpectedIsWorkTree: true,
			Pointer:            TestRootPath + "repo/.git/worktrees/feat/",
			DiscoveredGitFile:  TestRootPath + "repo/feat/.git",
			DiscoveredParent:   TestRootPath + "repo/feat",
			MetadataAddon:      "gitdir",
			MetadataContent:    TestRootPath + "repo/feat/.git\n",
			ExpectedProbedDir:  TestRootPath + "repo/.git/worktrees/feat/",
		},
		{
			// This pins the existing trim; Git treats a trailing space as part of the path.
			Case:              "pointer with trailing whitespace is trimmed",
			ExpectedEnabled:   true,
			RawGitFile:        "gitdir: ./.bare \n",
			DiscoveredGitFile: TestRootPath + "repo/.git",
			DiscoveredParent:  TestRootPath + "repo",
			ExpectedProbedDir: TestRootPath + "repo/.bare",
		},
		{
			Case:              "malformed .git file with no gitdir line",
			ExpectedEnabled:   false,
			RawGitFile:        "not a gitdir line",
			DiscoveredGitFile: TestRootPath + "repo/.git",
			DiscoveredParent:  TestRootPath + "repo",
			ExpectedProbedDir: TestRootPath + "repo",
		},
		{
			Case:              "gitdir line with an empty pointer",
			ExpectedEnabled:   false,
			RawGitFile:        "gitdir: ",
			DiscoveredGitFile: TestRootPath + "repo/.git",
			DiscoveredParent:  TestRootPath + "repo",
			ExpectedProbedDir: TestRootPath + "repo",
		},
		{
			// Keep this check on the raw pointer: resolving it first changes the branch.
			Case:               "worktree with a relative pointer under a modules component",
			ExpectedEnabled:    true,
			ExpectedIsWorkTree: true,
			Pointer:            "../.git/worktrees/feat",
			DiscoveredGitFile:  TestRootPath + "modules/repo/feat/.git",
			DiscoveredParent:   TestRootPath + "modules/repo/feat",
			MetadataAddon:      "gitdir",
			MetadataContent:    TestRootPath + "modules/repo/feat/.git\n",
			ExpectedProbedDir:  TestRootPath + "modules/repo/.git/worktrees/feat",
		},
	}

	for _, tc := range cases {
		fileInfo := &runtime.FileInfo{Path: tc.DiscoveredGitFile, ParentFolder: tc.DiscoveredParent}
		env := new(mock.Environment)
		gitFileContent := fmt.Sprintf("gitdir: %s", tc.Pointer)
		if tc.RawGitFile != "" {
			gitFileContent = tc.RawGitFile
		}
		env.On("FileContent", tc.DiscoveredGitFile).Return(gitFileContent)
		env.On("FileContent", filepath.Join(tc.ExpectedProbedDir, tc.MetadataAddon)).Return(tc.MetadataContent)
		env.On("HasFilesInDir", tc.ExpectedProbedDir, tc.MetadataAddon).Return(tc.MetadataAddon != "")
		env.On("HasFilesInDir", tc.ExpectedProbedDir, "HEAD").Return(true)
		env.On("FileContent", tc.ExpectedProbedDir+"/config").Return(tc.TargetConfig)
		env.On("PathSeparator").Return(string(os.PathSeparator))

		g := &Git{}
		g.Init(options.Map{}, env)

		assert.Equal(t, tc.ExpectedEnabled, g.hasWorktree(fileInfo), tc.Case)
		assert.Equal(t, tc.ExpectedIsWorkTree, g.IsWorkTree, tc.Case)

		if tc.ExpectedWorkingFolder != nil {
			assert.Equal(t, *tc.ExpectedWorkingFolder, g.mainSCMDir, tc.Case)
		}

		if tc.ExpectedRealFolder != nil {
			assert.Equal(t, *tc.ExpectedRealFolder, g.repoRootDir, tc.Case)
		}

		if tc.ExpectedRootFolder != nil {
			assert.Equal(t, *tc.ExpectedRootFolder, g.scmDir, tc.Case)
		}

		if tc.ExpectedEnabled {
			assert.True(t, filepath.IsAbs(g.mainSCMDir), tc.Case+": mainSCMDir must be absolute")
			assert.True(t, filepath.IsAbs(g.scmDir), tc.Case+": scmDir must be absolute")
		}
	}
}

func TestEnabledInBareLayout(t *testing.T) {
	cases := []struct {
		Case          string
		FetchBareInfo bool
	}{
		{Case: "bare layout without fetch_bare_info", FetchBareInfo: false},
		{Case: "bare layout with fetch_bare_info", FetchBareInfo: true},
	}

	for _, tc := range cases {
		// Fixtures are built from TestRootPath so the paths are absolute on the platform
		// the test binary runs on. filepath.IsAbs below is the real one, not the mocked
		// GOOS, so a literal "/repo" would not be absolute on Windows.
		root := TestRootPath + "repo"

		fileInfo := &runtime.FileInfo{
			Path:         root + "/.git",
			ParentFolder: root,
		}

		env := new(mock.Environment)
		env.On("InWSLSharedDrive").Return(false)
		env.On("HasCommand", "git").Return(true)
		env.On("GOOS").Return("")
		env.On("IsWsl").Return(false)
		env.On("HasParentFilePath", ".git", true).Return(fileInfo, nil)
		env.On("PathSeparator").Return("/")
		env.On("Home").Return(poshHome)
		env.On("Getenv", poshGitEnv).Return("")
		env.On("DirMatchesOneOf", testify_.Anything, testify_.Anything).Return(false)
		env.On("FileContent", root+"/.git").Return("gitdir: ./.bare")
		env.On("HasFilesInDir", root+"/.bare", "HEAD").Return(true)
		env.On("FileContent", root+"/.bare/config").Return("[core]\n\tbare = true")
		env.On("FileContent", root+"/.bare/HEAD").Return("")
		env.MockGitCommand(root+"/", "1234567890abcdef1234567890abcdef12345678", "rev-parse", "HEAD")
		env.MockGitCommand(root+"/", "", "describe", "--tags", "--exact-match")
		env.MockGitCommand(root+"/", "", "remote")

		g := &Git{}
		g.Init(options.Map{}, env)

		// fetch_bare_info no longer exists: bare-repo detection derives from
		// the config referencing .IsBare, so seed the refs the way
		// ResolveFieldSets would.
		refs := template.RefSet{Analyzable: true}
		if tc.FetchBareInfo {
			refs.Fields = []string{"IsBare"}
		}
		g.SetReferencedFields(refs)

		assert.True(t, g.Enabled(), tc.Case)
		assert.Equal(t, tc.FetchBareInfo, g.IsBare, tc.Case)
		assert.True(t, filepath.IsAbs(g.mainSCMDir), tc.Case+": mainSCMDir must be absolute")
		assert.True(t, filepath.IsAbs(g.scmDir), tc.Case+": scmDir must be absolute")
	}
}

func TestIsBareRepoResolvesPointer(t *testing.T) {
	// Fixtures are built from TestRootPath so that "absolute pointer" really is absolute
	// on the platform the test binary runs on. A literal "/repo/.bare" is only
	// disk-relative on Windows, which would exercise a different resolveGitPath branch
	// than the one these cases are about.
	root := TestRootPath + "repo"

	cases := []struct {
		Case              string
		Pointer           string
		ExpectedProbedDir string
		ExpectedIsBare    bool
	}{
		{
			Case:              "relative pointer",
			Pointer:           "./.bare",
			ExpectedProbedDir: root + "/.bare",
			ExpectedIsBare:    true,
		},
		{
			Case:              "absolute pointer",
			Pointer:           root + "/.bare",
			ExpectedProbedDir: root + "/.bare",
			ExpectedIsBare:    true,
		},
		{
			Case:              "absolute pointer to a non-bare git dir",
			Pointer:           TestRootPath + "elsewhere/gitdir",
			ExpectedProbedDir: TestRootPath + "elsewhere/gitdir",
			ExpectedIsBare:    false,
		},
	}

	for _, tc := range cases {
		fileInfo := &runtime.FileInfo{
			Path:         root + "/.git",
			ParentFolder: root,
		}

		expectedConfig := tc.ExpectedProbedDir + "/config"
		// What the old filepath.Join produced: the same path for a relative pointer, and
		// the pointer concatenated onto the parent for an absolute one. Derived rather
		// than written out so it stays correct under Windows path semantics too.
		oldConfig := filepath.Join(fileInfo.ParentFolder, tc.Pointer) + "/config"

		env := new(mock.Environment)
		env.On("InWSLSharedDrive").Return(false)
		env.On("HasCommand", "git").Return(true)
		env.On("GOOS").Return("")
		env.On("HasParentFilePath", ".git", true).Return(fileInfo, nil)
		env.On("FileContent", root+"/.git").Return(fmt.Sprintf("gitdir: %s", tc.Pointer))
		env.On("FileContent", expectedConfig).Return(fmt.Sprintf("[core]\n\tbare = %t", tc.ExpectedIsBare))
		env.On("HasFilesInDir", tc.ExpectedProbedDir, "HEAD").Return(true)

		if oldConfig != expectedConfig {
			env.On("FileContent", oldConfig).Return("")
		}

		g := &Git{}
		g.Init(options.Map{}, env)
		g.SetReferencedFields(template.RefSet{Fields: []string{"IsBare"}, Analyzable: true})

		assert.True(t, g.shouldDisplay(), tc.Case)
		assert.Equal(t, tc.ExpectedIsBare, g.IsBare, tc.Case)
		env.AssertCalled(t, "FileContent", expectedConfig)

		if oldConfig != expectedConfig {
			env.AssertNotCalled(t, "FileContent", oldConfig)
		}
	}
}

func TestShouldDisplayInitializesWSLBeforeBareRepoDetection(t *testing.T) {
	fileInfo := &runtime.FileInfo{
		Path:         "/repo/.git",
		ParentFolder: "/repo",
	}

	env := new(mock.Environment)
	env.On("InWSLSharedDrive").Return(true)
	env.On("HasCommand", "git.exe").Return(true)
	env.On("GOOS").Return("")
	env.On("HasParentFilePath", ".git", true).Return(fileInfo, nil)
	env.On("ConvertToLinuxPath").Return("/mnt/c/repo/.bare")
	env.On("FileContent", "/repo/.git").Return("gitdir: C:/repo/.bare")
	env.On("FileContent", "/repo/C:/repo/.bare/config").Return("")
	env.On("FileContent", "/mnt/c/repo/.bare/config").Return("[core]\n\tbare = true")
	env.On("HasFilesInDir", "/mnt/c/repo/.bare", "HEAD").Return(true)
	env.On("ConvertToWindowsPath", "/repo/").Return("C:/repo")

	g := &Git{}
	g.Init(options.Map{}, env)
	g.SetReferencedFields(template.RefSet{Fields: []string{"IsBare"}, Analyzable: true})

	assert.True(t, g.shouldDisplay())
	assert.True(t, g.IsBare)
	env.AssertNumberOfCalls(t, "ConvertToLinuxPath", 2)
	env.AssertCalled(t, "FileContent", "/mnt/c/repo/.bare/config")
}

func TestEnabledInBareRepo(t *testing.T) {
	cases := []struct {
		Case   string
		HEAD   string
		IsBare bool
	}{
		{
			Case:   "Bare repo on main",
			IsBare: true,
			HEAD:   "ref: refs/heads/main",
		},
		{
			Case:   "Not a bare repo",
			HEAD:   "ref: refs/heads/main",
			IsBare: false,
		},
	}
	for _, tc := range cases {
		path := "git"
		env := new(mock.Environment)
		env.On("InWSLSharedDrive").Return(false)
		env.On("GOOS").Return("")
		env.On("HasCommand", "git").Return(true)

		configData := fmt.Sprintf(`[core]
		bare = %s`, strconv.FormatBool(tc.IsBare))

		env.On("HasParentFilePath", ".git", true).Return(&runtime.FileInfo{IsDir: true, Path: path}, nil)
		env.On("FileContent", "git/HEAD").Return(tc.HEAD)
		env.On("FileContent", "git/config").Return(configData)

		g := &Git{}
		g.Init(options.Map{}, env)
		// bare info is derived: the config references .IsBare
		g.SetReferencedFields(template.RefSet{Fields: []string{"IsBare"}, Analyzable: true})

		g.commonCfgOnce = sync.Once{}
		g.commonCfgOnce.Do(func() {
			g.commonCfg, g.commonCfgErr = ini.Load(configData)
		})

		_ = g.Enabled()

		assert.Equal(t, tc.IsBare, g.IsBare, tc.Case)
	}
}

func TestBareRepoUpstreamIsTrackingBranchNotRemoteList(t *testing.T) {
	cases := []struct {
		Case             string
		Head             string
		ForEachRefOutput string
		ExpectedUpstream string
	}{
		{
			Case:             "branch has an upstream",
			Head:             "ref: refs/heads/main",
			ForEachRefOutput: "origin/main\x00origin\x00refs/heads/main",
			ExpectedUpstream: "origin/main",
		},
		{
			Case:             "branch has no upstream configured",
			Head:             "ref: refs/heads/main",
			ForEachRefOutput: "\x00\x00refs/heads/main",
			ExpectedUpstream: "",
		},
	}

	for _, tc := range cases {
		path := "git"
		env := new(mock.Environment)
		env.On("InWSLSharedDrive").Return(false)
		env.On("GOOS").Return("")
		env.On("HasCommand", "git").Return(true)

		configData := "[core]\n\tbare = true\n[remote \"origin\"]\n\turl = https://github.com/example/example.git"

		env.On("HasParentFilePath", ".git", true).Return(&runtime.FileInfo{IsDir: true, Path: path}, nil)
		env.On("FileContent", "git/HEAD").Return(tc.Head)
		env.On("FileContent", "git/config").Return(configData)
		env.On("StatFile", filepath.Join("git", "config")).Return(runtime.FileStat{}, errors.New("no such file"))

		forEachRefArgs := []string{
			"-C", path, "--no-optional-locks", "-c", "core.quotepath=false", "-c", "color.status=false",
			"for-each-ref", "--format=%(upstream:short)%00%(upstream:remotename)%00%(refname)", "refs/heads/main",
		}
		env.On("RunCommand", "git", forEachRefArgs).Return(tc.ForEachRefOutput, nil)

		// Mock remote list and get-url for bare repo info
		remoteArgs := []string{
			"-C", path, "--no-optional-locks", "-c", "core.quotepath=false", "-c", "color.status=false",
			"remote",
		}
		env.On("RunCommand", "git", remoteArgs).Return("origin", nil)

		remoteGetUrlArgs := []string{
			"-C", path, "--no-optional-locks", "-c", "core.quotepath=false", "-c", "color.status=false",
			"remote", "get-url", "origin",
		}
		env.On("RunCommand", "git", remoteGetUrlArgs).Return("https://github.com/example/example.git", nil)

		g := &Git{}
		g.Init(options.Map{}, env)
		g.SetReferencedFields(template.RefSet{Fields: []string{"IsBare", "Upstream"}, Analyzable: true})

		g.commonCfgOnce = sync.Once{}
		g.commonCfgOnce.Do(func() {
			g.commonCfg, g.commonCfgErr = ini.Load(configData)
		})

		_ = g.Enabled()

		assert.Equal(t, tc.ExpectedUpstream, g.Upstream, tc.Case)
	}
}

func TestGetGitOutputForCommand(t *testing.T) {
	args := []string{"-C", "", "--no-optional-locks", "-c", "core.quotepath=false", "-c", "color.status=false"}
	commandArgs := []string{"symbolic-ref", "--short", "HEAD"}
	want := "je suis le output"
	env := new(mock.Environment)
	env.On("IsWsl").Return(false)
	env.On("RunCommand", "git", append(args, commandArgs...)).Return(want, nil)
	env.On("GOOS").Return("unix")

	g := &Git{
		command: GITCOMMAND,
	}
	g.Init(options.Map{}, env)

	got := g.getGitCommandOutput(commandArgs...)
	assert.Equal(t, want, got)
}

func TestSetGitHEADContextClean(t *testing.T) {
	cases := []struct {
		Options     options.Map
		Ours        string
		Expected    string
		Ref         string
		Case        string
		Total       string
		Step        string
		Theirs      string
		RebaseMerge bool
		Sequencer   bool
		Revert      bool
		CherryPick  bool
		Merge       bool
		RebaseApply bool
	}{
		{Case: "detached on commit", Ref: DETACHED, Expected: "branch detached at commit 1234567"},
		{Case: "not detached, clean", Ref: "main", Expected: "branch main"},
		{
			Case:        "rebase merge",
			Ref:         DETACHED,
			Expected:    "rebase branch origin/main onto branch main (1/2) at commit 1234567",
			RebaseMerge: true,
			Ours:        "refs/heads/origin/main",
			Theirs:      "main",
			Step:        "1",
			Total:       "2",
		},
		{
			Case:        "rebase merge with target resolution enabled",
			Options:     options.Map{ResolveRebaseTarget: true},
			Ref:         DETACHED,
			Expected:    "rebase branch origin/main onto branch main (1/2) at commit 1234567",
			RebaseMerge: true,
			Ours:        "refs/heads/origin/main",
			Theirs:      "main",
			Step:        "1",
			Total:       "2",
		},
		{
			Case:        "rebase merge with target resolution disabled",
			Options:     options.Map{ResolveRebaseTarget: false},
			Ref:         DETACHED,
			Expected:    "rebase branch origin/main onto branch 89abcde (1/2) at commit 1234567",
			RebaseMerge: true,
			Ours:        "refs/heads/origin/main",
			Theirs:      "89abcdef0123456789abcdef0123456789abcdef01",
			Step:        "1",
			Total:       "2",
		},
		{
			Case:        "rebase apply",
			Ref:         DETACHED,
			Expected:    "rebase branch origin/main (1/2) at commit 1234567",
			RebaseApply: true,
			Ours:        "refs/heads/origin/main",
			Step:        "1",
			Total:       "2",
		},
		{
			Case:     "merge branch",
			Ref:      "main",
			Expected: "merge branch feat-1 into branch main",
			Merge:    true,
			Theirs:   "branch 'feat-1'",
			Ours:     "main",
		},
		{
			Case:     "merge commit",
			Ref:      "main",
			Expected: "merge commit 1234567 into branch main",
			Merge:    true,
			Theirs:   "commit '123456789101112'",
			Ours:     "main",
		},
		{
			Case:     "merge tag",
			Ref:      "main",
			Expected: "merge tag 1.2.4 into branch main",
			Merge:    true,
			Theirs:   "tag '1.2.4'",
			Ours:     "main",
		},
		{
			Case:       "cherry pick",
			Ref:        "main",
			Expected:   "pick commit 1234567 onto branch main",
			CherryPick: true,
			Theirs:     "123456789101012",
			Ours:       "main",
		},
		{
			Case:     "revert",
			Ref:      "main",
			Expected: "revert commit 1234567 onto branch main",
			Revert:   true,
			Theirs:   "123456789101012",
			Ours:     "main",
		},
		{
			Case:      "sequencer cherry",
			Ref:       "main",
			Expected:  "pick commit 1234567 onto branch main",
			Sequencer: true,
			Theirs:    "pick 123456789101012",
			Ours:      "main",
		},
		{
			Case:      "sequencer cherry p",
			Ref:       "main",
			Expected:  "pick commit 1234567 onto branch main",
			Sequencer: true,
			Theirs:    "p 123456789101012",
			Ours:      "main",
		},
		{
			Case:      "sequencer revert",
			Ref:       "main",
			Expected:  "revert commit 1234567 onto branch main",
			Sequencer: true,
			Theirs:    "revert 123456789101012",
			Ours:      "main",
		},
	}
	for _, tc := range cases {
		env := new(mock.Environment)
		env.On("InWSLSharedDrive").Return(false)
		env.On("GOOS").Return("unix")
		env.On("IsWsl").Return(false)
		env.MockGitCommand("", "1234567890abcdef1234567890abcdef12345678", "rev-parse", "HEAD")
		env.MockGitCommand("", "", "describe", "--tags", "--exact-match")
		if tc.Options[ResolveRebaseTarget] != false {
			env.MockGitCommand("", tc.Theirs, "name-rev", "--name-only", "--exclude=tags/*", tc.Theirs)
			env.MockGitCommand("", tc.Ours, "name-rev", "--name-only", "--exclude=tags/*", tc.Ours)
		}
		// rebase merge
		env.On("HasFolder", "/rebase-merge").Return(tc.RebaseMerge)
		env.On("FileContent", "/rebase-merge/head-name").Return(tc.Ours)
		env.On("FileContent", "/rebase-merge/onto").Return(tc.Theirs)
		env.On("FileContent", "/rebase-merge/msgnum").Return(tc.Step)
		env.On("FileContent", "/rebase-merge/end").Return(tc.Total)
		// rebase apply
		env.On("HasFolder", "/rebase-apply").Return(tc.RebaseApply)
		env.On("FileContent", "/rebase-apply/head-name").Return(tc.Ours)
		env.On("FileContent", "/rebase-apply/next").Return(tc.Step)
		env.On("FileContent", "/rebase-apply/last").Return(tc.Total)
		// merge
		env.On("HasFilesInDir", "", "MERGE_HEAD").Return(tc.Merge)
		env.On("FileContent", "/MERGE_MSG").Return(fmt.Sprintf("Merge %s into %s", tc.Theirs, tc.Ours))
		// not a reftable
		env.On("HasFilesInDir", "", "MERGE_MSG").Return(false)
		// cherry pick
		env.On("HasFilesInDir", "", "CHERRY_PICK_HEAD").Return(tc.CherryPick)
		env.On("FileContent", "/CHERRY_PICK_HEAD").Return(tc.Theirs)
		// revert
		env.On("HasFilesInDir", "", "REVERT_HEAD").Return(tc.Revert)
		env.On("FileContent", "/REVERT_HEAD").Return(tc.Theirs)
		// sequencer
		env.On("HasFolder", "/sequencer").Return(tc.Sequencer)
		env.On("FileContent", "/sequencer/todo").Return(tc.Theirs)

		props := options.Map{
			BranchIcon:     "branch ",
			CommitIcon:     "commit ",
			RebaseIcon:     "rebase ",
			MergeIcon:      "merge ",
			CherryPickIcon: "pick ",
			TagIcon:        "tag ",
			RevertIcon:     "revert ",
		}
		maps.Copy(props, tc.Options)

		g := &Git{
			command:   GITCOMMAND,
			ShortHash: "1234567",
			Ref:       tc.Ref,
		}
		g.Init(props, env)
		g.mainSCMDir = ""

		g.setHEADStatus()
		assert.Equal(t, tc.Expected, g.HEAD.String(), tc.Case)
	}
}

// TestGitOperationState runs the operations with the git CLI (skipped when git isn't on PATH), because only git
// knows which files it leaves behind.
func TestGitOperationState(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found on PATH")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	commit := func(dir, file, content string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte(content), 0o644))
		runRealGit(t, dir, "add", ".")
		runRealGit(t, dir, "commit", "-q", "-m", content)
	}

	repo := t.TempDir()
	runRealGit(t, repo, "init", "-q", "-b", "main", ".")
	runRealGit(t, repo, "config", "user.email", "test@example.com")
	runRealGit(t, repo, "config", "user.name", "Test")
	commit(repo, "file.txt", "base")
	runRealGit(t, repo, "checkout", "-q", "-b", "topic")
	commit(repo, "file.txt", "topic")
	commit(repo, "other.txt", "no conflict")
	runRealGit(t, repo, "checkout", "-q", "-b", "release", "main")
	runRealGit(t, repo, "merge", "-q", "--no-ff", "--no-edit", "topic")
	runRealGit(t, repo, "checkout", "-q", "main")
	commit(repo, "file.txt", "main")

	short := func(rev string) string {
		return strings.TrimSpace(runRealGit(t, repo, "rev-parse", "--short=7", rev))
	}

	cases := []struct {
		Case         string
		Expected     string
		Args         []string
		Reftable     bool
		LeftoverPick bool
		Commit       bool
		Merge        bool
		CherryPick   bool
		Revert       bool
	}{
		{Case: "merge", Args: []string{"merge", "topic"}, Expected: "merge branch topic into branch main", Merge: true},
		{
			Case:       "cherry-pick",
			Args:       []string{"cherry-pick", "topic~1"},
			Expected:   "pick commit " + short("topic~1") + " onto branch main",
			CherryPick: true,
		},
		{
			Case:       "cherry-pick of a merge",
			Args:       []string{"cherry-pick", "-m1", "release"},
			Expected:   "pick commit " + short("release") + " onto branch main",
			CherryPick: true,
		},
		{
			Case:       "cherry-pick sequence after a manual commit",
			Args:       []string{"cherry-pick", "topic~1", "topic"},
			Commit:     true,
			Expected:   "pick commit " + short("topic") + " onto branch main",
			CherryPick: true,
		},
		{
			Case:     "revert sequence after a manual commit",
			Args:     []string{"revert", "--no-edit", "topic~1", "topic"},
			Commit:   true,
			Expected: "revert commit " + short("topic") + " onto branch main",
			Revert:   true,
		},
		{
			Case:         "merge with a custom message after an abandoned cherry-pick sequence",
			Args:         []string{"merge", "-m", "custom message", "topic"},
			LeftoverPick: true,
			Expected:     "branch main",
			Merge:        true,
		},
		{
			Case:       "cherry-pick sequence with reftable",
			Args:       []string{"cherry-pick", "topic~1", "topic"},
			Reftable:   true,
			Expected:   "pick commit " + short("topic~1") + " onto branch main",
			CherryPick: true,
		},
		{
			Case:     "revert with reftable",
			Args:     []string{"revert", "--no-edit", "main~1"},
			Reftable: true,
			Expected: "revert commit " + short("main~1") + " onto branch main",
			Revert:   true,
		},
		{Case: "cherry-pick without a commit", Args: []string{"cherry-pick", "--no-commit", "topic"}, Expected: "branch main"},
		{
			Case:     "revert",
			Args:     []string{"revert", "--no-edit", "main~1"},
			Expected: "revert commit " + short("main~1") + " onto branch main",
			Revert:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			dir := t.TempDir()
			require.NoError(t, os.CopyFS(dir, os.DirFS(repo)))

			if tc.Reftable {
				if out, err := realGit(dir, "refs", "migrate", "--ref-format=reftable"); err != nil {
					t.Skipf("git can't migrate to reftable: %s", out)
				}
			}

			if tc.LeftoverPick {
				_, _ = realGit(dir, "cherry-pick", "topic~1", "topic")
				runRealGit(t, dir, "reset", "-q", "--hard")
				require.DirExists(t, filepath.Join(dir, ".git", "sequencer"))
			}

			// a conflict makes git exit with an error
			_, _ = realGit(dir, tc.Args...)

			if tc.Commit {
				commit(dir, "file.txt", "resolved")
			}

			env := &runtime.Terminal{}
			env.Init(&runtime.Flags{PWD: dir})

			g := &Git{}
			g.Init(options.Map{
				BranchIcon:     "branch ",
				CommitIcon:     "commit ",
				MergeIcon:      "merge ",
				CherryPickIcon: "pick ",
				RevertIcon:     "revert ",
			}, env)
			g.SetReferencedFields(template.RefSet{Fields: []string{"Merge"}, Analyzable: true})

			require.True(t, g.Enabled())
			assert.Equal(t, tc.Merge, g.Merge, "merge")
			assert.Equal(t, tc.CherryPick, g.CherryPick, "cherry-pick")
			assert.Equal(t, tc.Revert, g.Revert, "revert")
			assert.Equal(t, tc.Expected, g.HEAD.String())
		})
	}
}

func TestSetPrettyHEADName(t *testing.T) {
	cases := []struct {
		Case         string
		Expected     string
		ShortHash    string
		Tag          string
		HEAD         string
		SymbolicName string
	}{
		{Case: "main", Expected: "branch main", HEAD: BRANCHPREFIX + "main"},
		{Case: "no hash", Expected: "commit 1234567", HEAD: "12345678910"},
		{Case: "hash on tag", ShortHash: "132312322321", Expected: "tag tag-1", HEAD: "12345678910", Tag: "tag-1"},
		{Case: "no hash on tag", Expected: "tag tag-1", Tag: "tag-1"},
		{Case: "hash on commit", ShortHash: "1234567", Expected: "commit 1234567"},
		{Case: "no hash on commit", Expected: "commit 1234567", HEAD: "12345678910"},
		{Case: "reftable main branch", Expected: "branch main", HEAD: "ref: refs/heads/.invalid", SymbolicName: "refs/heads/main"},
		{Case: "reftable detached head", Expected: "commit 1234567", HEAD: "ref: refs/heads/.invalid", SymbolicName: "fatal: ref HEAD is not a symbolic ref"},
	}
	for _, tc := range cases {
		env := new(mock.Environment)
		env.On("FileContent", "/HEAD").Return(tc.HEAD)
		env.On("GOOS").Return("unix")
		env.On("IsWsl").Return(false)
		// Mock rev-parse HEAD for detached HEAD cases
		headValue := tc.HEAD
		if headValue == "" || strings.HasSuffix(tc.HEAD, ".invalid") {
			headValue = "12345678910"
		}
		env.MockGitCommand("", headValue, "rev-parse", "HEAD")
		env.MockGitCommand("", tc.Tag, "describe", "--tags", "--exact-match")
		env.MockGitCommand("", tc.SymbolicName, "rev-parse", "--symbolic-full-name", "HEAD")

		props := options.Map{
			BranchIcon: "branch ",
			CommitIcon: "commit ",
			TagIcon:    "tag ",
		}

		g := &Git{
			command:   GITCOMMAND,
			ShortHash: tc.ShortHash,
		}
		g.Init(props, env)
		g.mainSCMDir = ""

		g.updateHEADReference()
		assert.Equal(t, tc.Expected, g.HEAD.String(), tc.Case)
	}
}

func TestSetGitStatus(t *testing.T) {
	cases := []struct {
		ExpectedWorking      *GitStatus
		ExpectedStaging      *GitStatus
		Case                 string
		Output               string
		ExpectedHash         string
		ExpectedRef          string
		ExpectedUpstream     string
		ExpectedAhead        int
		ExpectedBehind       int
		ExpectedUpstreamGone bool
	}{
		{
			Case: "all different options on working and staging, no remote",
			Output: `
			# branch.oid 1234567891011121314
			# branch.head rework-git-status
			1 .R N...
			1 .C N...
			1 .M N...
			1 .m N...
			1 .A N...
			1 .D N...
			1 .A N...
			1 .U N...
			1 A. N...
			`,
			ExpectedWorking:      &GitStatus{Modified: 4, Added: 2, Deleted: 1, Unmerged: 1},
			ExpectedStaging:      &GitStatus{Added: 1},
			ExpectedHash:         "1234567",
			ExpectedRef:          "rework-git-status",
			ExpectedUpstreamGone: true,
		},
		{
			Case: "all different options on working and staging, with remote",
			Output: `
			# branch.oid 1234567891011121314
			# branch.head rework-git-status
			# branch.upstream origin/rework-git-status
			# branch.ab +0 -0
			1 .R N...
			1 .C N...
			1 .M N...
			1 .m N...
			1 .A N...
			1 .D N...
			1 .A N...
			1 .U N...
			1 A. N...
			`,
			ExpectedWorking:  &GitStatus{Modified: 4, Added: 2, Deleted: 1, Unmerged: 1},
			ExpectedStaging:  &GitStatus{Added: 1},
			ExpectedUpstream: "origin/rework-git-status",
			ExpectedHash:     "1234567",
			ExpectedRef:      "rework-git-status",
		},
		{
			Case: "remote with equal branch",
			Output: `
			# branch.oid 1234567891011121314
			# branch.head rework-git-status
			# branch.upstream origin/rework-git-status
			# branch.ab +0 -0
			`,
			ExpectedUpstream: "origin/rework-git-status",
			ExpectedHash:     "1234567",
			ExpectedRef:      "rework-git-status",
		},
		{
			Case: "remote with branch status",
			Output: `
			# branch.oid 1234567891011121314
			# branch.head rework-git-status
			# branch.upstream origin/rework-git-status
			# branch.ab +2 -1
			`,
			ExpectedUpstream: "origin/rework-git-status",
			ExpectedHash:     "1234567",
			ExpectedRef:      "rework-git-status",
			ExpectedAhead:    2,
			ExpectedBehind:   1,
		},
		{
			Case: "untracked files",
			Output: `
			# branch.oid 1234567891011121314
			# branch.head main
			# branch.upstream origin/main
			# branch.ab +0 -0
			? q
			? qq
			? qqq
			`,
			ExpectedUpstream: "origin/main",
			ExpectedHash:     "1234567",
			ExpectedRef:      "main",
			ExpectedWorking:  &GitStatus{Untracked: 3},
		},
		{
			Case: "remote branch was deleted",
			Output: `
			# branch.oid 1234567891011121314
			# branch.head branch-is-gone
			# branch.upstream origin/branch-is-gone
			`,
			ExpectedUpstream:     "origin/branch-is-gone",
			ExpectedHash:         "1234567",
			ExpectedRef:          "branch-is-gone",
			ExpectedUpstreamGone: true,
		},
		{
			Case: "every kind of merge conflict",
			Output: `
			# branch.oid 1234567891011121314
			# branch.head rework-git-status
			# branch.upstream origin/rework-git-status
			# branch.ab +0 -0
			1 M. N...
			1 .M N...
			u DD N...
			u AU N...
			u UD N...
			u UA N...
			u DU N...
			u AA N...
			u UU N...
			`,
			ExpectedUpstream: "origin/rework-git-status",
			ExpectedHash:     "1234567",
			ExpectedRef:      "rework-git-status",
			ExpectedWorking:  &GitStatus{Modified: 1, Unmerged: 7},
			ExpectedStaging:  &GitStatus{Modified: 1, Unmerged: 7},
		},
	}
	for _, tc := range cases {
		env := new(mock.Environment)
		env.On("GOOS").Return("unix")
		env.On("IsWsl").Return(false)
		env.MockGitCommand("", strings.ReplaceAll(tc.Output, "\t", ""), "status", "-unormal", "--branch", "--porcelain=2")

		g := &Git{
			command: GITCOMMAND,
		}
		g.Init(options.Map{}, env)

		if tc.ExpectedWorking == nil {
			tc.ExpectedWorking = &GitStatus{}
		}

		if tc.ExpectedStaging == nil {
			tc.ExpectedStaging = &GitStatus{}
		}

		tc.ExpectedStaging.Formats = map[string]string{}
		tc.ExpectedWorking.Formats = map[string]string{}
		g.setStatus()
		assert.Equal(t, tc.ExpectedStaging, g.Staging, tc.Case)
		assert.Equal(t, tc.ExpectedWorking, g.Working, tc.Case)
		assert.Equal(t, tc.ExpectedHash, g.ShortHash, tc.Case)
		assert.Equal(t, tc.ExpectedRef, g.Ref, tc.Case)
		assert.Equal(t, tc.ExpectedUpstream, g.Upstream, tc.Case)
		assert.Equal(t, tc.ExpectedUpstreamGone, g.UpstreamGone, tc.Case)
		assert.Equal(t, tc.ExpectedAhead, g.Ahead, tc.Case)
		assert.Equal(t, tc.ExpectedBehind, g.Behind, tc.Case)
	}
}

func TestGetStashContextZeroEntries(t *testing.T) {
	cases := []struct {
		Case         string
		StashContent string
		GitDir       string
		HEAD         string
		RevList      string
		Expected     int
	}{
		{Case: "unknown git directory", Expected: 0, StashContent: ""},
		{Case: "two entries", Expected: 2, StashContent: "1\n2\n"},
		{Case: "four entries", Expected: 4, StashContent: "1\n2\n3\n4\n\n"},
		// the mock panics when git runs without a RevList
		{Case: "no stash, git is not needed", Expected: 0, GitDir: "/repo/.git", HEAD: "ref: refs/heads/main\n"},
		{Case: "reftable, only git can tell", Expected: 3, GitDir: "/repo/.git", HEAD: "ref: refs/heads/.invalid\n", RevList: "3\n"},
		{Case: "reftable without a stash", Expected: 0, GitDir: "/repo/.git", HEAD: "ref: refs/heads/.invalid\n", RevList: "0\n"},
	}
	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			env := new(mock.Environment)
			env.On("FileContent", tc.GitDir+"/logs/refs/stash").Return(tc.StashContent)
			env.On("FileContent", tc.GitDir+"/HEAD").Return(tc.HEAD)

			g := &Git{}
			g.scmDir = tc.GitDir
			g.mainSCMDir = tc.GitDir
			g.Init(options.Map{}, env)

			if tc.GitDir != "" {
				g.command = GITCOMMAND
			}

			if tc.RevList != "" {
				env.MockGitCommand("", tc.RevList, "rev-list", "--walk-reflogs", "--ignore-missing", "--count", "refs/stash")
			}

			got := g.StashCount()
			assert.Equal(t, tc.Expected, got)
		})
	}
}

func TestGitCleanSSHURL(t *testing.T) {
	cases := []struct {
		Case     string
		Expected string
		Upstream string
	}{
		{Case: "regular URL", Expected: "https://src.example.com/user/repo", Upstream: "/src.example.com/user/repo.git"},
		{Case: "domain:path", Expected: "https://host.xz/path/to/repo", Upstream: "host.xz:/path/to/repo.git/"},
		{Case: "ssh with port", Expected: "https://host.xz/path/to/repo", Upstream: "ssh://user@host.xz:1234/path/to/repo.git"},
		{Case: "ssh with 3-digit port", Expected: "https://host.xz/path/to/repo", Upstream: "ssh://user@host.xz:234/path/to/repo.git"},
		{Case: "ssh with port, trailing slash", Expected: "https://host.xz/path/to/repo", Upstream: "ssh://user@host.xz:1234/path/to/repo.git/"},
		{Case: "ssh without port", Expected: "https://host.xz/path/to/repo", Upstream: "ssh://user@host.xz/path/to/repo.git/"},
		{Case: "ssh port, no user", Expected: "https://host.xz/path/to/repo", Upstream: "ssh://host.xz:1234/path/to/repo.git"},
		{Case: "ssh no port, no user", Expected: "https://host.xz/path/to/repo", Upstream: "ssh://host.xz/path/to/repo.git"},
		{Case: "rsync no port, no user", Expected: "https://host.xz/path/to/repo", Upstream: "rsync://host.xz/path/to/repo.git/"},
		{Case: "git no port, no user", Expected: "https://host.xz/path/to/repo", Upstream: "git://host.xz/path/to/repo.git"},
		{Case: "gitea no port, no user", Expected: "https://src.example.com/user/repo", Upstream: "_gitea@src.example.com:user/repo.git"},
		{Case: "git@ with user", Expected: "https://github.com/JanDeDobbeleer/oh-my-posh", Upstream: "git@github.com:JanDeDobbeleer/oh-my-posh"},
		{Case: "unsupported", Upstream: "\\test\\repo.git"},
		{Case: "Azure DevOps, https", Expected: "https://dev.azure.com/posh/oh-my-posh/_git/website", Upstream: "https://posh@dev.azure.com/posh/oh-my-posh/_git/website"},
		{Case: "Azure DevOps, ssh", Expected: "https://dev.azure.com/posh/oh-my-posh/_git/website", Upstream: "git@ssh.dev.azure.com:v3/posh/oh-my-posh/website"},
	}
	for _, tc := range cases {
		g := &Git{}
		upstreamURL := g.cleanUpstreamURL(tc.Upstream)
		assert.Equal(t, tc.Expected, upstreamURL, tc.Case)
	}
}

func TestGitUpstream(t *testing.T) {
	cases := []struct {
		Case     string
		Expected string
		Upstream string
	}{
		{Case: "No upstream", Expected: "G", Upstream: ""},
		{Case: "SSH url", Expected: "G", Upstream: "ssh://git@git.my.domain:3001/ADIX7/dotconfig.git"},
		{Case: "Gitea", Expected: "EX", Upstream: "_gitea@src.example.com:user/repo.git"},
		{Case: "GitHub", Expected: "GH", Upstream: "github.com/test"},
		{Case: "GitLab", Expected: "GL", Upstream: "gitlab.com/test"},
		{Case: "Bitbucket", Expected: "BB", Upstream: "bitbucket.org/test"},
		{Case: "Azure DevOps", Expected: "AD", Upstream: "dev.azure.com/test"},
		{Case: "Azure DevOps Dos", Expected: "AD", Upstream: "test.visualstudio.com"},
		{Case: "CodeCommit", Expected: "AC", Upstream: "codecommit::eu-west-1://test-repository"},
		{Case: "Codeberg", Expected: "CB", Upstream: "codeberg.org:user/repo.git"},
		{Case: "Gitstash", Expected: "G", Upstream: "gitstash.com/test"},
		{Case: "My custom server", Expected: "CU", Upstream: "mycustom.server/test"},
		{Case: "GitHub with dash", Expected: "GH", Upstream: "github.com:pixel48/custom-reg"},
	}
	for _, tc := range cases {
		env := &mock.Environment{}
		env.On("IsWsl").Return(false)
		env.On("RunCommand", "git", []string{"-C", "", "--no-optional-locks", "-c", "core.quotepath=false",
			"-c", "color.status=false", "remote", "get-url", origin}).Return(tc.Upstream, nil)
		env.On("GOOS").Return("unix")
		props := options.Map{
			GithubIcon:      "GH",
			GitlabIcon:      "GL",
			BitbucketIcon:   "BB",
			AzureDevOpsIcon: "AD",
			CodeCommit:      "AC",
			CodebergIcon:    "CB",
			GitIcon:         "G",
			UpstreamIcons: map[string]string{
				"mycustom.server": "CU",
				"src.example.com": "EX",
			},
		}

		g := &Git{
			command:  GITCOMMAND,
			Upstream: "origin/main",
		}
		g.Init(props, env)

		g.commonCfgOnce = sync.Once{}
		g.commonCfgOnce.Do(func() {
			g.commonCfgErr = errors.New("no config")
		})

		upstreamIcon := g.getUpstreamIcon(remoteNameOrOrigin(g.Upstream))
		assert.Equal(t, tc.Expected, upstreamIcon.String(), tc.Case)
	}
}

func TestGetRemoteURLAsksGitOncePerConfig(t *testing.T) {
	type config struct {
		Error    error
		Remote   string
		Worktree string
		Common   runtime.FileStat
		Global   runtime.FileStat
		XDG      runtime.FileStat
	}

	home := filepath.Join("home", "user")
	before := config{Remote: origin, Worktree: "one", Common: runtime.FileStat{ModTime: 1, Size: 10}}

	cases := []struct {
		Case  string
		After config
		Asked bool
	}{
		{Case: "nothing changed", After: before},
		{
			Case:  "remote changed",
			After: config{Remote: origin, Worktree: "one", Common: runtime.FileStat{ModTime: 2, Size: 10}},
			Asked: true,
		},
		{
			Case:  "global config created",
			After: config{Remote: origin, Worktree: "one", Common: before.Common, Global: runtime.FileStat{ModTime: 1, Size: 10}},
			Asked: true,
		},
		{
			Case:  "XDG config created",
			After: config{Remote: origin, Worktree: "one", Common: before.Common, XDG: runtime.FileStat{ModTime: 1, Size: 10}},
			Asked: true,
		},
		{Case: "other remote", After: config{Remote: "upstream", Worktree: "one", Common: before.Common}, Asked: true},
		{Case: "other worktree", After: config{Remote: origin, Worktree: "two", Common: before.Common}, Asked: true},
		{Case: "unreadable config", After: config{Remote: origin, Worktree: "one", Error: errors.New("no permission")}, Asked: true},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			cache.Session.DeleteAll()
			t.Cleanup(cache.Session.DeleteAll)

			remoteURL := func(c config, answer string) string {
				commonDir := filepath.Join("repo", ".git")
				worktreeDir := filepath.Join(commonDir, "worktrees", c.Worktree)

				env := new(mock.Environment)
				env.On("Home").Return(home)
				env.On("Getenv", "XDG_CONFIG_HOME").Return("")
				env.On("StatFile", filepath.Join(commonDir, "config")).Return(c.Common, c.Error)
				env.On("StatFile", filepath.Join(worktreeDir, "config.worktree")).Return(runtime.FileStat{}, errors.New("no such file"))
				env.On("StatFile", filepath.Join(home, ".gitconfig")).Return(c.Global, nil)
				env.On("StatFile", filepath.Join(home, ".config", "git", "config")).Return(c.XDG, nil)
				env.MockGitCommand("", answer, "remote", "get-url", c.Remote)

				g := &Git{command: GITCOMMAND}
				g.scmDir = commonDir
				g.mainSCMDir = worktreeDir
				g.Init(options.Map{}, env)

				return g.getRemoteURL(c.Remote)
			}

			require.Equal(t, "https://example.com/before", remoteURL(before, "https://example.com/before"))

			expected := "https://example.com/before"
			if tc.Asked {
				expected = "https://example.com/after"
			}

			assert.Equal(t, expected, remoteURL(tc.After, "https://example.com/after"))
		})
	}
}

func TestGetBranchStatus(t *testing.T) {
	cases := []struct {
		Case         string
		Expected     string
		Upstream     string
		Ahead        int
		Behind       int
		UpstreamGone bool
	}{
		{Case: "Equal with remote", Expected: "equal", Upstream: branchName},
		{Case: "Ahead", Expected: "up2", Ahead: 2},
		{Case: "Behind", Expected: "down8", Behind: 8},
		{Case: "Behind and ahead", Expected: "up7 down8", Behind: 8, Ahead: 7},
		{Case: "Gone", Expected: "gone", Upstream: branchName, UpstreamGone: true},
		{Case: "No remote", Expected: "", Upstream: ""},
		{Case: "Default (bug)", Expected: "", Behind: -8, Upstream: "wonky"},
	}

	for _, tc := range cases {
		props := options.Map{
			BranchAheadIcon:     "up",
			BranchBehindIcon:    "down",
			BranchIdenticalIcon: "equal",
			BranchGoneIcon:      "gone",
		}

		g := &Git{
			Upstream:     tc.Upstream,
			Ahead:        tc.Ahead,
			Behind:       tc.Behind,
			UpstreamGone: tc.UpstreamGone,
		}
		g.Init(props, new(mock.Environment))

		g.setBranchStatus()
		assert.Equal(t, tc.Expected, g.BranchStatus.String(), tc.Case)
	}
}

func TestGitTemplateString(t *testing.T) {
	cases := []struct {
		Git      *Git
		Case     string
		Expected string
		Template string
	}{
		{
			Case:     "Only HEAD name",
			Expected: branchName,
			Template: "{{ .HEAD }}",
			Git: &Git{
				HEAD:   template.RawMarkup(branchName),
				Behind: 2,
			},
		},
		{
			Case:     "Working area changes",
			Expected: "main \uF044 +2 ~3",
			Template: "{{ .HEAD }}{{ if .Working.Changed }} \uF044 {{ .Working.String }}{{ end }}",
			Git: &Git{
				HEAD: template.RawMarkup(branchName),
				Working: &GitStatus{
					Added:    2,
					Modified: 3,
				},
			},
		},
		{
			Case:     "No working area changes",
			Expected: branchName,
			Template: "{{ .HEAD }}{{ if .Working.Changed }} \uF044 {{ .Working.String }}{{ end }}",
			Git: &Git{
				HEAD:    template.RawMarkup(branchName),
				Working: &GitStatus{},
			},
		},
		{
			Case:     "Working and staging area changes",
			Expected: "main \uF046 +5 ~1 \uF044 +2 ~3",
			Template: "{{ .HEAD }}{{ if .Staging.Changed }} \uF046 {{ .Staging.String }}{{ end }}{{ if .Working.Changed }} \uF044 {{ .Working.String }}{{ end }}",
			Git: &Git{
				HEAD: template.RawMarkup(branchName),
				Working: &GitStatus{
					Added:    2,
					Modified: 3,
				},
				Staging: &GitStatus{
					Added:    5,
					Modified: 1,
				},
			},
		},
		{
			Case:     "Working and staging area changes with separator",
			Expected: "main \uF046 +5 ~1 | \uF044 +2 ~3",
			Template: "{{ .HEAD }}{{ if .Staging.Changed }} \uF046 {{ .Staging.String }}{{ end }}{{ if and (.Working.Changed) (.Staging.Changed) }} |{{ end }}{{ if .Working.Changed }} \uF044 {{ .Working.String }}{{ end }}", //nolint:lll
			Git: &Git{
				HEAD: template.RawMarkup(branchName),
				Working: &GitStatus{
					Added:    2,
					Modified: 3,
				},
				Staging: &GitStatus{
					Added:    5,
					Modified: 1,
				},
			},
		},
		{
			Case:     "Working and staging area changes with separator and stash count",
			Expected: "main \uF046 +5 ~1 | \uF044 +2 ~3 \ueb4b 3",
			Template: "{{ .HEAD }}{{ if .Staging.Changed }} \uF046 {{ .Staging.String }}{{ end }}{{ if and (.Working.Changed) (.Staging.Changed) }} |{{ end }}{{ if .Working.Changed }} \uF044 {{ .Working.String }}{{ end }}{{ if gt .StashCount 0 }} \ueb4b {{ .StashCount }}{{ end }}", //nolint:lll
			Git: &Git{
				HEAD: template.RawMarkup(branchName),
				Working: &GitStatus{
					Added:    2,
					Modified: 3,
				},
				Staging: &GitStatus{
					Added:    5,
					Modified: 1,
				},
				stashCount: 3,
				poshgit:    true,
			},
		},
		{
			Case:     "No local changes",
			Expected: branchName,
			Template: "{{ .HEAD }}{{ if .Staging.Changed }} \uF046{{ .Staging.String }}{{ end }}{{ if .Working.Changed }} \uF044{{ .Working.String }}{{ end }}",
			Git: &Git{
				HEAD:    template.RawMarkup(branchName),
				Staging: &GitStatus{},
				Working: &GitStatus{},
			},
		},
		{
			Case:     "Upstream Icon",
			Expected: "from GitHub on main",
			Template: "from {{ .UpstreamIcon }} on {{ .HEAD }}",
			Git: &Git{
				HEAD:         template.RawMarkup(branchName),
				Staging:      &GitStatus{},
				Working:      &GitStatus{},
				UpstreamIcon: template.RawMarkup("GitHub"),
			},
		},
	}

	for _, tc := range cases {
		env := new(mock.Environment)
		tc.Git.env = env
		tc.Git.options = options.Map{}
		assert.Equal(t, tc.Expected, renderTemplate(env, tc.Template, tc.Git), tc.Case)
	}
}

func TestGitUntrackedMode(t *testing.T) {
	cases := []struct {
		UntrackedModes map[string]string
		Case           string
		Expected       string
	}{
		{
			Case:     "Default mode - no map",
			Expected: "-unormal",
		},
		{
			Case:     "Default mode - no match",
			Expected: "-unormal",
			UntrackedModes: map[string]string{
				"bar": "no",
			},
		},
		{
			Case:     "No mode - match",
			Expected: "-uno",
			UntrackedModes: map[string]string{
				"foo": "no",
				"bar": "normal",
			},
		},
		{
			Case:     "Global mode",
			Expected: "-uno",
			UntrackedModes: map[string]string{
				"*": "no",
			},
		},
	}

	for _, tc := range cases {
		props := options.Map{
			UntrackedModes: tc.UntrackedModes,
		}

		g := &Git{
			repoRootDir: "foo",
		}
		g.Init(props, new(mock.Environment))

		got := g.getUntrackedFilesMode()
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestGitIgnoreSubmodules(t *testing.T) {
	cases := []struct {
		IgnoreSubmodules map[string]string
		Case             string
		Expected         string
	}{
		{
			Case:     "Override",
			Expected: "--ignore-submodules=all",
			IgnoreSubmodules: map[string]string{
				"foo": "all",
			},
		},
		{
			Case: "Default mode - empty",
			IgnoreSubmodules: map[string]string{
				"bar": "no",
			},
		},
		{
			Case:     "Global mode",
			Expected: "--ignore-submodules=dirty",
			IgnoreSubmodules: map[string]string{
				"*": "dirty",
			},
		},
	}

	for _, tc := range cases {
		props := options.Map{
			IgnoreSubmodules: tc.IgnoreSubmodules,
		}

		g := &Git{
			repoRootDir: "foo",
		}
		g.Init(props, new(mock.Environment))

		got := g.getIgnoreSubmodulesMode()
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestGitCommit(t *testing.T) {
	cases := []struct {
		Case     string
		Expected *Commit
		Output   string
	}{
		{
			Case: "Clean commit",
			Output: `
			an:Jan De Dobbeleer
			ae:jan@ohmyposh.dev
			cn:Jan De Dobbeleer
			ce:jan@ohmyposh.dev
			at:1673176335
			su:docs(error): you can't use cross segment properties
			ha:1234567891011121314
			rf:HEAD -> refs/heads/main, tag: refs/tags/tag-1, tag: refs/tags/0.3.4, refs/remotes/origin/main, refs/remotes/origin/dev, refs/heads/dev, refs/remotes/origin/HEAD
			`,
			Expected: &Commit{
				Author: &User{
					Name:  "Jan De Dobbeleer",
					Email: "jan@ohmyposh.dev",
				},
				Committer: &User{
					Name:  "Jan De Dobbeleer",
					Email: "jan@ohmyposh.dev",
				},
				Subject:   "docs(error): you can't use cross segment properties",
				Timestamp: time.Unix(1673176335, 0),
				Refs: &Refs{
					Tags:    []string{"tag-1", "0.3.4"},
					Heads:   []string{"main", "dev"},
					Remotes: []string{"origin/main", "origin/dev"},
				},
				Sha: "1234567891011121314",
			},
		},
		{
			Case: "No commit output",
			Expected: &Commit{
				Author:    &User{},
				Committer: &User{},
				Refs:      &Refs{},
			},
		},
		{
			Case: "No author",
			Output: `
			an:
			ae:
			cn:Jan De Dobbeleer
			ce:jan@ohmyposh.dev
			at:1673176335
			su:docs(error): you can't use cross segment properties
			`,
			Expected: &Commit{
				Author: &User{},
				Committer: &User{
					Name:  "Jan De Dobbeleer",
					Email: "jan@ohmyposh.dev",
				},
				Subject:   "docs(error): you can't use cross segment properties",
				Timestamp: time.Unix(1673176335, 0),
				Refs:      &Refs{},
			},
		},
		{
			Case: "No refs",
			Output: `
			rf:HEAD
			`,
			Expected: &Commit{
				Author:    &User{},
				Committer: &User{},
				Refs:      &Refs{},
			},
		},
		{
			Case: "Just tag ref",
			Output: `
			rf:HEAD, tag: refs/tags/tag-1
			`,
			Expected: &Commit{
				Author:    &User{},
				Committer: &User{},
				Refs: &Refs{
					Tags: []string{"tag-1"},
				},
			},
		},
		{
			Case: "Feature branch including slash",
			Output: `
			rf:HEAD, tag: refs/tags/feat/feat-1
			`,
			Expected: &Commit{
				Author:    &User{},
				Committer: &User{},
				Refs: &Refs{
					Tags: []string{"feat/feat-1"},
				},
			},
		},
		{
			Case: "Bad timestamp",
			Output: `
			at:err
			`,
			Expected: &Commit{
				Author:    &User{},
				Committer: &User{},
				Refs:      &Refs{},
			},
		},
	}

	for _, tc := range cases {
		env := new(mock.Environment)
		env.MockGitCommand("", tc.Output, "log", "-1", "--pretty=format:an:%an%nae:%ae%ncn:%cn%nce:%ce%nat:%at%nsu:%s%nha:%H%nrf:%D", "--decorate=full")

		g := &Git{
			command: GITCOMMAND,
		}
		g.Init(options.Map{}, env)

		got := g.Commit()
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestGitRemotes(t *testing.T) {
	cases := []struct {
		ExpectedRemotes map[string]string
		Case            string
		Config          string
		Expected        int
	}{
		{
			Case:            "Empty config file",
			Expected:        0,
			ExpectedRemotes: map[string]string{},
		},
		{
			Case:     "Two remotes",
			Expected: 2,
			Config: `
[remote "origin"]
	url = git@github.com:JanDeDobbeleer/test.git
	fetch = +refs/heads/*:refs/remotes/origin/*
[remote "upstream"]
	url = git@github.com:microsoft/test.git
	fetch = +refs/heads/*:refs/remotes/upstream/*
`,
			ExpectedRemotes: map[string]string{
				"origin":   "https://github.com/JanDeDobbeleer/test",
				"upstream": "https://github.com/microsoft/test",
			},
		},
		{
			Case:     "One remote",
			Expected: 1,
			Config: `
[remote "origin"]
	url = git@github.com:JanDeDobbeleer/test.git
	fetch = +refs/heads/*:refs/remotes/origin/*
`,
			ExpectedRemotes: map[string]string{
				"origin": "https://github.com/JanDeDobbeleer/test",
			},
		},
		{
			Case:            "Broken config",
			Expected:        0,
			Config:          "{{}}",
			ExpectedRemotes: map[string]string{},
		},
		{
			Case:     "Three remotes with different URL formats",
			Expected: 3,
			Config: `
[remote "origin"]
	url = git@github.com:JanDeDobbeleer/test.git
	fetch = +refs/heads/*:refs/remotes/origin/*
[remote "upstream"]
	url = https://github.com/microsoft/test.git
	fetch = +refs/heads/*:refs/remotes/upstream/*
[remote "fork"]
	url = git@gitlab.com:user/test.git
	fetch = +refs/heads/*:refs/remotes/fork/*
`,
			ExpectedRemotes: map[string]string{
				"origin":   "https://github.com/JanDeDobbeleer/test",
				"upstream": "https://github.com/microsoft/test.git",
				"fork":     "https://gitlab.com/user/test",
			},
		},
	}

	for _, tc := range cases {
		env := new(mock.Environment)

		g := &Git{
			repoRootDir: "foo",
			scmDir:      ".git",
		}
		g.Init(options.Map{}, env)

		g.commonCfgOnce = sync.Once{}
		g.commonCfgOnce.Do(func() {
			g.commonCfg, g.commonCfgErr = ini.Load(tc.Config)
		})

		got := g.Remotes()
		assert.Equal(t, tc.Expected, len(got), tc.Case)

		// Verify the actual remote names and URLs
		for name, expectedURL := range tc.ExpectedRemotes {
			actualURL, exists := got[name]
			assert.True(t, exists, "%s: expected remote '%s' to exist", tc.Case, name)
			assert.Equal(t, expectedURL, actualURL, "%s: remote '%s' URL mismatch", tc.Case, name)
		}
	}
}

func TestGitRepoName(t *testing.T) {
	cases := []struct {
		Case       string
		Expected   string
		WorkingDir string
		RealDir    string
		IsWorkTree bool
	}{
		{
			Case:       "In worktree",
			Expected:   "oh-my-posh",
			IsWorkTree: true,
			WorkingDir: "/Users/jan/Code/oh-my-posh/.git/worktrees/oh-my-posh2",
		},
		{
			Case:       "Not in worktree",
			Expected:   "oh-my-posh",
			IsWorkTree: false,
			RealDir:    "/Users/jan/Code/oh-my-posh",
		},
		{
			Case:       "In worktree, unexpected dir",
			Expected:   "",
			IsWorkTree: true,
			WorkingDir: "/Users/jan/Code/oh-my-posh2",
		},
	}

	for _, tc := range cases {
		env := new(mock.Environment)
		env.On("PathSeparator").Return("/")
		env.On("GOOS").Return(runtime.LINUX)
		env.On("HasFolder", testify_.Anything).Return(false)
		env.On("HasFilesInDir", testify_.Anything, testify_.Anything).Return(false)
		env.On("FileContent", testify_.Anything).Return("")

		g := &Git{
			repoRootDir: tc.RealDir,
			mainSCMDir:  tc.WorkingDir,
			IsWorkTree:  tc.IsWorkTree,
		}
		g.Init(options.Map{}, env)

		got := g.repoName()
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestParseMainWorktree(t *testing.T) {
	cases := []struct {
		Case     string
		Output   string
		Expected string
		Valid    bool
	}{
		{
			Case: "main worktree",
			Output: "worktree /repo/main\x00HEAD 1234567890abcdef\x00branch refs/heads/main\x00\x00" +
				"worktree /repo/linked\x00HEAD abcdef1234567890\x00branch refs/heads/feature\x00\x00",
			Expected: "/repo/main",
			Valid:    true,
		},
		{
			Case:     "path with spaces and newline",
			Output:   "worktree /repo/main path\nwith newline\x00HEAD 1234567890abcdef\x00branch refs/heads/main\x00\x00",
			Expected: "/repo/main path\nwith newline",
			Valid:    true,
		},
		{
			Case:   "bare main repository",
			Output: "worktree /repo/main.git\x00bare\x00\x00worktree /repo/linked\x00HEAD 1234567890abcdef\x00\x00",
			Valid:  true,
		},
		{
			Case: "empty output",
		},
		{
			Case:   "missing record terminator",
			Output: "worktree /repo/main\x00HEAD 1234567890abcdef",
		},
		{
			Case:   "missing worktree field",
			Output: "HEAD 1234567890abcdef\x00branch refs/heads/main\x00\x00",
		},
		{
			Case:   "empty worktree path",
			Output: "worktree \x00HEAD 1234567890abcdef\x00\x00",
		},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			got, valid := parseMainWorktree(tc.Output)
			assert.Equal(t, tc.Expected, got)
			assert.Equal(t, tc.Valid, valid)
		})
	}
}

func TestGitMainWorktree(t *testing.T) {
	cases := []struct {
		Case          string
		Output        string
		CommandError  error
		Expected      string
		Linked        bool
		ExpectedCalls int
	}{
		{
			Case: "not a linked worktree",
		},
		{
			Case:          "linked worktree",
			Output:        "worktree /repo/main\x00HEAD 1234567890abcdef\x00branch refs/heads/main\x00\x00",
			Expected:      "/repo/main",
			Linked:        true,
			ExpectedCalls: 1,
		},
		{
			Case:          "command failure",
			CommandError:  errors.New("git failed"),
			Linked:        true,
			ExpectedCalls: 1,
		},
		{
			Case:          "malformed output",
			Output:        "worktree /repo/main",
			Linked:        true,
			ExpectedCalls: 1,
		},
	}

	for index, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			commonDir := fmt.Sprintf("/repo/%d/.git", index)
			key := fmt.Sprintf("%s@%s", mainWorktreeCacheKey, commonDir)
			cache.Session.Delete(key)
			t.Cleanup(func() {
				cache.Session.Delete(key)
			})

			env := new(mock.Environment)
			if tc.ExpectedCalls > 0 {
				args := []string{
					"-C", "/repo/linked",
					"--no-optional-locks",
					"-c", "core.quotepath=false",
					"-c", "color.status=false",
					"worktree", "list", "--porcelain", "-z",
				}
				env.On("RunCommand", GITCOMMAND, args).Return(tc.Output, tc.CommandError).Once()
			}

			g := &Git{
				command:     GITCOMMAND,
				repoRootDir: "/repo/linked",
				scmDir:      commonDir,
				IsWorkTree:  tc.Linked,
			}
			g.Init(options.Map{}, env)

			got := renderTemplate(env, "{{ .MainWorktree }}|{{ .MainWorktree }}", g)

			assert.Equal(t, tc.Expected+"|"+tc.Expected, got)
			env.AssertNumberOfCalls(t, "RunCommand", tc.ExpectedCalls)
		})
	}
}

func TestGitMainWorktreeSessionCache(t *testing.T) {
	const (
		mainWorktree = TestRootPath + "repo/main"
		firstRoot    = TestRootPath + "repo/linked-one"
		secondRoot   = TestRootPath + "repo/linked-two"
		commonDir    = mainWorktree + "/.git"
	)

	key := fmt.Sprintf("%s@%s", mainWorktreeCacheKey, commonDir)
	cache.Session.Delete(key)
	t.Cleanup(func() {
		cache.Session.Delete(key)
	})

	firstEnv := new(mock.Environment)
	firstGitFile := &runtime.FileInfo{
		Path:         firstRoot + "/.git",
		ParentFolder: firstRoot,
	}
	firstAdminDir := commonDir + "/worktrees/linked-one"
	firstEnv.On("FileContent", firstGitFile.Path).Return("gitdir: " + firstAdminDir)
	firstEnv.On("FileContent", filepath.Join(firstAdminDir, "gitdir")).Return(firstRoot + "/.git")
	firstEnv.MockGitCommand(
		firstRoot+"/",
		"worktree "+mainWorktree+"\x00HEAD 1234567890abcdef\x00branch refs/heads/main\x00\x00",
		"worktree", "list", "--porcelain", "-z",
	)
	first := &Git{}
	first.Init(options.Map{}, firstEnv)
	require.True(t, first.hasWorktree(firstGitFile))
	first.command = GITCOMMAND

	secondEnv := new(mock.Environment)
	secondGitFile := &runtime.FileInfo{
		Path:         secondRoot + "/.git",
		ParentFolder: secondRoot,
	}
	secondAdminDir := commonDir + "/worktrees/linked-two"
	secondEnv.On("FileContent", secondGitFile.Path).Return("gitdir: ../main/.git/worktrees/linked-two")
	secondEnv.On("FileContent", filepath.Join(secondAdminDir, "gitdir")).Return("../../../../linked-two/.git")
	second := &Git{}
	second.Init(options.Map{}, secondEnv)
	require.True(t, second.hasWorktree(secondGitFile))
	second.command = GITCOMMAND

	assert.Equal(t, firstAdminDir, first.mainSCMDir)
	assert.Equal(t, secondAdminDir, second.mainSCMDir)
	assert.Equal(t, commonDir, first.commonGitDir())
	assert.Equal(t, commonDir, second.commonGitDir())

	assert.Equal(t, mainWorktree, first.MainWorktree())
	assert.Equal(t, mainWorktree, second.MainWorktree())
	firstEnv.AssertNumberOfCalls(t, "RunCommand", 1)
	secondEnv.AssertNotCalled(t, "RunCommand", testify_.Anything, testify_.Anything)
}

func TestGitMainWorktreeConvertsWSLPath(t *testing.T) {
	const (
		commonDir      = "C:/repo/main/.git"
		windowsPath    = "C:/repo/main"
		linuxPath      = "/mnt/c/repo/main"
		linkedWorktree = "C:/repo/linked"
	)

	key := fmt.Sprintf("%s@%s", mainWorktreeCacheKey, commonDir)
	cache.Session.Delete(key)
	t.Cleanup(func() {
		cache.Session.Delete(key)
	})

	env := new(mock.Environment)
	env.On("RunCommand", "git.exe", []string{
		"-C", linkedWorktree,
		"--no-optional-locks",
		"-c", "core.quotepath=false",
		"-c", "color.status=false",
		"worktree", "list", "--porcelain", "-z",
	}).Return("worktree "+windowsPath+"\x00HEAD 1234567890abcdef\x00branch refs/heads/main\x00\x00", nil).Once()
	env.On("ConvertToLinuxPath").Return(linuxPath).Once()

	g := &Git{
		command:         "git.exe",
		repoRootDir:     linkedWorktree,
		mainSCMDir:      commonDir + "/worktrees/linked",
		IsWslSharedPath: true,
		IsWorkTree:      true,
	}
	g.Init(options.Map{}, env)

	assert.Equal(t, linuxPath, g.MainWorktree())
	env.AssertExpectations(t)
}

func TestGitMainWorktreeFromWindowsGitInWSL(t *testing.T) {
	const (
		windowsMain     = "D:/repo/main"
		windowsLinked   = "D:/repo/linked"
		linuxMain       = "/mnt/d/repo/main"
		linuxLinked     = "/mnt/d/repo/linked"
		linuxCommonDir  = linuxMain + "/.git"
		linuxAdminDir   = linuxCommonDir + "/worktrees/linked"
		windowsAdminDir = windowsMain + "/.git/worktrees/linked"
	)

	key := fmt.Sprintf("%s@%s", mainWorktreeCacheKey, linuxCommonDir)
	cache.Session.Delete(key)
	t.Cleanup(func() {
		cache.Session.Delete(key)
	})

	env := new(mock.Environment)
	gitFile := &runtime.FileInfo{
		Path:         linuxLinked + "/.git",
		ParentFolder: linuxLinked,
	}
	env.On("GOOS").Return("")
	env.On("FileContent", gitFile.Path).Return("gitdir: " + windowsAdminDir).Once()
	env.On("ConvertToLinuxPath").Return(linuxAdminDir).Once()
	env.On("FileContent", filepath.Join(linuxAdminDir, "gitdir")).Return(windowsLinked + "/.git").Once()
	env.On("ConvertToLinuxPath").Return(linuxLinked).Once()
	env.On("ConvertToWindowsPath", linuxLinked).Return(windowsLinked).Once()
	env.On("RunCommand", "git.exe", []string{
		"-C", windowsLinked,
		"--no-optional-locks",
		"-c", "core.quotepath=false",
		"-c", "color.status=false",
		"worktree", "list", "--porcelain", "-z",
	}).Return("worktree "+windowsMain+"\x00HEAD 1234567890abcdef\x00branch refs/heads/main\x00\x00", nil).Once()
	env.On("ConvertToLinuxPath").Return(linuxMain).Once()

	g := &Git{
		command:         "git.exe",
		IsWslSharedPath: true,
	}
	g.Init(options.Map{}, env)

	require.True(t, g.isRepo(gitFile))
	assert.Equal(t, windowsLinked, g.repoRootDir)
	assert.Equal(t, linuxCommonDir, g.commonGitDir())
	assert.Equal(t, linuxMain, g.MainWorktree())
	env.AssertExpectations(t)
}

func TestGitMainWorktreeIsLazy(t *testing.T) {
	env := new(mock.Environment)
	g := &Git{
		Working:     &GitStatus{},
		Staging:     &GitStatus{},
		command:     GITCOMMAND,
		repoRootDir: "/repo/linked",
		scmDir:      "/repo/.git",
		IsWorkTree:  true,
	}
	g.Init(options.Map{}, env)

	got := renderTemplateNoTrimSpace(env, g.Template(), g)

	assert.NotEmpty(t, got)
	env.AssertNotCalled(t, "RunCommand", testify_.Anything, testify_.Anything)
}

func TestDisableWithJJEnabled(t *testing.T) {
	env := new(mock.Environment)
	env.On("InWSLSharedDrive").Return(false)
	env.On("GOOS").Return("")
	env.On("IsWsl").Return(false)
	// Mock .jj directory exists
	env.On("HasParentFilePath", ".jj", false).Return(&runtime.FileInfo{Path: "/dir/.jj", IsDir: true}, nil)

	g := &Git{}
	props := options.Map{
		DisableWithJJ: true,
	}
	g.Init(props, env)

	assert.False(t, g.Enabled())
}

func TestDisableWithJJDisabled(t *testing.T) {
	fileInfo := &runtime.FileInfo{
		Path:         "/dir/.git",
		ParentFolder: "/dir",
		IsDir:        true,
	}
	env := new(mock.Environment)
	env.On("InWSLSharedDrive").Return(false)
	env.On("HasCommand", "git").Return(true)
	env.On("GOOS").Return("")
	env.On("FileContent", "/dir/.git/HEAD").Return("")
	env.MockGitCommand("/dir", "1234567890abcdef1234567890abcdef12345678", "rev-parse", "HEAD")
	env.MockGitCommand("/dir", "", "describe", "--tags", "--exact-match") // Use repo root, not .git dir
	env.On("IsWsl").Return(false)
	// Mock .jj directory exists
	env.On("HasParentFilePath", ".jj", false).Return(&runtime.FileInfo{Path: "/dir/.jj", IsDir: true}, nil)
	env.On("HasParentFilePath", ".git", true).Return(fileInfo, nil)
	env.On("PathSeparator").Return("/")
	env.On("Home").Return(poshHome)
	env.On("Getenv", poshGitEnv).Return("")
	env.On("DirMatchesOneOf", testify_.Anything, testify_.Anything).Return(false)

	g := &Git{}
	props := options.Map{
		DisableWithJJ: false, // Property is disabled
	}
	g.Init(props, env)

	assert.True(t, g.Enabled()) // Should still be enabled since disable_with_jj is false
}

func TestDisableWithJJNoJJDirectory(t *testing.T) {
	fileInfo := &runtime.FileInfo{
		Path:         "/dir/.git",
		ParentFolder: "/dir",
		IsDir:        true,
	}
	env := new(mock.Environment)
	env.On("InWSLSharedDrive").Return(false)
	env.On("HasCommand", "git").Return(true)
	env.On("GOOS").Return("")
	env.On("FileContent", "/dir/.git/HEAD").Return("")
	env.MockGitCommand("/dir", "1234567890abcdef1234567890abcdef12345678", "rev-parse", "HEAD")
	env.MockGitCommand("/dir", "", "describe", "--tags", "--exact-match") // Use repo root, not .git dir
	env.On("IsWsl").Return(false)
	// Mock .jj directory does not exist
	env.On("HasParentFilePath", ".jj", false).Return((*runtime.FileInfo)(nil), errors.New("no .jj found"))
	env.On("HasParentFilePath", ".git", true).Return(fileInfo, nil)
	env.On("PathSeparator").Return("/")
	env.On("Home").Return(poshHome)
	env.On("Getenv", poshGitEnv).Return("")
	env.On("DirMatchesOneOf", testify_.Anything, testify_.Anything).Return(false)

	g := &Git{}
	props := options.Map{
		DisableWithJJ: true, // Property is enabled but no .jj directory
	}
	g.Init(props, env)

	assert.True(t, g.Enabled()) // Should be enabled since .jj directory doesn't exist
}

func TestPushStatusAheadAndBehind(t *testing.T) {
	cases := []struct {
		Case               string
		PushAheadCount     string
		PushBehindCount    string
		Config             string
		ExpectedPushAhead  int
		ExpectedPushBehind int
	}{
		{
			Case:               "ahead and behind",
			PushAheadCount:     "3",
			PushBehindCount:    "5",
			ExpectedPushAhead:  3,
			ExpectedPushBehind: 5,
		},
		{
			Case:               "only ahead",
			PushAheadCount:     "2",
			PushBehindCount:    "0",
			ExpectedPushAhead:  2,
			ExpectedPushBehind: 0,
		},
		{
			Case:               "only behind",
			PushAheadCount:     "0",
			PushBehindCount:    "7",
			ExpectedPushAhead:  0,
			ExpectedPushBehind: 7,
		},
		{
			Case:               "up to date",
			PushAheadCount:     "0",
			PushBehindCount:    "0",
			ExpectedPushAhead:  0,
			ExpectedPushBehind: 0,
		},
		{
			Case:               "remote from config",
			PushAheadCount:     "2",
			PushBehindCount:    "0",
			ExpectedPushAhead:  2,
			ExpectedPushBehind: 0,
			Config: `
			[branch "main"]
				remote = origin
				merge = refs/heads/main
			`,
		},
	}

	for _, tc := range cases {
		env := new(mock.Environment)
		env.On("RunCommand", "git", []string{"-C", "/dir", "--no-optional-locks", "-c", "core.quotepath=false",
			"-c", "color.status=false", "rev-parse", "--abbrev-ref", "@{push}"}).Return("origin/main", nil)
		env.On("RunCommand", "git", []string{"-C", "/dir", "--no-optional-locks", "-c", "core.quotepath=false",
			"-c", "color.status=false", "config", "--get", "remote.pushDefault"}).Return("", nil)
		env.On("RunCommand", "git", []string{"-C", "/dir", "--no-optional-locks", "-c", "core.quotepath=false",
			"-c", "color.status=false", "rev-list", "--count", "origin/main..HEAD"}).Return(tc.PushAheadCount, nil)
		env.On("RunCommand", "git", []string{"-C", "/dir", "--no-optional-locks", "-c", "core.quotepath=false",
			"-c", "color.status=false", "rev-list", "--count", "HEAD..origin/main"}).Return(tc.PushBehindCount, nil)
		env.On("FileContent", "/dir/.git/config").Return("")

		g := &Git{
			command:     "git",
			repoRootDir: "/dir",
			scmDir:      "/dir/.git",
			Upstream:    "origin/main",
			Ref:         "main",
		}

		g.Init(options.Map{}, env)
		// push status is derived: the config references .PushAhead
		g.SetReferencedFields(template.RefSet{Fields: []string{"PushAhead"}, Analyzable: true})

		g.commonCfgOnce = sync.Once{}
		g.commonCfgOnce.Do(func() {
			if len(tc.Config) > 0 {
				g.commonCfg, g.commonCfgErr = ini.Load(tc.Config)
				return
			}

			g.commonCfgErr = errors.New("no config")
		})

		g.setPushStatus()

		assert.Equal(t, tc.ExpectedPushAhead, g.PushAhead, tc.Case)
		assert.Equal(t, tc.ExpectedPushBehind, g.PushBehind, tc.Case)
	}
}

// TestSetStatusNative asserts the native engine and the git command agree on the status of a
// real checkout, whichever spelling of its root the git command needs.
func TestSetStatusNative(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found on PATH")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	base, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	base = filepath.ToSlash(base)
	repo := base + "/repo"
	linked := base + "/linked"
	super := base + "/super"
	submodule := super + "/module"

	runRealGit(t, base, "init", "-q", "-b", "main", repo)
	runRealGit(t, repo, "config", "user.email", "test@example.com")
	runRealGit(t, repo, "config", "user.name", "Test")
	runRealGit(t, repo, "config", "core.autocrlf", "false")
	require.NoError(t, os.WriteFile(filepath.Join(repo, "a.txt"), []byte("a\n"), 0o644))
	runRealGit(t, repo, "add", ".")
	runRealGit(t, repo, "commit", "-q", "-m", "init")
	runRealGit(t, repo, "worktree", "add", "-q", linked)
	runRealGit(t, base, "init", "-q", "-b", "main", super)
	runRealGit(t, super, "-c", "protocol.file.allow=always", "submodule", "--quiet", "add", repo, "module")

	for _, root := range []string{repo, linked, submodule} {
		require.NoError(t, os.WriteFile(filepath.Join(root, "a.txt"), []byte("changed\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(root, "untracked.txt"), []byte("u\n"), 0o644))
		require.NoError(t, os.WriteFile(filepath.Join(root, "staged-add.txt"), []byte("new\n"), 0o644))
		runRealGit(t, root, "add", "staged-add.txt")
	}

	linkedGitDir := realGitPath(t, linked, "--git-dir")
	linkedFiles := []string{linked + "/.git", filepath.Join(linkedGitDir, "gitdir")}
	moduleGitDir := filepath.ToSlash(realGitPath(t, submodule, "--git-dir"))

	cases := []struct {
		Case string
		Root string
		// GitRoot is the root the git command has to be pointed at.
		GitRoot string
		Command string
		// WindowsPath is the answer to the one Windows conversion discovery makes.
		WindowsPath string
		// LinuxPaths are the answers to the Linux conversions discovery makes, in order.
		LinuxPaths      []string
		Files           []string
		IsWslSharedPath bool
	}{
		{Case: "repository", Root: repo, GitRoot: repo, Command: GITCOMMAND},
		{Case: "linked worktree", Root: linked, GitRoot: linked + "/", Command: GITCOMMAND, Files: linkedFiles},
		{
			Case:    "submodule",
			Root:    submodule,
			GitRoot: moduleGitDir,
			Command: GITCOMMAND,
			Files:   []string{submodule + "/.git", moduleGitDir + "/config"},
		},
		{
			Case:            "repository on a WSL shared drive",
			Root:            repo,
			GitRoot:         "C:/repo",
			Command:         "git.exe",
			WindowsPath:     "C:/repo/.git",
			IsWslSharedPath: true,
		},
		{
			Case:            "linked worktree on a WSL shared drive",
			Root:            linked,
			GitRoot:         "C:/linked/",
			Command:         "git.exe",
			WindowsPath:     "C:/linked/",
			LinuxPaths:      []string{linkedGitDir, linked},
			Files:           linkedFiles,
			IsWslSharedPath: true,
		},
		{
			Case:            "repository on a WSL shared drive with the native fallback",
			Root:            repo,
			GitRoot:         repo,
			Command:         GITCOMMAND,
			IsWslSharedPath: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			gitInfo, err := os.Stat(tc.Root + "/.git")
			require.NoError(t, err)

			fileInfo := &runtime.FileInfo{
				ParentFolder: tc.Root,
				Path:         tc.Root + "/.git",
				IsDir:        gitInfo.IsDir(),
			}

			// Path conversions spawn wslpath, so each one is mocked exactly as often as
			// discovery needs it: an extra call panics.
			discover := func(native bool) (*Git, *mock.Environment) {
				env := new(mock.Environment)
				env.On("GOOS").Return("")
				env.On("InWSLSharedDrive").Return(tc.IsWslSharedPath)
				env.On("HasCommand", tc.Command).Return(true)
				env.On("HasCommand", testify_.Anything).Return(false)
				env.On("HasParentFilePath", ".git", true).Return(fileInfo, nil)

				for _, file := range tc.Files {
					content, err := os.ReadFile(file)
					require.NoError(t, err)
					env.On("FileContent", file).Return(string(content))
				}

				for _, linuxPath := range tc.LinuxPaths {
					env.On("ConvertToLinuxPath").Return(linuxPath).Once()
				}

				if tc.WindowsPath != "" {
					env.On("ConvertToWindowsPath", testify_.Anything).Return(tc.WindowsPath).Once()
				}

				g := &Git{}
				g.Init(options.Map{NativeStatus: native, NativeFallback: true}, env)
				g.SetReferencedFields(template.RefSet{Fields: []string{workingField}, Analyzable: true})
				require.True(t, g.shouldDisplay())

				return g, env
			}

			porcelain := runRealGit(t, tc.Root, "status", "-unormal", "--branch", "--porcelain=2")

			gExec, env := discover(false)
			env.On("RunCommand", tc.Command, []string{
				"-C", tc.GitRoot,
				"--no-optional-locks",
				"-c", "core.quotepath=false",
				"-c", "color.status=false",
				"status", "-unormal", "--branch", "--porcelain=2",
			}).Return(porcelain, nil)
			gExec.setStatus()

			// RunCommand is not mocked here, so falling back to the git command panics.
			gNative, _ := discover(true)
			gNative.setStatus()

			// a broken fixture can't pass by both sides being all-zero
			require.True(t, gExec.Working.Modified > 0 && gExec.Working.Untracked > 0 && gExec.Staging.Added > 0)

			assert.Equal(t, gExec.Working, gNative.Working)
			assert.Equal(t, gExec.Staging, gNative.Staging)
			assert.Equal(t, gExec.Hash, gNative.Hash)
			assert.Equal(t, gExec.ShortHash, gNative.ShortHash)
			assert.Equal(t, gExec.Ref, gNative.Ref)
			assert.Equal(t, gExec.Upstream, gNative.Upstream)
			assert.Equal(t, gExec.Ahead, gNative.Ahead)
			assert.Equal(t, gExec.Behind, gNative.Behind)
			assert.Equal(t, gExec.UpstreamGone, gNative.UpstreamGone)
		})
	}
}

func realGit(dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func runRealGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := realGit(dir, args...)
	require.NoErrorf(t, err, "git %s failed: %s", strings.Join(args, " "), out)
	return out
}

func realGitPath(t *testing.T, dir, arg string) string {
	t.Helper()
	out := runRealGit(t, dir, "rev-parse", "--path-format=absolute", arg)
	return filepath.FromSlash(strings.TrimSpace(out))
}

// TestCommitNative builds a real repo whose HEAD commit carries a local
// branch, two tags (lightweight and annotated), and a remote-tracking
// branch, then asserts Commit()'s native path (gitstatus.LoadCommit) reports
// the exact same fields as the existing exec+`git log --decorate=full` path
// for that repo.
func TestCommitNative(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found on PATH")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	remote := t.TempDir()
	runRealGit(t, remote, "init", "-q", "--bare", "-b", "main")

	dir := t.TempDir()
	runRealGit(t, dir, "init", "-q", "-b", "main", ".")
	runRealGit(t, dir, "config", "user.email", "test@example.com")
	runRealGit(t, dir, "config", "user.name", "Test")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644))
	runRealGit(t, dir, "add", ".")
	runRealGit(t, dir, "commit", "-q", "-m", "feat: a commit with decoration")
	runRealGit(t, dir, "tag", "v1.0")
	runRealGit(t, dir, "tag", "-a", "v1.1", "-m", "annotated")
	runRealGit(t, dir, "remote", "add", "origin", remote)
	runRealGit(t, dir, "push", "-q", "-u", "origin", "main")

	worktreeGitDir := realGitPath(t, dir, "--git-dir")
	commonGitDir := realGitPath(t, dir, "--git-common-dir")
	repoRoot := realGitPath(t, dir, "--show-toplevel")
	hash := strings.TrimSpace(runRealGit(t, dir, "rev-parse", "HEAD"))

	pretty := "format:an:%an%nae:%ae%ncn:%cn%nce:%ce%nat:%at%nsu:%s%nha:%H%nrf:%D"
	commitBody := runRealGit(t, dir, "log", "-1", "--pretty="+pretty, "--decorate=full")

	env := new(mock.Environment)
	env.MockGitCommand(repoRoot, commitBody, "log", "-1", "--pretty="+pretty, "--decorate=full")

	gExec := &Git{command: GITCOMMAND, repoRootDir: repoRoot, Hash: hash}
	gExec.Init(options.Map{}, env)
	wantCommit := gExec.Commit()

	gNative := &Git{
		mainSCMDir:  worktreeGitDir,
		scmDir:      commonGitDir,
		repoRootDir: repoRoot,
		Hash:        hash,
	}
	gNative.Init(options.Map{NativeStatus: true}, new(mock.Environment))
	gotCommit := gNative.Commit()

	// sanity: make sure this scenario actually exercises decoration before
	// comparing, so a broken fixture (or a silent fallback) can't pass by
	// both sides being all-empty.
	require.NotEmpty(t, gotCommit.Refs.Tags)
	require.NotEmpty(t, gotCommit.Refs.Heads)
	require.NotEmpty(t, gotCommit.Refs.Remotes)

	assert.Equal(t, wantCommit.Author, gotCommit.Author)
	assert.Equal(t, wantCommit.Committer, gotCommit.Committer)
	assert.Equal(t, wantCommit.Subject, gotCommit.Subject)
	assert.Equal(t, wantCommit.Timestamp, gotCommit.Timestamp)
	assert.Equal(t, wantCommit.Sha, gotCommit.Sha)
	assert.ElementsMatch(t, wantCommit.Refs.Tags, gotCommit.Refs.Tags)
	assert.ElementsMatch(t, wantCommit.Refs.Heads, gotCommit.Refs.Heads)
	assert.ElementsMatch(t, wantCommit.Refs.Remotes, gotCommit.Refs.Remotes)
}

// TestSetUserNative asserts setUser() reads user.name/user.email from the
// repo-local config natively, without ever spawning git: the bare
// mock.Environment has no RunCommand expectations configured, so any
// accidental exec fallback fails the test outright.
func TestSetUserNative(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found on PATH")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	dir := t.TempDir()
	runRealGit(t, dir, "init", "-q", "-b", "main", ".")
	runRealGit(t, dir, "config", "user.email", "local@example.com")
	runRealGit(t, dir, "config", "user.name", "Local User")

	gitDir := realGitPath(t, dir, "--git-dir")
	configData, err := os.ReadFile(filepath.Join(gitDir, "config"))
	require.NoError(t, err)

	// A bare mock.Environment would panic on the FileContent() call
	// commonConfig() reads through the mocked env. Stubbing only FileContent, with
	// no RunCommand expectation at all, proves setUser reads the local
	// config without ever spawning git.
	env := new(mock.Environment)
	env.On("FileContent", testify_.Anything).Return(string(configData))

	g := &Git{mainSCMDir: gitDir, scmDir: gitDir}
	g.Init(options.Map{}, env)
	g.User = &User{}

	g.setUser()

	assert.Equal(t, "Local User", g.User.Name)
	assert.Equal(t, "local@example.com", g.User.Email)
}

// TestSetPushStatusNativeReal builds a real repo pushed to a bare remote,
// then diverges the local branch ahead of it, and asserts
// setPushStatusNative computes the same PushAhead/PushBehind counts as the
// existing `git rev-list --count` exec path for that exact repo.
func TestSetPushStatusNativeReal(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found on PATH")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	remote := t.TempDir()
	runRealGit(t, remote, "init", "-q", "--bare", "-b", "main")

	dir := t.TempDir()
	runRealGit(t, dir, "init", "-q", "-b", "main", ".")
	runRealGit(t, dir, "config", "user.email", "test@example.com")
	runRealGit(t, dir, "config", "user.name", "Test")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644))
	runRealGit(t, dir, "add", ".")
	runRealGit(t, dir, "commit", "-q", "-m", "base")
	runRealGit(t, dir, "remote", "add", "origin", remote)
	runRealGit(t, dir, "push", "-q", "-u", "origin", "main")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "b.txt"), []byte("b\n"), 0o644))
	runRealGit(t, dir, "add", ".")
	runRealGit(t, dir, "commit", "-q", "-m", "local only")

	commonGitDir := realGitPath(t, dir, "--git-common-dir")
	hash := strings.TrimSpace(runRealGit(t, dir, "rev-parse", "HEAD"))
	wantAhead := strings.TrimSpace(runRealGit(t, dir, "rev-list", "--count", "origin/main..HEAD"))
	wantBehind := strings.TrimSpace(runRealGit(t, dir, "rev-list", "--count", "HEAD..origin/main"))

	g := &Git{scmDir: commonGitDir, Hash: hash}
	g.Init(options.Map{}, new(mock.Environment))

	ok := g.setPushStatusNative("origin/main")

	require.True(t, ok)
	assert.Equal(t, wantAhead, strconv.Itoa(g.PushAhead))
	assert.Equal(t, wantBehind, strconv.Itoa(g.PushBehind))
}

// TestResolveDetachedHEADNative checks out a tag (a detached HEAD) in a real
// repo and asserts the native resolveDetachedHash/resolveExactTag path
// reports the same hash and tag name as the existing exec path for that
// exact repo state.
func TestResolveDetachedHEADNative(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not found on PATH")
	}

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	dir := t.TempDir()
	runRealGit(t, dir, "init", "-q", "-b", "main", ".")
	runRealGit(t, dir, "config", "user.email", "test@example.com")
	runRealGit(t, dir, "config", "user.name", "Test")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644))
	runRealGit(t, dir, "add", ".")
	runRealGit(t, dir, "commit", "-q", "-m", "base")
	runRealGit(t, dir, "tag", "v1.0")
	runRealGit(t, dir, "checkout", "-q", "v1.0")

	worktreeGitDir := realGitPath(t, dir, "--git-dir")
	commonGitDir := realGitPath(t, dir, "--git-common-dir")
	hash := strings.TrimSpace(runRealGit(t, dir, "rev-parse", "HEAD"))

	env := new(mock.Environment)
	env.MockGitCommand(worktreeGitDir, hash, "rev-parse", "HEAD")
	env.MockGitCommand(worktreeGitDir, "v1.0", "describe", "--tags", "--exact-match")

	gExec := &Git{command: GITCOMMAND, repoRootDir: worktreeGitDir}
	gExec.Init(options.Map{}, env)
	gExec.resolveDetachedHEAD()

	gNative := &Git{mainSCMDir: worktreeGitDir, scmDir: commonGitDir}
	gNative.Init(options.Map{NativeStatus: true}, new(mock.Environment))
	gNative.resolveDetachedHEAD()

	assert.Equal(t, hash, gNative.Hash)
	assert.Equal(t, gExec.Ref, gNative.Ref)
	assert.Equal(t, gExec.HEAD, gNative.HEAD)
}

func TestGitFetchUnits(t *testing.T) {
	cases := []struct {
		Case       string
		Referenced []string
		Sources    []string
		Fields     []string
		Analyzable bool
		Expected   bool
	}{
		{
			Case:       "referenced status field fetches",
			Fields:     gitStatusFields,
			Referenced: []string{"Working"},
			Analyzable: true,
			Expected:   true,
		},
		{
			Case:       "push field switches status on",
			Fields:     gitStatusFields,
			Referenced: []string{"PushAhead"},
			Analyzable: true,
			Expected:   true,
		},
		{
			Case:       "unreferenced unit skips",
			Fields:     gitStatusFields,
			Referenced: []string{"HEAD", "UpstreamIcon"},
			Analyzable: true,
			Expected:   false,
		},
		{
			Case:       "upstream icon derived",
			Fields:     gitUpstreamIconFields,
			Referenced: []string{"UpstreamIcon"},
			Analyzable: true,
			Expected:   true,
		},
		{
			Case:       "user derived",
			Fields:     gitUserFields,
			Referenced: []string{"User"},
			Analyzable: true,
			Expected:   true,
		},
		{
			Case:       "bare info derived",
			Fields:     gitBareFields,
			Referenced: []string{"IsBare"},
			Analyzable: true,
			Expected:   true,
		},
		{
			Case:       "push status derived",
			Fields:     gitPushStatusFields,
			Referenced: []string{"PushBehind"},
			Analyzable: true,
			Expected:   true,
		},
		{
			Case:       "empty analyzable set skips",
			Fields:     gitUpstreamIconFields,
			Referenced: []string{},
			Analyzable: true,
			Expected:   false,
		},
		{
			// laundering shapes still name the field, so the substring
			// heuristic keeps the probe alive
			Case:     "unanalyzable heuristic catches a laundered reference",
			Fields:   gitStatusFields,
			Sources:  []string{"{{ $g := .Segments.Git }}{{ $g.Working.String }}"},
			Expected: true,
		},
		{
			Case:     "unanalyzable heuristic skips units never mentioned",
			Fields:   gitStatusFields,
			Sources:  []string{"{{ trunc 25 .Branch }}", "{{ .HEAD }}"},
			Expected: false,
		},
		{
			// PushAhead must not satisfy an Ahead lookup: identifier-bounded
			Case:     "heuristic matches whole identifiers only",
			Fields:   []string{"Ahead"},
			Sources:  []string{"{{ .PushAhead }}"},
			Expected: false,
		},
		{
			// the documented limit: a whole-dot print names no fields
			Case:     "truly opaque source fetches nothing",
			Fields:   gitStatusFields,
			Sources:  []string{"{{ . }}"},
			Expected: false,
		},
		{
			// exact cross-segment references stay authoritative even when
			// the segment's own sources are unanalyzable
			Case:       "unanalyzable still honors exact references",
			Fields:     gitUserFields,
			Referenced: []string{"User"},
			Sources:    []string{"{{ trunc 25 .Branch }}"},
			Expected:   true,
		},
	}

	for _, tc := range cases {
		g := &Git{}
		g.Init(options.Map{}, new(mock.Environment))
		g.SetReferencedFields(template.RefSet{Fields: tc.Referenced, Sources: tc.Sources, Analyzable: tc.Analyzable})

		assert.Equal(t, tc.Expected, g.fetchUnit(tc.Fields...), tc.Case)
	}
}
