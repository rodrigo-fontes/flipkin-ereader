//go:build !darwin && !linux

package main

import "fmt"

func lockOfflineQueue(_ string) (func(), error) {
	return nil, fmt.Errorf("a gravação da fila offline requer macOS ou Linux")
}
