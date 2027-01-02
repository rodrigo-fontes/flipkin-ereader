//go:build !linux

package main

import "syscall"

// syncDisks: ver sincronizar_disco_linux.go.
var syncDisks = func() error { return syscall.Sync() }
