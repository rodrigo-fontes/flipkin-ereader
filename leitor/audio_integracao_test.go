package main

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

// Prova explícita em contêiner descartável com duas saídas virtuais.
func TestPulseAudiolivro(t *testing.T) {
	if os.Getenv("FLIPKIN_PULSE_QA_SINK") != "bluez_output.00_11_22_33_44_55.a2dp_sink" || os.Getenv("FLIPKIN_PULSE_QA_OTHER_SINK") != "reader_qa_alternative" {
		t.Skip("requer ambiente de áudio virtual")
	}
	dir := t.TempDir()
	const address = "00:11:22:33:44:55"
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	list, err := audioTracks(ctx, "/fixtures", dir)
	if err != nil || len(list) < 1 {
		t.Fatal(err, len(list))
	}
	first := list[0]
	t.Log(first.file)
	stop, end := context.WithCancel(ctx)
	defer end()
	err = playTrack(stop, "/fixtures", first, address, playPulse, func(d time.Duration) {
		if d >= time.Second {
			end()
		}
	})
	if err == nil || stop.Err() == nil || ctx.Err() != nil {
		t.Fatalf("pausa: %v, %v", err, stop.Err())
	}
	list, err = audioTracks(ctx, "/fixtures", dir)
	if err != nil || list[0].position < time.Second {
		t.Fatalf("sem posição: %v, %#v", err, list)
	}
	t.Log("pausa", list[0].position)
	muted := false
	err = playTrack(ctx, "/fixtures", list[0], address, playPulse, func(d time.Duration) {
		if muted || d < list[0].position+time.Second {
			return
		}
		muted = true
		if out, err := exec.CommandContext(ctx, "pactl", "set-sink-mute", os.Getenv("FLIPKIN_PULSE_QA_SINK"), "1").CombinedOutput(); err != nil {
			t.Error(err, string(out))
		}
	})
	if err != errAudioRoute || !muted {
		t.Fatal("não pausou após silenciar a saída", err)
	}
	if err := exec.CommandContext(ctx, "pactl", "set-sink-mute", os.Getenv("FLIPKIN_PULSE_QA_SINK"), "0").Run(); err != nil {
		t.Fatal(err)
	}
	list, err = audioTracks(ctx, "/fixtures", dir)
	if err != nil || list[0].position < 2*time.Second {
		t.Fatal("retomada", err, list)
	}
	t.Log("perda de saída", list[0].position)
	list[0].position = 31800 * time.Millisecond
	if err := playTrack(ctx, "/fixtures", list[0], address, playPulse, func(time.Duration) {}); err != nil {
		t.Fatal("fim", err)
	}
	list, err = audioTracks(ctx, "/fixtures", dir)
	if err != nil || list[0].position != 0 {
		t.Fatal("fim", err, list)
	}
}
