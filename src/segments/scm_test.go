package segments

import (
	"path/filepath"
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"
	"github.com/jandedobbeleer/oh-my-posh/src/segments/options"
	"github.com/jandedobbeleer/oh-my-posh/src/shell"
	"github.com/jandedobbeleer/oh-my-posh/src/template"

	"github.com/stretchr/testify/assert"
	testify_ "github.com/stretchr/testify/mock"
)

func TestScmStatusChanged(t *testing.T) {
	cases := []struct {
		Case     string
		Status   ScmStatus
		Expected bool
	}{
		{
			Case:     "No changes",
			Expected: false,
			Status:   ScmStatus{},
		},
		{
			Case:     "Added",
			Expected: true,
			Status: ScmStatus{
				Added: 1,
			},
		},
		{
			Case:     "Moved",
			Expected: true,
			Status: ScmStatus{
				Moved: 1,
			},
		},
		{
			Case:     "Modified",
			Expected: true,
			Status: ScmStatus{
				Modified: 1,
			},
		},
		{
			Case:     "Deleted",
			Expected: true,
			Status: ScmStatus{
				Deleted: 1,
			},
		},
		{
			Case:     "Unmerged",
			Expected: true,
			Status: ScmStatus{
				Unmerged: 1,
			},
		},
	}

	for _, tc := range cases {
		assert.Equal(t, tc.Expected, tc.Status.Changed(), tc.Case)
	}
}

func TestScmStatusString(t *testing.T) {
	cases := []struct {
		Case     string
		Expected string
		Status   ScmStatus
	}{
		{
			Case:     "Unmerged",
			Expected: "x1",
			Status: ScmStatus{
				Unmerged: 1,
			},
		},
		{
			Case:     "Unmerged and Modified",
			Expected: "~3 x1",
			Status: ScmStatus{
				Unmerged: 1,
				Modified: 3,
			},
		},
		{
			Case:   "Empty",
			Status: ScmStatus{},
		},
		{
			Case:     "Format override",
			Expected: "Added: 1",
			Status: ScmStatus{
				Added: 1,
				Formats: map[string]string{
					"Added": "Added: %d",
				},
			},
		},
	}

	for _, tc := range cases {
		assert.Equal(t, tc.Expected, tc.Status.String().String(), tc.Case)
	}
}

func TestHasCommand(t *testing.T) {
	cases := []struct {
		Case            string
		ExpectedCommand string
		Command         string
		GOOS            string
		IsWslSharedPath bool
		NativeFallback  bool
	}{
		{Case: "On Windows", ExpectedCommand: "git.exe", GOOS: runtime.WINDOWS},
		{Case: "Cache", ExpectedCommand: "git.exe", Command: "git.exe"},
		{Case: "Non Windows", ExpectedCommand: "git"},
		{Case: "Iside WSL2, non shared", ExpectedCommand: "git"},
		{Case: "Iside WSL2, shared", ExpectedCommand: "git.exe", IsWslSharedPath: true},
		{Case: "Iside WSL2, shared fallback", ExpectedCommand: "git", IsWslSharedPath: true, NativeFallback: true},
	}

	for _, tc := range cases {
		env := new(mock.Environment)
		env.On("GOOS").Return(tc.GOOS)
		env.On("InWSLSharedDrive").Return(tc.IsWslSharedPath)
		env.On("HasCommand", "git").Return(true)
		env.On("HasCommand", "git.exe").Return(!tc.NativeFallback)

		props := options.Map{
			NativeFallback: tc.NativeFallback,
		}

		s := &Scm{
			command: tc.Command,
		}
		s.Init(props, env)

		_ = s.hasCommand(GITCOMMAND)
		assert.Equal(t, tc.ExpectedCommand, s.command, tc.Case)
	}
}

