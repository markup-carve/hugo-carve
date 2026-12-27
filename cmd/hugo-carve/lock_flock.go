//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package main

import (
	"errors"
	"os"
	"syscall"
	"time"
)

const locksDirectories = true

// A caller such as `flock DIR hugo-carve` holds the lock for the whole run, so the wait has to end.
var lockWait = 10 * time.Second

// lockDirectory keeps other runs out until unlock is called. It goes on without
// a lock when the file system has none, and reports busy when the wait ends.
func lockDirectory(dir string) (unlock func(), busy bool) {
	// Opening a named pipe would block.
	f, err := os.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return func() {}, false
	}
	deadline := time.Now().Add(lockWait)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		busy = errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EINTR)
		if !busy || time.Now().After(deadline) {
			return func() { _ = f.Close() }, busy
		}
		time.Sleep(5 * time.Millisecond)
	}
}
