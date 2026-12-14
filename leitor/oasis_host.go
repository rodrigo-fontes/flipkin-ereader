//go:build !linux

package main

import (
	"context"
	"fmt"
)

func runOasis(context.Context, *reader, string, string, string, string, string) error {
	return fmt.Errorf("use -preview para simular fora do Oasis")
}
