package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func oasisVoiceBackend(session string) *voiceBackend {
	engine, source := oasisVoiceEngine()
	player, playerErr := exec.LookPath("paplay")
	control, controlErr := exec.LookPath("pactl")
	if engine == "" || playerErr != nil || controlErr != nil {
		return nil
	}
	// A checagem roda fora do laço da tela. Uma verificação cancelada
	// deve permitir outra tentativa, sem publicar dados parciais.
	var mu sync.Mutex
	var dataDir string
	prepare := func(ctx context.Context) (string, string, error) {
		mu.Lock()
		defer mu.Unlock()
		if source != "" && dataDir == "" {
			dir, err := stageVoiceBundle(ctx, source, session)
			if err != nil {
				return "", "", err
			}
			dataDir, engine = dir, filepath.Join(dir, "espeak-ng")
		}
		return engine, dataDir, nil
	}
	ready := func(ctx context.Context) error {
		if _, err := oasisBluetoothSink(ctx, control); err != nil {
			return err
		}
		engine, dataDir, err := prepare(ctx)
		if err != nil {
			return err
		}
		check, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		return exec.CommandContext(check, engine, oasisVoiceArgs(dataDir, "--version")...).Run()
	}
	speak := func(ctx context.Context, text, lang string) error {
		sink, err := oasisBluetoothSink(ctx, control)
		if err != nil {
			return err
		}
		engine, dataDir, err := prepare(ctx)
		if err != nil {
			return err
		}
		return speakToOasis(ctx, engine, dataDir, player, sink, text, lang)
	}
	return &voiceBackend{ready, speak}
}

func oasisVoiceEngine() (string, string) {
	if folder := os.Getenv("FLIPKIN_READER_VOZ_OFFLINE"); folder != "" {
		if engine := bundledOasisVoice(folder); engine != "" {
			return engine, folder
		}
	}
	if executable, err := os.Executable(); err == nil {
		folder := filepath.Join(filepath.Dir(executable), "voz-offline")
		if engine := bundledOasisVoice(folder); engine != "" {
			return engine, folder
		}
	}
	path, err := exec.LookPath("espeak-ng")
	if err != nil {
		return "", ""
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || strings.HasPrefix(resolved, "/mnt/us/") {
		return "", ""
	}
	return resolved, ""
}

func bundledOasisVoice(folder string) string {
	engine := filepath.Join(folder, "espeak-ng")
	binary, binaryErr := os.Stat(engine)
	data, dataErr := os.Stat(filepath.Join(folder, "espeak-ng-data"))
	if binaryErr != nil || dataErr != nil || !binary.Mode().IsRegular() ||
		binary.Mode().Perm()&0111 == 0 || !data.IsDir() {
		return ""
	}
	return engine
}

func oasisVoiceArgs(dataDir string, args ...string) []string {
	if dataDir != "" {
		return append([]string{"--path=" + dataDir}, args...)
	}
	return args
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

func speakToOasis(ctx context.Context, engine, dataDir, player, sink, text, voice string) error {
	job, cancel := context.WithCancel(ctx)
	defer cancel()
	speech := exec.CommandContext(job, engine, oasisVoiceArgs(dataDir, "--stdin", "--stdout", "-v", voice)...)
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
