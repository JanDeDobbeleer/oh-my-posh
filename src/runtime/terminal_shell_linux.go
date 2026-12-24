package runtime

import (
	"fmt"
	"os"
	"strings"
)

func (term *Terminal) shellProcessName() string {
	name := term.FileContent(fmt.Sprintf("/proc/%d/comm", os.Getppid()))
	return strings.TrimSpace(name)
}
