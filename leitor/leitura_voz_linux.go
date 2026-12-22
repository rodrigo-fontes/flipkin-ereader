package main

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

func oasisVoiceBackend() *voiceBackend {
	engine, engineErr := exec.LookPath("espeak-ng")
	player, playerErr := exec.LookPath("paplay")
	control, controlErr := exec.LookPath("pactl")
	if engineErr != nil || playerErr != nil || controlErr != nil {
		return nil
	}
	ready := func(ctx context.Context) error {
		_, err := oasisBluetoothSink(ctx, control)
		return err
	}
	speak := func(ctx context.Context, text, lang string) error {
		sink, err := oasisBluetoothSink(ctx, control)
		if err != nil {
			return err
		}
		return speakToOasis(ctx, engine, player, sink, text, lang)
	}
	return &voiceBackend{ready, speak}
}

func oasisBluetoothSink(ctx context.Context, control string) (string, error) {
	probe, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	output, err := exec.CommandContext(probe, control, "list", "short", "sinks").Output()
	if err != nil {
		return "", errVoiceSink
	}
	return readBluetoothSink(string(output))
}

func speakToOasis(ctx context.Context, engine, player, sink, text, voice string) error {
	job, cancel := context.WithCancel(ctx)
	defer cancel()
	speech := exec.CommandContext(job, engine, "--stdin", "--stdout", "-v", voice)
	speech.Stdin = strings.NewReader(text)
	audio, err := speech.StdoutPipe()
	if err != nil {
		return err
	}
	play := exec.CommandContext(job, player, "--device="+sink)
	play.Stdin = audio
	if err := speech.Start(); err != nil {
		return err
	}
	playErr := play.Run()
	if playErr != nil {
		cancel()
	}
	speechErr := speech.Wait()
	if playErr != nil {
		return playErr
	}
	return speechErr
}