func TestRelativeDir(t *testing.T) {
	git := func(env *mock.Environment) (func() string, bool) {
		g := &Git{}
		g.Init(options.Map{}, env)
		return g.RelativeDir, g.shouldDisplay()
	}
	mercurial := func(env *mock.Environment) (func() string, bool) {
		hg := &Mercurial{}
		hg.Init(options.Map{}, env)
		return hg.RelativeDir, hg.shouldDisplay()
	}
	sapling := func(env *mock.Environment) (func() string, bool) {
		sl := &Sapling{}
		sl.Init(options.Map{}, env)
		return sl.RelativeDir, sl.shouldDisplay()
	}
	svn := func(env *mock.Environment) (func() string, bool) {
		s := &Svn{}
		s.Init(options.Map{}, env)
		return s.RelativeDir, s.shouldDisplay()
	}
	jujutsu := func(env *mock.Environment) (func() string, bool) {
		jj := &Jujutsu{}
		jj.Init(options.Map{}, env)
		return jj.RelativeDir, jj.shouldDisplay(true)
	}

	const (
		root    = "/mnt/c/repo"
		winRoot = "C:/repo"
	)

	submodule := map[string]string{
		root + "/.git": "gitdir: ../.git/modules/repo",
		resolveGitPath(root, "../.git/modules/repo") + "/config": "[core]\n\tworktree = ../../../repo",
	}
	linkedWorktree := map[string]string{
		root + "/.git": "gitdir: /mnt/c/main/.git/worktrees/repo",
		filepath.Join("/mnt/c/main/.git/worktrees/repo", "gitdir"): root + "/.git",
	}
	notARepo := map[string]string{
		root + "/.git": "not a pointer",
	}

	cases := []struct {
		Discover func(env *mock.Environment) (func() string, bool)
		// Files holds what git reads when the marker is a file instead of a directory.
		Files           map[string]string
		Case            string
		Marker          string
		Pwd             string
		Expected        string
		IsWslSharedPath bool
		NotDisplayed    bool
	}{
		{Case: "git root", Discover: git, Marker: ".git", Pwd: root},
		{Case: "git subfolder", Discover: git, Marker: ".git", Pwd: root + "/sub", Expected: "sub"},
		{Case: "git submodule root", Discover: git, Marker: ".git", Files: submodule, Pwd: root},
		{Case: "git submodule subfolder", Discover: git, Marker: ".git", Files: submodule, Pwd: root + "/sub", Expected: "sub"},
		{Case: "git linked worktree root", Discover: git, Marker: ".git", Files: linkedWorktree, Pwd: root},
		{Case: "git linked worktree subfolder", Discover: git, Marker: ".git", Files: linkedWorktree, Pwd: root + "/sub", Expected: "sub"},
		{Case: "git file that is no repository", Discover: git, Marker: ".git", Files: notARepo, Pwd: root + "/sub", NotDisplayed: true},
		{Case: "git root on a WSL shared drive", Discover: git, Marker: ".git", Pwd: root, IsWslSharedPath: true},
		{Case: "git subfolder on a WSL shared drive", Discover: git, Marker: ".git", Pwd: root + "/sub", Expected: "sub", IsWslSharedPath: true},
		{Case: "mercurial subfolder", Discover: mercurial, Marker: ".hg", Pwd: root + "/sub", Expected: "sub"},
		{Case: "mercurial subfolder on a WSL shared drive", Discover: mercurial, Marker: ".hg", Pwd: root + "/sub", Expected: "sub", IsWslSharedPath: true},
		{Case: "sapling subfolder", Discover: sapling, Marker: ".sl", Pwd: root + "/sub", Expected: "sub"},
		{Case: "sapling subfolder on a WSL shared drive", Discover: sapling, Marker: ".sl", Pwd: root + "/sub", Expected: "sub", IsWslSharedPath: true},
		{Case: "svn subfolder", Discover: svn, Marker: ".svn", Pwd: root + "/sub", Expected: "sub"},
		{Case: "svn subfolder on a WSL shared drive", Discover: svn, Marker: ".svn", Pwd: root + "/sub", Expected: "sub", IsWslSharedPath: true},
		{Case: "jujutsu subfolder", Discover: jujutsu, Marker: ".jj", Pwd: root + "/sub", Expected: "sub"},
		{Case: "jujutsu subfolder on a WSL shared drive", Discover: jujutsu, Marker: ".jj", Pwd: root + "/sub", Expected: "sub", IsWslSharedPath: true},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			env := new(mock.Environment)
			env.On("GOOS").Return("")
			env.On("Pwd").Return(tc.Pwd)
			env.On("InWSLSharedDrive").Return(tc.IsWslSharedPath)
			env.On("HasCommand", testify_.Anything).Return(true)
			env.On("HasParentFilePath", tc.Marker, testify_.Anything).Return(&runtime.FileInfo{
				ParentFolder: root,
				Path:         root + "/" + tc.Marker,
				IsDir:        tc.Files == nil,
			}, nil)

			for file, content := range tc.Files {
				env.On("FileContent", file).Return(content)
			}

			// Path conversions spawn wslpath, so a call beyond the ones discovery makes panics.
			env.On("ConvertToWindowsPath", testify_.Anything).Return(winRoot + "/" + tc.Marker).Once()
			env.On("ConvertToLinuxPath").Return(root).Once()

			relativeDir, displayed := tc.Discover(env)

			assert.Equal(t, !tc.NotDisplayed, displayed)
			assert.Equal(t, tc.Expected, relativeDir())
		})
	}
}

