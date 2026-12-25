//go:build !js && !linux && !darwin && !windows

package runtime

import (
	process "github.com/shirou/gopsutil/v4/process"
)

// The most used systems have their own file, because importing gopsutil/process
// slows down every start.
func processInfo(pid int) (name string, parent int, err error) {
	p, err := process.NewProcess(int32(pid))
	if err != nil {
		return "", 0, err
	}

	ppid, err := p.Ppid()
	if err != nil {
		return "", 0, err
	}

	name, err = p.Name()
	return name, int(ppid), err
}
