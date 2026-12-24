//go:build !js && !linux && !darwin && !windows

package runtime

import (
	"os"

	"github.com/jandedobbeleer/oh-my-posh/src/log"

	process "github.com/shirou/gopsutil/v4/process"
)

// shellProcessName asks the OS for the parent process' name - the fallback
// Shell() uses when no --shell flag was passed. The most used systems have
// their own file, because importing gopsutil/process slows down every start.
func (term *Terminal) shellProcessName() string {
	pid := os.Getppid()
	p, _ := process.NewProcess(int32(pid))

	name, err := p.Name()
	if err != nil {
		log.Error(err)
		return ""
	}

	return name
}
