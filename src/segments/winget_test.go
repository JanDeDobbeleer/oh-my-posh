package segments

import (
	"strings"
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"
	"github.com/jandedobbeleer/oh-my-posh/src/segments/options"

	"github.com/stretchr/testify/assert"
)

func TestWinGet(t *testing.T) {
	cases := []struct {
		CommandError    error
		Case            string
		WinGetOutput    string
		GOOS            string
		ExpectedCount   int
		HasCommand      bool
		ExpectedEnabled bool
	}{
		{
			Case: "No updates available",
			WinGetOutput: `Name               Id                          Version   Available Source
-----------------------------------------------------------------------------------
No applicable updates found.`,
			GOOS:            runtime.WINDOWS,
			CommandError:    nil,
			ExpectedCount:   0,
			ExpectedEnabled: false,
			HasCommand:      true,
		},
		{
			Case:            "Multiple updates available",
			ExpectedEnabled: true,
			ExpectedCount:   3,
			GOOS:            runtime.WINDOWS,
			HasCommand:      true,
			WinGetOutput: `Name               Id                          Version   Available Source
-----------------------------------------------------------------------------------
Python 3.11        Python.Python.3.11          3.11.0    3.11.5    winget
Node.js            OpenJS.NodeJS               18.0.0    18.12.1   winget
Git                Git.Git                     2.39.0    2.40.0    winget
3 upgrades available.`,
		},
		{
			Case:            "Single update available",
			ExpectedEnabled: true,
			ExpectedCount:   1,
			GOOS:            runtime.WINDOWS,
			HasCommand:      true,
			WinGetOutput: `Name               Id                          Version   Available Source
-----------------------------------------------------------------------------------
Python 3.11        Python.Python.3.11          3.11.0    3.11.5    winget`,
		},
		{
			Case:            "Non-Windows OS",
			ExpectedEnabled: false,
			GOOS:            runtime.LINUX,
			HasCommand:      true,
		},
		{
			Case:            "WinGet command not found",
			ExpectedEnabled: false,
			GOOS:            runtime.WINDOWS,
			HasCommand:      false,
		},
		{
			Case:            "Command execution error",
			ExpectedEnabled: false,
			GOOS:            runtime.WINDOWS,
			HasCommand:      true,
			CommandError:    &runtime.CommandError{Err: "command failed"},
		},
		{
			Case:            "Updates with Unicode separator",
			ExpectedEnabled: true,
			ExpectedCount:   2,
			GOOS:            runtime.WINDOWS,
			HasCommand:      true,
			WinGetOutput: `Name               Id                          Version   Available Source
─────────────────────────────────────────────────────────────────────────────────
Docker Desktop     Docker.DockerDesktop        4.16.0    4.17.0    winget
Visual Studio Code Microsoft.VisualStudioCode  1.75.0    1.76.0    winget`,
		},
	}

	for _, tc := range cases {
		env := new(mock.Environment)
		env.On("GOOS").Return(tc.GOOS)
		env.On("HasCommand", "winget").Return(tc.HasCommand)

		if tc.CommandError != nil {
			env.On("RunCommand", "winget", []string{"upgrade"}).Return("", tc.CommandError)
		} else if tc.HasCommand && tc.GOOS == runtime.WINDOWS {
			env.On("RunCommand", "winget", []string{"upgrade"}).Return(tc.WinGetOutput, nil)
		}

		w := &WinGet{}
		w.Init(options.Map{}, env)

		enabled := w.Enabled()

		assert.Equal(t, tc.ExpectedEnabled, enabled, tc.Case)
		if enabled {
			assert.Equal(t, tc.ExpectedCount, w.UpdateCount, tc.Case)
			assert.Equal(t, tc.ExpectedCount, len(w.Updates), tc.Case)
		}
	}
}

