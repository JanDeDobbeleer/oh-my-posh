package template

import (
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"

	"github.com/stretchr/testify/assert"
)

func TestGetReasonFromStatus(t *testing.T) {
	linux := []string{runtime.LINUX, runtime.ANDROID, runtime.WINDOWS, "js"}
	bsd := []string{runtime.DARWIN, runtime.FREEBSD}
	all := append(append([]string{}, linux...), bsd...)

	cases := []struct {
		Case     string
		Expected string
		Systems  []string
		Code     int
	}{
		{Case: "success", Systems: all, Code: 0, Expected: "0"},
		{Case: "generic error", Systems: all, Code: 1, Expected: "ERROR"},
		{Case: "sysexits usage", Systems: all, Code: 64, Expected: "USAGE"},
		{Case: "command not found", Systems: all, Code: 127, Expected: "NOTFOUND"},
		{Case: "unknown code", Systems: all, Code: 200, Expected: "200"},
		{Case: "signal 1", Systems: all, Code: 129, Expected: "SIGHUP"},
		{Case: "signal 2", Systems: all, Code: 130, Expected: "SIGINT"},
		{Case: "signal 6", Systems: all, Code: 134, Expected: "SIGIOT"},
		{Case: "signal 9", Systems: all, Code: 137, Expected: "SIGKILL"},
		{Case: "signal 11", Systems: all, Code: 139, Expected: "SIGSEGV"},
		{Case: "signal 15", Systems: all, Code: 143, Expected: "SIGTERM"},
		{Case: "signal 21", Systems: all, Code: 149, Expected: "SIGTTIN"},
		{Case: "signal 22", Systems: all, Code: 150, Expected: "SIGTTOU"},
		{Case: "signal 23 has no name", Systems: all, Code: 151, Expected: "151"},
		{Case: "signal 7", Systems: linux, Code: 135, Expected: "SIGBUS"},
		{Case: "signal 10", Systems: linux, Code: 138, Expected: "SIGUSR1"},
		{Case: "signal 12", Systems: linux, Code: 140, Expected: "SIGUSR2"},
		{Case: "signal 16", Systems: linux, Code: 144, Expected: "SIGSTKFLT"},
		{Case: "signal 17", Systems: linux, Code: 145, Expected: "SIGCHLD"},
		{Case: "signal 18", Systems: linux, Code: 146, Expected: "SIGCONT"},
		{Case: "signal 19", Systems: linux, Code: 147, Expected: "SIGSTOP"},
		{Case: "signal 20", Systems: linux, Code: 148, Expected: "SIGTSTP"},
		{Case: "signal 30 has no name", Systems: linux, Code: 158, Expected: "158"},
		{Case: "signal 31 has no name", Systems: linux, Code: 159, Expected: "159"},
		{Case: "signal 7", Systems: bsd, Code: 135, Expected: "SIGEMT"},
		{Case: "signal 10", Systems: bsd, Code: 138, Expected: "SIGBUS"},
		{Case: "signal 12", Systems: bsd, Code: 140, Expected: "SIGSYS"},
		{Case: "signal 16", Systems: bsd, Code: 144, Expected: "SIGURG"},
		{Case: "signal 17", Systems: bsd, Code: 145, Expected: "SIGSTOP"},
		{Case: "signal 18", Systems: bsd, Code: 146, Expected: "SIGTSTP"},
		{Case: "signal 19", Systems: bsd, Code: 147, Expected: "SIGCONT"},
		{Case: "signal 20", Systems: bsd, Code: 148, Expected: "SIGCHLD"},
		{Case: "signal 30", Systems: bsd, Code: 158, Expected: "SIGUSR1"},
		{Case: "signal 31", Systems: bsd, Code: 159, Expected: "SIGUSR2"},
	}

	originalEnv := env
	t.Cleanup(func() { env = originalEnv })

	for _, tc := range cases {
		for _, goos := range tc.Systems {
			mockEnv := new(mock.Environment)
			mockEnv.On("GOOS").Return(goos)
			env = mockEnv

			assert.Equal(t, tc.Expected, GetReasonFromStatus(tc.Code), "%s on %s", tc.Case, goos)
		}
	}
}