func TestFormatBranch(t *testing.T) {
	cases := []struct {
		MappedBranches map[string]string
		Case           string
		Expected       string
		Input          string
		BranchTemplate string
		Upstream       string
	}{
		{
			Case:     "No settings",
			Input:    "main",
			Expected: "main",
		},
		{
			Case:           "BranchMaxLength higher than branch name",
			Input:          "main",
			Expected:       "main",
			BranchTemplate: "{{ trunc 5 .Branch }}",
		},
		{
			Case:           "BranchMaxLength lower than branch name",
			Input:          "feature/test-this-branch",
			Expected:       "featu",
			BranchTemplate: "{{ trunc 5 .Branch }}",
		},
		{
			Case:           "BranchMaxLength lower than branch name, with truncate symbol",
			Input:          "feature/test-this-branch",
			Expected:       "feat…",
			BranchTemplate: "{{ truncE 5 .Branch }}",
		},
		{
			Case:           "BranchMaxLength lower than branch name, with truncate symbol and no FullBranchPath",
			Input:          "feature/test-this-branch",
			Expected:       "test…",
			BranchTemplate: "{{ truncE 5 (base .Branch) }}",
		},
		{
			Case:           "BranchMaxLength lower to branch name, with truncate symbol",
			Input:          "feat",
			Expected:       "feat",
			BranchTemplate: "{{ trunc 5 .Branch }}",
		},
		{
			Case:     "Branch mapping, no BranchMaxLength",
			Input:    "feat/my-new-feature",
			Expected: "🚀 my-new-feature",
			MappedBranches: map[string]string{
				"feat/*": "🚀 ",
				"bug/*":  "🐛 ",
			},
		},
		{
			Case:           "Branch mapping, with BranchMaxLength",
			Input:          "feat/my-new-feature",
			Expected:       "🚀 my-",
			BranchTemplate: "{{ trunc 5 .Branch }}",
			MappedBranches: map[string]string{
				"feat/*": "🚀 ",
				"bug/*":  "🐛 ",
			},
		},
		{
			Case:           "Branch with upstream",
			Input:          "feat/my-new-feature",
			Expected:       "feat/my-new-feature@origin",
			Upstream:       "origin",
			BranchTemplate: "{{ .Branch }}{{ if .Upstream }}@{{ .Upstream }}{{ end }}",
		},
		{
			// a branch name is repo-controlled: its chevrons must be escaped so
			// the writer cannot parse them as anchors (the writer renders
			// <<>red<>> as literal <red>)
			Case:     "Branch name with anchor-shaped text is escaped",
			Input:    "<red>pwned-branch",
			Expected: "<<>red<>>pwned-branch",
		},
		{
			Case:     "Branch name with hyperlink markup is escaped",
			Input:    "<LINK>https://attacker.example<TEXT>x",
			Expected: "<<>LINK<>>https://attacker.example<<>TEXT<>>x",
		},
		{
			// the mapped value is user configuration and keeps its anchors
			Case:     "Mapped branch value keeps markup",
			Input:    "feat/x",
			Expected: "<#ff0000>feat</> x",
			MappedBranches: map[string]string{
				"feat/*": "<#ff0000>feat</> ",
			},
		},
		{
			// data flows through branch_template escaped; config text keeps anchors
			Case:           "Branch template escapes data, keeps config anchors",
			Input:          "<red>x",
			Expected:       "<b><<>red<>>x</>",
			BranchTemplate: "<b>{{ .Branch }}</>",
		},
		{
			Case:           "Mapped branch keeps markup through the branch template",
			Input:          "feat/x",
			Expected:       "<#ff0000>feat</> x (mapped)",
			BranchTemplate: "{{ .Branch }} (mapped)",
			MappedBranches: map[string]string{
				"feat/*": "<#ff0000>feat</> ",
			},
		},
		{
			Case:           "Mapped branch survives string functions in the branch template",
			Input:          "feat/my-new-feature",
			Expected:       "<#FF0000>FEAT</> MY-NEW",
			BranchTemplate: "{{ .Branch | trimSuffix \"-feature\" | upper }}",
			MappedBranches: map[string]string{
				"feat/*": "<#ff0000>feat</> ",
			},
		},
	}

	for _, tc := range cases {
		props := options.Map{
			MappedBranches: tc.MappedBranches,
			BranchTemplate: tc.BranchTemplate,
		}

		s := &Scm{
			Upstream: tc.Upstream,
		}
		s.Init(props, nil)

		env := new(mock.Environment)
		env.On("Shell").Return(shell.BASH)
		template.Cache = new(cache.Template)
		template.Init(env, nil, nil)

		got := s.formatBranch(tc.Input)
		assert.Equal(t, tc.Expected, got.String(), tc.Case)
	}
}
