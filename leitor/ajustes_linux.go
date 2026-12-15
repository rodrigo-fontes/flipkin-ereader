package main

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func oasisLighting() *deviceLighting {
	return &deviceLighting{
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
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lipc-get-prop", service, property).Output()
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(string(out)))
}

func writeOasisSetting(ctx context.Context, service, property string, value int) error {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "lipc-set-prop", "-i", service, property, strconv.Itoa(value)).Run()
}
