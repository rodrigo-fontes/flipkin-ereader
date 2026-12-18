package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

func stopBootProgressBar(parent context.Context, marker string) (string, error) {
	_, markerErr := os.Stat(marker)
	if markerErr != nil && !errors.Is(markerErr, os.ErrNotExist) {
		return "", fmt.Errorf("ler marcador da barra de boot: %w", markerErr)
	}

	ctx, cancel := context.WithTimeout(parent, 1500*time.Millisecond)
	defer cancel()
	jobStatus := func() (string, error) {
		output, err := exec.CommandContext(ctx, "initctl", "status", "bootactions").CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("consultar serviço BootActions: %w: %s", err, strings.TrimSpace(string(output)))
		}
		return strings.TrimSpace(string(output)), nil
	}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	requested := false
	for {
		status, err := jobStatus()
		if err != nil {
			return "", err
		}
		if status == "bootactions stop/waiting" {
			if requested {
				return "serviço observado encerrado após o pedido do FlipKin Reader", nil
			}
			return "serviço já encerrado", nil
		}
		if markerErr != nil {
			return fmt.Sprintf("marcador da barra ausente (%s)", status), nil
		}
		if !requested && strings.HasPrefix(status, "bootactions start/running,") {
			// O firmware usa este comando e emite bootSplashCleanup quando o framework fica pronto.
			// Reserve part of the USB transition budget to check the service even if the LIPC call hangs.
			requestCtx, cancelRequest := context.WithTimeout(ctx, time.Second)
			output, err := exec.CommandContext(requestCtx, "lipc-set-prop", "com.lab126.bootactions", "stop", "1").CombinedOutput()
			requestTimeout := requestCtx.Err()
			cancelRequest()
			if err != nil {
				status, statusErr := jobStatus()
				if status == "bootactions stop/waiting" {
					return "serviço observado encerrado após erro na solicitação", nil
				}
				if requestTimeout != nil {
					err = requestTimeout
				}
				requestErr := fmt.Errorf("solicitar encerramento do BootActions: %w", err)
				if detail := strings.TrimSpace(string(output)); detail != "" {
					requestErr = fmt.Errorf("%w: %s", requestErr, detail)
				}
				if statusErr != nil {
					return "", errors.Join(requestErr, statusErr)
				}
				return "", fmt.Errorf("%w (%s)", requestErr, status)
			}
			requested = true
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("aguardar encerramento do BootActions: %w (%s)", ctx.Err(), status)
		case <-tick.C:
		}
	}
}
