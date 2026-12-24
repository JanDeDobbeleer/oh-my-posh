package runtime

import (
	"os"

	"github.com/jandedobbeleer/oh-my-posh/src/log"
	"golang.org/x/sys/unix"
)

func (term *Terminal) shellProcessName() string {
	parent, err := unix.SysctlKinfoProc("kern.proc.pid", os.Getppid())
	if err != nil {
		log.Error(err)
		return ""
	}

	return unix.ByteSliceToString(parent.Proc.P_comm[:])
}
