package segments

import (
	"path/filepath"
	"strings"

	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
)

const (
	envmgrProfileEnv   = "ENVMGR_PROFILE"
	envmgrServerEnv    = "ENVMGR_CONFIG_SERVER"
	envmgrServerURLEnv = "ENVMGR_CONFIG_URL"
	envmgrHomeEnv      = "ENVMGR_HOME"

	envmgrCurrentServerFile = "config-server.current"
	envmgrMaxFileSize       = 4096
)

type Envmgr struct {
	Base

	Profile string
	Server  string
	Write   bool
}

func (e *Envmgr) Template() string {
	return " {{ if .Profile }}envmgr:{{ .Profile }}{{ if .Server }} {{ end }}{{ end }}" +
		"{{ if .Server }}{{ if .Write }}<red>cfg:{{ .Server }}!</>{{ else }}cfg:{{ .Server }}{{ end }}{{ end }} "
}

func (e *Envmgr) Enabled() bool {
	server, access := e.currentServer()

	e.Profile = envmgrName(e.env.Getenv(envmgrProfileEnv))
	e.Server = envmgrName(server)
	e.Write = e.Server != "" && access == "write"

	return e.Profile != "" || e.Server != ""
}

// currentServer follows the precedence of `envmgr prompt status`. Access is only known from the file.
func (e *Envmgr) currentServer() (server, access string) {
	if server = e.env.Getenv(envmgrServerEnv); server != "" {
		return server, ""
	}

	// The URL itself is never shown, it can hold credentials.
	if e.env.Getenv(envmgrServerURLEnv) != "" {
		return "env-url", ""
	}

	home := e.home()
	if home == "" {
		return "", ""
	}

	file := filepath.Join(home, envmgrCurrentServerFile)

	// A pipe reports no size, and reading one would block the prompt.
	stat, err := e.env.StatFile(file)
	if err != nil || stat.Size == 0 || stat.Size > envmgrMaxFileSize {
		return "", ""
	}

	line, _, _ := strings.Cut(e.env.FileContent(file), "\n")
	words := strings.Fields(line)

	switch len(words) {
	case 0:
		return "", ""
	case 1:
		return words[0], ""
	default:
		return words[0], words[1]
	}
}

// home mirrors envmgr's own lookup: ENVMGR_HOME, else Go's os.UserConfigDir.
func (e *Envmgr) home() string {
	if home := e.env.Getenv(envmgrHomeEnv); home != "" {
		return home
	}

	switch e.env.GOOS() {
	case runtime.WINDOWS:
		appData := e.env.Getenv("APPDATA")
		if appData == "" {
			return ""
		}

		return filepath.Join(appData, "envmgr")
	case runtime.DARWIN:
		return filepath.Join(e.env.Home(), "Library", "Application Support", "envmgr")
	}

	if config := e.env.Getenv("XDG_CONFIG_HOME"); config != "" {
		return filepath.Join(config, "envmgr")
	}

	return filepath.Join(e.env.Home(), ".config", "envmgr")
}

// envmgrName drops everything outside [A-Za-z0-9._-], so a name can't inject markup into the prompt.
func envmgrName(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			return r
		default:
			return -1
		}
	}, name)
}
