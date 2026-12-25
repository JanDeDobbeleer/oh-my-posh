package runtime

import (
	"fmt"
	"os"
	"strconv"

	"github.com/jandedobbeleer/oh-my-posh/src/regex"
)

func processInfo(pid int) (name string, parent int, err error) {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", 0, err
	}

	// the name can hold any character, also a closing parenthesis
	match := regex.FindNamedRegexMatch(`(?s)\((?P<name>.*)\) . (?P<parent>\d+)`, string(stat))
	parent, err = strconv.Atoi(match["parent"])

	return match["name"], parent, err
}
