package main

import "syscall"

// syncDisks leva ao disco as exclusões, inclusive em FAT, onde o Reader não
// tem como confiar só no fsync de cada diretório.
var syncDisks = func() error {
	syscall.Sync()
	return nil
}
