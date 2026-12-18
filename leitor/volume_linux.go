package main

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func oasisVolume() *deviceVolume {
	binary, err := exec.LookPath("pactl")
	if err != nil {
		return nil
	}
	return pulseVolume(func(ctx context.Context, args ...string) (string, error) {
		ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		command := exec.CommandContext(ctx, binary, args...)
		command.Env = append(command.Environ(), "LC_ALL=C")
		raw, err := command.Output()
		return strings.TrimSpace(string(raw)), err
	})
}
