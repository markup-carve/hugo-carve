//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLockOutputs_ReportsARunThatHoldsTheLock(t *testing.T) {
	wait := lockWait
	lockWait = 20 * time.Millisecond
	defer func() { lockWait = wait }()
	dir := t.TempDir()
	log, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = log.Close() }()
	warnings := func() string {
		text, err := os.ReadFile(log.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(text)
	}
	c := &converter{warn: log, outputs: &outputs{root: dir}}
	first := c.lockOutputs()
	if text := warnings(); text != "" {
		t.Fatalf("a free directory warned: %s", text)
	}
	c.lockOutputs()()
	if text := warnings(); !strings.Contains(text, "another run holds "+dir) {
		t.Errorf("a held directory did not warn: %q", text)
	}
	first()
}

func TestLockDirectory_DoesNotWaitForANamedPipe(t *testing.T) {
	pipe := t.TempDir() + "/pipe"
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{})
	go func() {
		unlock, _ := lockDirectory(pipe)
		unlock()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the lock waits for a writer of the pipe")
	}
}
