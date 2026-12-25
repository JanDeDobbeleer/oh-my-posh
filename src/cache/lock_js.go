package cache

import "os"

// js/wasm has no other process to lock against.
func tryLock(_ *os.File) error {
	return nil
}
