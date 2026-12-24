package runtime

import (
	"os"
	"path/filepath"

	"github.com/jandedobbeleer/oh-my-posh/src/log"
	"golang.org/x/sys/windows"
)

func (term *Terminal) shellProcessName() string {
	parent, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(os.Getppid()))
	if err != nil {
		log.Error(err)
		return ""
	}

	defer func() { _ = windows.CloseHandle(parent) }()

	executable := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(executable))

	if err := windows.QueryFullProcessImageName(parent, 0, &executable[0], &size); err != nil {
		log.Error(err)
		return ""
	}

	return filepath.Base(windows.UTF16ToString(executable))
}
