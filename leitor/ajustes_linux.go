package main

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func oasisLighting() *deviceLighting {
	return &deviceLighting{
		level: -1, auto: -1,
		read: func(ctx context.Context, property lightProperty) (int, error) {
			return readOasisSetting(ctx, "com.lab126.powerd", string(property))
		},
		write: func(ctx context.Context, property lightProperty, value int) error {
			return writeOasisSetting(ctx, "com.lab126.powerd", string(property), value)
		},
	}
}

func oasisNetwork() *deviceNetwork {
	properties := [...]struct{ service, name string }{
		wirelessRadio: {"com.lab126.cmd", "wirelessEnable"},
		wifiRadio:     {"com.lab126.wifid", "enable"},
	}
	return &deviceNetwork{
		state: [2]int{-1, -1}, connected: -1,
		scan:    scanOasisWiFi,
		connect: connectSavedOasisWiFi,
		disconnect: func(ctx context.Context) error {
			if err := writeOasisProperty(ctx, oasisWiFiService, "cmDisconnect", ""); err == nil {
				return nil
			}
			return writeOasisProperty(ctx, oasisWiFiService, "cmd", "DISCONNECT")
		},
		connection: func(ctx context.Context) (bool, error) {
			state, err := readOasisProperty(ctx, "com.lab126.wifid", "cmState")
			return state == "CONNECTED", err
		},
		read: func(ctx context.Context, radio networkRadio) (int, error) {
			property := properties[radio]
			return readOasisSetting(ctx, property.service, property.name)
		},
		write: func(ctx context.Context, radio networkRadio, value int) error {
			property := properties[radio]
			return writeOasisSetting(ctx, property.service, property.name, value)
		},
	}
}

func readOasisSetting(ctx context.Context, service, property string) (int, error) {
	value, err := readOasisProperty(ctx, service, property)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(value)
}

func readOasisProperty(ctx context.Context, service, property string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lipc-get-prop", service, property).Output()
	return strings.TrimSpace(string(out)), err
}

func oasisBluetooth(ctx context.Context) *deviceBluetooth {
	ctx, cancel := context.WithTimeout(ctx, 900*time.Millisecond)
	defer cancel()
	for _, service := range []string{"com.lab126.btfd", "com.lab126.cmd", "com.lab126.btService"} {
		b := &deviceBluetooth{
			read: func(ctx context.Context) (int, error) {
				return readOasisSetting(ctx, service, "btEnabled")
			},
			write: func(ctx context.Context, value int) error {
				return writeOasisSetting(ctx, service, "btEnabled", value)
			},
		}
		b.refresh(ctx)
		if b.value >= 0 {
			return b
		}
	}
	const service = "com.lab126.btfd"
	b := &deviceBluetooth{
		read: func(ctx context.Context) (int, error) {
			return readOasisSetting(ctx, service, "BTstate")
		},
		write: func(ctx context.Context, value int) error {
			audible, err := readOasisSetting(ctx, service, "isAudibleAvailable")
			if err == nil && audible == 0 {
				return writeOasisProperty(ctx, service, "BTenable", strconv.Itoa(value)+":1")
			}
			return writeOasisProperty(ctx, service, "BTenable", strconv.FormatBool(value == 1))
		},
	}
	b.refresh(ctx)
	if b.value >= 0 {
		return b
	}
	return nil
}

func writeOasisProperty(ctx context.Context, service, property, value string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "lipc-set-prop", service, property, value).Run()
}

func writeOasisSetting(ctx context.Context, service, property string, value int) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "lipc-set-prop", "-i", service, property, strconv.Itoa(value)).Run()
}

func oasisFreeSpace() string {
	var stats syscall.Statfs_t
	if err := syscall.Statfs("/mnt/us", &stats); err != nil || stats.Bsize <= 0 {
		return ""
	}
	freeMiB := uint64(stats.Bavail) * uint64(stats.Bsize) / (1024 * 1024)
	if freeMiB >= 1024 {
		return fmt.Sprintf("%.1f GiB", float64(freeMiB)/1024)
	}
	return fmt.Sprintf("%d MiB", freeMiB)
}
