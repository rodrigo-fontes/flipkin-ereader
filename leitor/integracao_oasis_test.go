package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigracaoOasisPreservaPareamentoEFila(t *testing.T) {
	root := t.TempDir()
	legacy := filepath.Join(root, "usb", "integracao")
	private := filepath.Join(root, "interno", "integracao")
	state := pairedDevice{
		DeviceID: "ACDEFGHJK7", Token: "fkd_teste",
		BookSecret: strings.Repeat("ab", 32), Account: "c_0123456789abcdef",
	}
	if err := storePairedDevice(filepath.Join(legacy, integrationState), state); err != nil {
		t.Fatal(err)
	}
	queue := "fila-" + state.DeviceID + ".json"
	oldQueue := "fila-" + state.Account + "-" + state.DeviceID + ".json"
	pet := filepath.Base(petCachePath(integrationState, state))
	for _, name := range []string{queue, oldQueue, pet, "documento.txt"} {
		if err := os.WriteFile(filepath.Join(legacy, name), []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}

	if err := migrateOasisIntegration(legacy, private); err != nil {
		t.Fatal(err)
	}
	if err := migrateOasisIntegration(legacy, private); err != nil {
		t.Fatalf("segunda abertura: %v", err)
	}
	device, err := loadPairedDevice(filepath.Join(private, integrationState))
	if err != nil || device != state {
		t.Fatalf("o pareamento não foi preservado: %v", err)
	}
	for _, name := range []string{integrationState, queue, oldQueue, pet} {
		if _, err := os.Stat(filepath.Join(legacy, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("o arquivo ainda está no USB: %s", name)
		}
		info, err := os.Stat(filepath.Join(private, name))
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("o arquivo não está privado: %s (%v)", name, err)
		}
		if name != integrationState {
			data, err := os.ReadFile(filepath.Join(private, name))
			if err != nil || string(data) != name {
				t.Fatalf("o conteúdo de %s mudou", name)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(legacy, "documento.txt")); err != nil {
		t.Fatalf("arquivo alheio à migração deve permanecer no USB: %v", err)
	}
}

func TestMigracaoOasisRetomaCopiaERecusaConflito(t *testing.T) {
	for _, name := range []string{"cópia idêntica", "estados divergentes"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			legacy, private := filepath.Join(root, "usb"), filepath.Join(root, "interno")
			state := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste"}
			if err := storePairedDevice(filepath.Join(legacy, integrationState), state); err != nil {
				t.Fatal(err)
			}
			expected := state
			if name == "estados divergentes" {
				expected.Token = "fkd_novo"
			}
			if err := storePairedDevice(filepath.Join(private, integrationState), expected); err != nil {
				t.Fatal(err)
			}
			err := migrateOasisIntegration(legacy, private)
			_, usbErr := os.Stat(filepath.Join(legacy, integrationState))
			if name == "cópia idêntica" {
				if err != nil || !errors.Is(usbErr, os.ErrNotExist) {
					t.Fatalf("a migração não retomou a limpeza: %v, %v", err, usbErr)
				}
			} else if err == nil || usbErr != nil {
				t.Fatalf("um conflito deve conservar o estado anterior: %v, %v", err, usbErr)
			}
			current, err := loadPairedDevice(filepath.Join(private, integrationState))
			if err != nil || current != expected {
				t.Fatalf("o estado privado foi alterado: %v", err)
			}
		})
	}
}
