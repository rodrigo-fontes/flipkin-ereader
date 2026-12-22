package main

import (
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
