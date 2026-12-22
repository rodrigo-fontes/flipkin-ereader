package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestOasisVoiceEngineFindsBundleOutsideRunningBinary(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "Reader instalado", "voz-offline")
	if err := os.MkdirAll(folder, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FLIPKIN_READER_VOZ_OFFLINE", folder)
	t.Setenv("PATH", t.TempDir())
	engine := filepath.Join(folder, "espeak-ng")
	if err := os.WriteFile(engine, nil, 0755); err != nil {
		t.Fatal(err)
	}
	if got, _ := oasisVoiceEngine(); got != "" {
		t.Fatalf("encontrou um motor sem os dados de voz: %q", got)
	}
	if err := os.Mkdir(filepath.Join(folder, "espeak-ng-data"), 0755); err != nil {
		t.Fatal(err)
	}
	if gotEngine, gotFolder := oasisVoiceEngine(); gotEngine != engine || gotFolder != folder {
		t.Fatalf("motor=%q, dados=%q, esperado %q em %q", gotEngine, gotFolder, engine, folder)
	}
}

func TestOasisVoiceBackendUsesStagedEngineAndData(t *testing.T) {
	source, session, tools := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("FLIPKIN_READER_VOZ_OFFLINE", source)
	t.Setenv("PATH", tools)
	if err := os.Mkdir(filepath.Join(source, "espeak-ng-data"), 0700); err != nil {
		t.Fatal(err)
	}
	for path, script := range map[string]string{
		filepath.Join(tools, "pactl"):  "echo '1 bluez_sink.example.a2dp_sink module IDLE'",
		filepath.Join(tools, "paplay"): "read -r line && [ \"$line\" = teste ]",
		filepath.Join(source, "espeak-ng"): `[ "$1" = "--path=${0%/*}" ] && [ -d "${0%/*}/espeak-ng-data" ] || exit 1
[ "$2" = "--version" ] || echo teste`,
	} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	voice := oasisVoiceBackend(session)
	ctx := context.Background()
	if voice == nil {
		t.Fatal("voz indisponível")
	}
	if err := voice.ready(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(source, filepath.Join(t.TempDir(), "desmontado")); err != nil {
		t.Fatal(err)
	}
	if err := voice.speak(ctx, "teste", "pt-br"); err != nil {
		t.Fatal(err)
	}
}