func TestWinGetParseOutput(t *testing.T) {
	cases := []struct {
		Case          string
		Output        string
		ExpectedFirst WinGetPackage
		ExpectedCount int
	}{
		{
			Case: "Standard output",
			Output: `Name               Id                          Version   Available Source
-----------------------------------------------------------------------------------
Python 3.11        Python.Python.3.11          3.11.0    3.11.5    winget
Node.js            OpenJS.NodeJS               18.0.0    18.12.1   winget`,
			ExpectedCount: 2,
			ExpectedFirst: WinGetPackage{
				Name:      "Python 3.11",
				ID:        "Python.Python.3.11",
				Current:   "3.11.0",
				Available: "3.11.5",
			},
		},
		{
			Case: "Empty output",
			Output: `Name               Id                          Version   Available Source
-----------------------------------------------------------------------------------`,
			ExpectedCount: 0,
		},
		{
			Case: "Output with footer",
			Output: `Name               Id                          Version   Available Source
-----------------------------------------------------------------------------------
Python 3.11        Python.Python.3.11          3.11.0    3.11.5    winget
2 upgrades available.`,
			ExpectedCount: 1,
			ExpectedFirst: WinGetPackage{
				Name:      "Python 3.11",
				ID:        "Python.Python.3.11",
				Current:   "3.11.0",
				Available: "3.11.5",
			},
		},
		{
			Case: "Output with extra characters before header line",
			Output: `<THESE ARE SOME EXTRA CHARACTERS>Name               Id                          Version   Available Source
-----------------------------------------------------------------------------------
Python 3.11        Python.Python.3.11          3.11.0    3.11.5    winget
2 upgrades available.`,
			ExpectedCount: 1,
			ExpectedFirst: WinGetPackage{
				Name:      "Python 3.11",
				ID:        "Python.Python.3.11",
				Current:   "3.11.0",
				Available: "3.11.5",
			},
		},
		{
			Case: "Spanish headers (localization test)",
			Output: `Nombre            Id                          Vers      Dispo  Origen
-----------------------------------------------------------------------------------
Python 3.11        Python.Python.3.11          3.11.0    3.11.5    winget
Node.js            OpenJS.NodeJS               18.0.0    18.12.1   winget`,
			ExpectedCount: 2,
			ExpectedFirst: WinGetPackage{
				Name:      "Python 3.11",
				ID:        "Python.Python.3.11",
				Current:   "3.11.0",
				Available: "3.11.5",
			},
		},
		{
			Case: "Chinese headers (wide characters)",
			Output: `名称               ID                          版本      可用      源
-----------------------------------------------------------------------------------
Python 3.11        Python.Python.3.11          3.11.0    3.11.5    winget`,
			ExpectedCount: 1,
			ExpectedFirst: WinGetPackage{
				Name:      "Python 3.11",
				ID:        "Python.Python.3.11",
				Current:   "3.11.0",
				Available: "3.11.5",
			},
		},
		{
			Case: "No Source column",
			Output: `Name           Id            Version       Available
----------------------------------------------------
Zoom Workplace Zoom.Zoom.EXE 7.1.9 (48550) 7.2.1 (48556)
1 upgrades available.`,
			ExpectedCount: 1,
			ExpectedFirst: WinGetPackage{
				Name:      "Zoom Workplace",
				ID:        "Zoom.Zoom.EXE",
				Current:   "7.1.9 (48550)",
				Available: "7.2.1 (48556)",
			},
		},
		{
			Case: "Wide characters in package name",
			Output: `Name       Id                    Version      Available    Source
-----------------------------------------------------------------
剪映专业版 ByteDance.JianyingPro 10.9.0.14199 11.6.0.14552 winget
1 upgrades available.`,
			ExpectedCount: 1,
			ExpectedFirst: WinGetPackage{
				Name:      "剪映专业版",
				ID:        "ByteDance.JianyingPro",
				Current:   "10.9.0.14199",
				Available: "11.6.0.14552",
			},
		},
		{
			Case: "Fewer than 5 column headers (no panic)",
			Output: `Name Id Version
-----------------------------------------------------------------------------------
Python 3.11        Python.Python.3.11          3.11.0`,
			ExpectedCount: 0,
		},
	}

	for _, tc := range cases {
		w := &WinGet{}
		packages := w.parseWinGetOutput(tc.Output)

		assert.Equal(t, tc.ExpectedCount, len(packages), tc.Case)
		if tc.ExpectedCount > 0 {
			assert.Equal(t, tc.ExpectedFirst.Name, packages[0].Name, tc.Case+" - Name")
			assert.Equal(t, tc.ExpectedFirst.ID, packages[0].ID, tc.Case+" - ID")
			assert.Equal(t, tc.ExpectedFirst.Current, packages[0].Current, tc.Case+" - Current")
			assert.Equal(t, tc.ExpectedFirst.Available, packages[0].Available, tc.Case+" - Available")
		}
	}
}

