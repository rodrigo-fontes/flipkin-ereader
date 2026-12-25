package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPareamentoRecusaDestinoInseguro(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "privado")
	path := filepath.Join(dir, integrationState)
	device := pairedDevice{DeviceID: "ACDEFGHJK7"}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "atalho")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "atalho.json")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	changed := pairedDevice{DeviceID: "ACDEFGHJK8"}
	for _, destination := range []string{link, filepath.Join(alias, integrationState)} {
		if err := storePairedDevice(destination, changed); err == nil {
			t.Error("gravou em caminho com link")
		}
		if _, err := loadPairedDevice(destination); err == nil {
			t.Error("leu através de link")
		}
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("substituiu link no destino")
	}
	if err := os.Chmod(dir, 0777); err != nil {
		t.Fatal(err)
	}
	if err := storePairedDevice(path, changed); err == nil {
		t.Error("gravou em pasta aberta para escrita")
	}
	if _, err := loadPairedDevice(path); err == nil {
		t.Error("leu em pasta aberta para escrita")
	}
	if info, err := os.Stat(dir); err != nil || info.Mode().Perm() != 0777 {
		t.Fatal("restringiu uma pasta arbitrária")
	}
	if err := prepareOasisDirectory(dir); err != nil {
		t.Fatal(err)
	}
	got, err := loadPairedDevice(path)
	if err != nil || got != device {
		t.Fatal("alterou o pareamento original", err)
	}
}
