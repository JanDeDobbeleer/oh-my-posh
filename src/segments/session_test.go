package segments

import (
	"testing"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime/mock"
	"github.com/jandedobbeleer/oh-my-posh/src/segments/options"
	"github.com/jandedobbeleer/oh-my-posh/src/template"

	"github.com/stretchr/testify/assert"
)

func TestSessionSegmentTemplate(t *testing.T) {
	cases := []struct {
		Case            string
		ExpectedString  string
		UserName        string
		ComputerName    string
		Template        string
		Platform        string
		ParentProcesses []string
		SSHSession      bool
		Root            bool
	}{
		{
			Case:           "user and computer",
			ExpectedString: "john@company-laptop",
			ComputerName:   "company-laptop",
			UserName:       "john",
			Template:       "{{.UserName}}@{{.HostName}}",
		},
		{
			Case:           "user only",
			ExpectedString: "john",
			UserName:       "john",
			Template:       "{{.UserName}}",
		},
		{
			Case:           "user with ssh",
			ExpectedString: "john on remote",
			UserName:       "john",
			SSHSession:     true,
			ComputerName:   "remote",
			Template:       "{{.UserName}}{{if .SSHSession}} on {{.HostName}}{{end}}",
		},
		{
			Case:           "user without ssh",
			ExpectedString: "john",
			UserName:       "john",
			SSHSession:     false,
			ComputerName:   "remote",
			Template:       "{{.UserName}}{{if .SSHSession}} on {{.HostName}}{{end}}",
		},
		{
			Case:           "user with root and ssh",
			ExpectedString: "super john on remote",
			UserName:       "john",
			SSHSession:     true,
			ComputerName:   "remote",
			Root:           true,
			Template:       "{{if .Root}}super {{end}}{{.UserName}}{{if .SSHSession}} on {{.HostName}}{{end}}",
		},
		{
			Case:           "no template",
			ExpectedString: "",
			UserName:       "john",
			SSHSession:     true,
			ComputerName:   "remote",
			Root:           true,
		},
		{
			Case:            "user with ssh after su",
			ExpectedString:  "john on remote",
			UserName:        "john",
			ParentProcesses: []string{"bash", "su", "bash", "sshd", "sshd", "sshd", "systemd"},
			ComputerName:    "remote",
			Template:        "{{.UserName}}{{if .SSHSession}} on {{.HostName}}{{end}}",
		},
		{
			Case:            "root with ssh after sudo",
			ExpectedString:  "root on remote",
			UserName:        "root",
			ParentProcesses: []string{"zsh", "sudo", "sudo", "zsh", "sshd-session", "sshd-session", "systemd"},
			ComputerName:    "remote",
			Template:        "{{.UserName}}{{if .SSHSession}} on {{.HostName}}{{end}}",
		},
		{
			Case:            "user with dropbear after su",
			ExpectedString:  "john on remote",
			UserName:        "john",
			ParentProcesses: []string{"ash", "su", "ash", "dropbear", "dropbear", "init"},
			ComputerName:    "remote",
			Template:        "{{.UserName}}{{if .SSHSession}} on {{.HostName}}{{end}}",
		},
		{
			Case:            "user with mosh after su",
			ExpectedString:  "john on remote",
			UserName:        "john",
			ParentProcesses: []string{"bash", "su", "bash", "mosh-server", "systemd"},
			ComputerName:    "remote",
			Template:        "{{.UserName}}{{if .SSHSession}} on {{.HostName}}{{end}}",
		},
		{
			Case:            "user without ssh variables on windows",
			ExpectedString:  "john",
			UserName:        "john",
			ParentProcesses: []string{"pwsh", "sshd"},
			Platform:        runtime.WINDOWS,
			ComputerName:    "remote",
			Template:        "{{.UserName}}{{if .SSHSession}} on {{.HostName}}{{end}}",
		},
		{
			Case:            "user in a local terminal after su",
			ExpectedString:  "john",
			UserName:        "john",
			ParentProcesses: []string{"bash", "su", "zsh", "tmux: server", "systemd", "systemd"},
			ComputerName:    "remote",
			Template:        "{{.UserName}}{{if .SSHSession}} on {{.HostName}}{{end}}",
		},
	}

	t.Cleanup(func() { cache.Session.Delete(sshSessionCacheKey) })

	for _, tc := range cases {
		cache.Session.Delete(sshSessionCacheKey)

		env := new(mock.Environment)
		env.On("User").Return(tc.UserName)
		env.On("GOOS").Return("burp")
		env.On("Host").Return(tc.ComputerName, nil)

		var SSHSession string
		if tc.SSHSession {
			SSHSession = "zezzion"
		}

		env.On("Getenv", "SSH_CONNECTION").Return(SSHSession)
		env.On("Getenv", "SSH_CLIENT").Return(SSHSession)

		env.On("Platform").Return(tc.Platform)
		env.On("ParentProcesses").Return(tc.ParentProcesses)

		session := &Session{}
		session.Init(options.Map{}, env)

		template.Cache = &cache.Template{
			UserName: tc.UserName,
			HostName: tc.ComputerName,
			Root:     tc.Root,
		}

		_ = session.Enabled()
		assert.Equal(t, tc.ExpectedString, renderTemplate(env, tc.Template, session), tc.Case)
	}
}

func TestSessionLooksUpParentProcessesOncePerSession(t *testing.T) {
	cases := []struct {
		Case            string
		ParentProcesses []string
		Expected        bool
	}{
		{Case: "remote login", ParentProcesses: []string{"bash", "su", "bash", "sshd"}, Expected: true},
		{Case: "local login", ParentProcesses: []string{"bash", "login"}},
		{Case: "unreadable processes"},
	}

	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			cache.Session.Delete(sshSessionCacheKey)
			t.Cleanup(func() { cache.Session.Delete(sshSessionCacheKey) })

			env := new(mock.Environment)
			env.On("Getenv", "SSH_CONNECTION").Return("")
			env.On("Getenv", "SSH_CLIENT").Return("")
			env.On("Platform").Return(runtime.UNKNOWN)
			env.On("ParentProcesses").Return(tc.ParentProcesses)

			for range 3 {
				session := &Session{}
				session.Init(options.Map{}, env)

				assert.True(t, session.Enabled())
				assert.Equal(t, tc.Expected, session.SSHSession)
			}

			env.AssertNumberOfCalls(t, "ParentProcesses", 1)
		})
	}
}