func TestWinGetParseTables(t *testing.T) {
	discord := WinGetPackage{Name: "Discord", ID: "Discord.Discord", Current: "1.0.9187", Available: "1.0.9188"}
	spotify := WinGetPackage{Name: "Spotify", ID: "Spotify.Spotify", Current: "1.2.60.564.gcc6305cb", Available: "1.2.61.427.g5b75eb06"}

	cases := []struct {
		Case     string
		Output   string
		Expected []WinGetPackage
	}{
		{
			Case: "Second table for packages that require explicit targeting",
			Output: `Name    Id              Version              Available            Source
------------------------------------------------------------------------
Spotify Spotify.Spotify 1.2.60.564.gcc6305cb 1.2.61.427.g5b75eb06 winget
2 upgrades available.

The following packages have an upgrade available, but require explicit targeting for upgrade:
Name    Id              Version  Available Source
-------------------------------------------------
Discord Discord.Discord 1.0.9187 1.0.9188  winget`,
			Expected: []WinGetPackage{spotify, discord},
		},
		{
			Case: "Notes after the last table",
			Output: `The following packages have an upgrade available, but require explicit targeting for upgrade:
Name    Id              Version  Available Source
-------------------------------------------------
Discord Discord.Discord 1.0.9187 1.0.9188  winget
1 package(s) have version numbers that cannot be determined. Use --include-unknown to see all results.
1 package(s) have pins that prevent upgrade. Use the 'winget pin' command to view and edit pins. Using the '--include-pinned' argument may show more results.`,
			Expected: []WinGetPackage{discord},
		},
		{
			Case: "Chinese notes",
			Output: `名称    ID              版本     可用     源
-------------------------------------------------
Discord Discord.Discord 1.0.9187 1.0.9188 winget
1 升级可用。
1 程序包的版本号无法确定。使用 --include-unknown 查看所有结果。`,
			Expected: []WinGetPackage{discord},
		},
		{
			Case: "Korean headers of two words",
			Output: `이름    장치 ID         버전     사용 가능 원본
------------------------------------------------
Discord Discord.Discord 1.0.9187 1.0.9188  winget
1 업그레이드를 사용할 수 있습니다.`,
			Expected: []WinGetPackage{discord},
		},
		{
			Case: "Combining mark in package name",
			Output: "Name Id          Version Available Source\n" +
				"-----------------------------------------\n" +
				"Cafe\u0301 Cafe.Player 1.0.0   1.1.0     winget",
			Expected: []WinGetPackage{{Name: "Cafe\u0301", ID: "Cafe.Player", Current: "1.0.0", Available: "1.1.0"}},
		},
	}

	for _, tc := range cases {
		w := &WinGet{}

		assert.Equal(t, tc.Expected, w.parseWinGetOutput(tc.Output), tc.Case)
		assert.Equal(t, tc.Expected, w.parseWinGetOutput(strings.ReplaceAll(tc.Output, "\n", "\r\n")), tc.Case+" - CRLF")
	}
}
