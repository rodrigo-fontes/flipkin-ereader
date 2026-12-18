package main

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestVolumeUsaApenasSaidaBluetoothAtiva(t *testing.T) {
	ctx := context.Background()
	const sink = "bluez_output.headphones.a2dp-sink"
	active := sink
	var written []string
	device := pulseVolume(func(_ context.Context, args ...string) (string, error) {
		switch args[0] {
		case "get-default-sink":
			return active, nil
		case "get-sink-volume":
			return "Volume: front-left: 19661 / 30% / -31.37 dB, front-right: 22938 / 35% / -27.36 dB", nil
		case "set-sink-volume":
			written = slices.Clone(args)
			return "", nil
		}
		return "", errors.New("comando inesperado")
	})
	r := reader{volume: device}
	r.refreshVolume(ctx)
	if r.volume.level != 35 || r.quickVolumeOffset() == 0 {
		t.Fatalf("volume disponível em %d", r.volume.level)
	}
	if err := device.write(ctx, 54); err != nil || !slices.Equal(written, []string{"set-sink-volume", sink, "54%"}) {
		t.Fatalf("alteração de volume = %v, %v", written, err)
	}
	active, written = "alsa_output.internal", nil
	if err := device.write(ctx, 30); err == nil || written != nil {
		t.Fatalf("alteração indevida de volume em saída diferente: %v, %v", written, err)
	}
	r.refreshVolume(ctx)
	if device.level != -1 || r.quickVolumeOffset() != 0 {
		t.Fatal("volume continuou visível depois que o fone saiu")
	}
}
