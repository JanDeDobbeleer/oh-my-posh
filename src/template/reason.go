package template

import (
	"slices"
	"strconv"

	"github.com/jandedobbeleer/oh-my-posh/src/runtime"
)

var bsdSystems = []string{runtime.DARWIN, runtime.FREEBSD}

// macOS and FreeBSD number these signals differently from Linux
var bsdSignals = map[int]string{
	128 + 7:  "SIGEMT",
	128 + 10: "SIGBUS",
	128 + 12: "SIGSYS",
	128 + 16: "SIGURG",
	128 + 17: "SIGSTOP",
	128 + 18: "SIGTSTP",
	128 + 19: "SIGCONT",
	128 + 20: "SIGCHLD",
	128 + 30: "SIGUSR1",
	128 + 31: "SIGUSR2",
}

func GetReasonFromStatus(code int) string { //nolint: gocyclo
	if name, ok := bsdSignals[code]; ok && slices.Contains(bsdSystems, env.GOOS()) {
		return name
	}

	switch code {
	case 1:
		return "ERROR"
	case 2, 64:
		return "USAGE"
	case 65:
		return "DATAERR"
	case 66:
		return "NOINPUT"
	case 67:
		return "NOUSER"
	case 68:
		return "NOHOST"
	case 69:
		return "UNAVAILABLE"
	case 70:
		return "SOFTWARE"
	case 71:
		return "OSERR"
	case 72:
		return "OSFILE"
	case 73:
		return "CANTCREAT"
	case 74:
		return "IOERR"
	case 75:
		return "TEMPFAIL"
	case 76:
		return "PROTOCOL"
	case 77, 126:
		return "NOPERM"
	case 78:
		return "CONFIG"
	case 127:
		return "NOTFOUND"
	case 128 + 1:
		return "SIGHUP"
	case 128 + 2:
		return "SIGINT"
	case 128 + 3:
		return "SIGQUIT"
	case 128 + 4:
		return "SIGILL"
	case 128 + 5:
		return "SIGTRAP"
	case 128 + 6:
		return "SIGIOT"
	case 128 + 7:
		return "SIGBUS"
	case 128 + 8:
		return "SIGFPE"
	case 128 + 9:
		return "SIGKILL"
	case 128 + 10:
		return "SIGUSR1"
	case 128 + 11:
		return "SIGSEGV"
	case 128 + 12:
		return "SIGUSR2"
	case 128 + 13:
		return "SIGPIPE"
	case 128 + 14:
		return "SIGALRM"
	case 128 + 15:
		return "SIGTERM"
	case 128 + 16:
		return "SIGSTKFLT"
	case 128 + 17:
		return "SIGCHLD"
	case 128 + 18:
		return "SIGCONT"
	case 128 + 19:
		return "SIGSTOP"
	case 128 + 20:
		return "SIGTSTP"
	case 128 + 21:
		return "SIGTTIN"
	case 128 + 22:
		return "SIGTTOU"
	default:
		return strconv.Itoa(code)
	}
}
