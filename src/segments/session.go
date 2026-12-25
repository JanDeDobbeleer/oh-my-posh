package segments

import (
	"slices"

	"github.com/jandedobbeleer/oh-my-posh/src/cache"
	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
)

const sshSessionCacheKey = "ssh_session"

// Mosh logs in through SSH, so its shells have the SSH variables too.
var sshServers = []string{"sshd", "sshd-session", "dropbear", "mosh-server"}

type Session struct {
	Base

	SSHSession bool
}

func (s *Session) Enabled() bool {
	s.SSHSession = s.activeSSHSession()
	return true
}

func (s *Session) Template() string {
	return " {{ if .SSHSession }}\ueba9 {{ end }}{{ .UserName }}@{{ .HostName }} "
}

func (s *Session) activeSSHSession() bool {
	keys := []string{
		"SSH_CONNECTION",
		"SSH_CLIENT",
	}

	for _, key := range keys {
		content := s.env.Getenv(key)
		if content != "" {
			return true
		}
	}

	if s.env.Platform() == runtime.WINDOWS {
		return false
	}

	// a shell never changes how it was logged into
	if sshSession, found := cache.Session.Get[bool](sshSessionCacheKey); found {
		return sshSession
	}

	// switching to another user drops the variables, not the parent processes
	sshSession := slices.ContainsFunc(s.env.ParentProcesses(), func(name string) bool {
		return slices.Contains(sshServers, name)
	})

	cache.Session.Set(sshSessionCacheKey, sshSession, cache.INFINITE)

	return sshSession
}
