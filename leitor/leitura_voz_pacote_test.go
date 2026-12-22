package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestVozTemporariaIndependeDoVolumeUSB(t *testing.T) {
	source, session := t.TempDir(), t.TempDir()
	dict := filepath.Join("espeak-ng-data", "lang", "pt")
	if err := os.MkdirAll(filepath.Join(source, filepath.Dir(dict)), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"espeak-ng", dict, "extra"} {
		if err := os.WriteFile(filepath.Join(source, name), []byte(name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	copyDir, err := stageVoiceBundle(context.Background(), source, session)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(source, filepath.Join(t.TempDir(), "desmontado")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"espeak-ng", dict} {
		path := filepath.Join(copyDir, name)
		if b, err := os.ReadFile(path); err != nil || string(b) != name {
			t.Fatalf("cópia de %s: %q, %v", name, b, err)
		}
		info, err := os.Stat(path)
		if err != nil || (info.Mode().Perm()&0111 != 0) != (name == "espeak-ng") {
			t.Fatalf("permissões de %s: %v, %v", name, info, err)
		}
	}
	if _, err := os.Stat(filepath.Join(copyDir, "extra")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("copiou arquivos fora do pacote de voz")
	}
}

func TestVozTemporariaRecusaPacoteInvalido(t *testing.T) {
	for _, scenario := range []string{"cancelado", "link", "link-no-motor", "grande", "incompleto", "sem-execucao"} {
		t.Run(scenario, func(t *testing.T) {
			source, session := t.TempDir(), t.TempDir()
			engine := filepath.Join(source, "espeak-ng")
			data := filepath.Join(source, "espeak-ng-data")
			if err := os.WriteFile(engine, []byte("motor"), 0700); err != nil {
				t.Fatal(err)
			}
			if scenario != "incompleto" {
				if err := os.Mkdir(data, 0700); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var err error
			switch scenario {
			case "cancelado":
				cancel()
			case "link":
				err = os.Symlink(engine, filepath.Join(data, "link"))
			case "link-no-motor":
				if err := os.Rename(engine, engine+"-orig"); err != nil {
					t.Fatal(err)
				}
				err = os.Symlink("espeak-ng-orig", engine)
			case "grande":
				err = os.Truncate(engine, (32<<20)+1)
			case "sem-execucao":
				err = os.Chmod(engine, 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			if dir, err := stageVoiceBundle(ctx, source, session); err == nil || dir != "" {
				t.Fatalf("pacote inválido disponível em %q", dir)
			}
			if files, err := os.ReadDir(session); err != nil || len(files) != 0 {
				t.Fatalf("cópia parcial: %v, %v", files, err)
			}
		})
	}
}
