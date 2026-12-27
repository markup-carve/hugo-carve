//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package main

const locksDirectories = false

func lockDirectory(string) (unlock func()) { return func() {} }
