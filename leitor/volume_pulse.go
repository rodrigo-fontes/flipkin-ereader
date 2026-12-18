package main

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

var pulseVolumePercent = regexp.MustCompile(`/\s*([0-9]{1,3})%\s*/`)

func bluetoothPulseSink(ctx context.Context, run func(context.Context, ...string) (string, error)) (string, error) {
	sink, err := run(ctx, "get-default-sink")
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(sink, "bluez_sink.") && !strings.HasPrefix(sink, "bluez_output.") {
		return "", errors.New("saída Bluetooth inativa")
	}
	return sink, nil
}

func pulseVolume(run func(context.Context, ...string) (string, error)) *deviceVolume {
	return &deviceVolume{
		level: -1,
		read: func(ctx context.Context) (int, error) {
			sink, err := bluetoothPulseSink(ctx, run)
			if err != nil {
				return 0, err
			}
			output, err := run(ctx, "get-sink-volume", sink)
			if err != nil {
				return 0, err
			}
			matches := pulseVolumePercent.FindAllStringSubmatch(output, -1)
			if len(matches) == 0 {
				return 0, errors.New("nível de volume indisponível")
			}
			level := 0
			for _, match := range matches {
				value, _ := strconv.Atoi(match[1])
				level = max(level, value)
			}
			return min(level, 100), nil
		},
		write: func(ctx context.Context, value int) error {
			sink, err := bluetoothPulseSink(ctx, run)
			if err != nil {
				return err
			}
			_, err = run(ctx, "set-sink-volume", sink, strconv.Itoa(min(max(value, 0), 100))+"%")
			return err
		},
	}
}
