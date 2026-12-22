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
		scan:        scanOasisWiFi,
		connect:     connectSavedOasisWiFi,
		join:        joinOasisWiFi,
		disconnect:  disconnectOasisWiFi,
		association: oasisWiFiAssociation,
		connection: func(ctx context.Context) (bool, error) {
			_, connected, err := oasisWiFiAssociation(ctx)
			return connected, err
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
	free := uint64(stats.Bavail) * uint64(stats.Bsize)
	if free >= 1_000_000_000 {
		return fmt.Sprintf("%.1f GB", float64(free)/1_000_000_000)
	}
	return fmt.Sprintf("%d MB", free/1_000_000)
}
