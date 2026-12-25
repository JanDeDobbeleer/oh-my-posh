package cache

import (
	"os"
	"time"

	"github.com/jandedobbeleer/oh-my-posh/src/log"
)

const (
	lockTimeout  = 500 * time.Millisecond
	lockInterval = 2 * time.Millisecond
)

// lockFile gives this process exclusive access to filePath until the returned function is called.
// The lock lives in a separate file, as persisting replaces filePath itself. When the lock can not
// be obtained in time the caller proceeds without it: a lost cache entry beats a hanging prompt.
func lockFile(filePath string) (unlock func()) {
	defer log.Trace(time.Now(), filePath)

	noop := func() {}

	file, err := os.OpenFile(filePath+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		log.Error(err)
		return noop
	}

	deadline := time.Now().Add(lockTimeout)

	for {
		err := tryLock(file)
		if err == nil {
			// closing the file releases the lock
			return func() { _ = file.Close() }
		}

		if time.Now().After(deadline) {
			log.Error(err)
			_ = file.Close()
			return noop
		}

		time.Sleep(lockInterval)
	}
}
