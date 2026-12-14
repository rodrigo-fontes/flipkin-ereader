package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type nativeDisplay struct {
	lease  string
	pid    int
	pillow bool
}

func (d *nativeDisplay) acquire(ctx context.Context) error {
	output, err := exec.CommandContext(ctx, "pidof", "awesome").Output()
	if err != nil {
		return fmt.Errorf("localizar gerenciador de janelas: %w", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(output)))
	if err != nil || pid <= 1 {
		return fmt.Errorf("PID inesperado do gerenciador de janelas: %q", output)
	}
	process := filepath.Join("/proc", strconv.Itoa(pid))
	status, err := os.ReadFile(filepath.Join(process, "status"))
	if err != nil {
		return err
	}
	if managerStopped(status) {
		return fmt.Errorf("gerenciador de janelas já pausado")
	}

	// A cópia em RAM também permite que o lançador restaure a UI se o processo morrer.
	pillowFile := filepath.Join(d.lease, "pillow-oculto")
	if err := os.WriteFile(pillowFile, nil, 0600); err != nil {
		return err
	}
	d.pillow = true
	if err := setPillow(ctx, "disable"); err != nil {
		return err
	}
	managerFile := filepath.Join(d.lease, "awesome-pid")
	if err := os.WriteFile(managerFile, []byte(strconv.Itoa(pid)+"\n"), 0600); err != nil {
		return err
	}
	d.pid = pid
	if err := syscall.Kill(pid, syscall.SIGSTOP); err != nil {
		return fmt.Errorf("pausar gerenciador de janelas: %w", err)
	}
	// O sinal é assíncrono. Aguarda a pausa antes de desenhar no framebuffer.
	wait, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		status, err := os.ReadFile(filepath.Join(process, "status"))
		if err != nil {
			return fmt.Errorf("confirmar pausa do gerenciador de janelas: %w", err)
		}
		if managerStopped(status) {
			return nil
		}
		select {
		case <-wait.Done():
			return fmt.Errorf("confirmar pausa do gerenciador de janelas: %w", wait.Err())
		case <-tick.C:
		}
	}
}

func managerStopped(status []byte) bool {
	return strings.Contains(string(status), "\nState:\tT") || strings.Contains(string(status), "\nState:\tt")
}

func (d *nativeDisplay) stillOwnsScreen() bool {
	if d.pid == 0 {
		return false
	}
	status, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(d.pid), "status"))
	return err == nil && managerStopped(status)
}

func (d *nativeDisplay) release() error {
	var managerErr, pillowErr error
	if d.pid != 0 {
		managerErr = syscall.Kill(d.pid, syscall.SIGCONT)
		if managerErr == nil || errors.Is(managerErr, syscall.ESRCH) {
			d.pid = 0
			managerErr = os.Remove(filepath.Join(d.lease, "awesome-pid"))
		}
	}
	if d.pillow {
		pillowErr = setPillow(context.Background(), "enable")
		if pillowErr == nil {
			d.pillow = false
			pillowErr = os.Remove(filepath.Join(d.lease, "pillow-oculto"))
		}
	}
	return errors.Join(managerErr, pillowErr)
}

func setPillow(parent context.Context, setting string) error {
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "lipc-set-prop", "com.lab126.pillow",
		"disableEnablePillow", setting).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ajustar barra nativa (%s): %w: %s", setting, err, output)
	}
	return nil
}
