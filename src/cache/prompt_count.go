package cache

import (
	"os"
	"time"

	"github.com/jandedobbeleer/oh-my-posh/src/log"
)

// promptCountPath is a file next to the session store, as storing a value that changes on every
// prompt in there means writing the entire store on every prompt.
var promptCountPath string

// PromptCount returns the number of primary prompts in this session, one byte in the file each:
// appending is atomic, so prompts rendering at the same time never overwrite each other's count.
func PromptCount(isPrimary bool) int {
	defer log.Trace(time.Now())

	if isPrimary && persist && promptCountPath != "" {
		return addPrompt()
	}

	count := 0
	if info, err := os.Stat(promptCountPath); err == nil {
		count = int(info.Size())
	}

	if isPrimary {
		count++
	}

	return count
}

func addPrompt() int {
	file, err := os.OpenFile(promptCountPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		log.Error(err)
		return 1
	}

	defer file.Close()

	if _, err := file.Write([]byte{'.'}); err != nil {
		log.Error(err)
	}

	info, err := file.Stat()
	if err != nil {
		log.Error(err)
		return 1
	}

	return int(info.Size())
}
