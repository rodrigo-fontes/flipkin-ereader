package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPareamentoPrivadoLegado(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "privado")
	path := filepath.Join(dir, integrationState)
	if err := storePairedDevice(path, pairedDevice{DeviceID: "ACDEFGHJK7"}); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{path, dir} {
		if err := os.Chmod(file, 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := prepareOasisDirectory(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPairedDevice(path); err != nil {
		t.Fatal(err)
	}
	for file, mode := range map[string]os.FileMode{dir: 0700, path: 0600} {
		info, err := os.Stat(file)
		if err != nil || info.Mode().Perm() != mode {
			t.Fatal("permissões indevidas")
		}
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if _, err := loadPairedDevice(link); err == nil {
		t.Fatal("aceitou link")
	}
}

func TestAtualizacaoObrigatoriaPreservaLeitura(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-FK-Cliente") != "wing" || r.Header.Get("X-FK-Plugin") != readerVersion {
			t.Error("cabeçalhos incorretos")
		}
		w.WriteHeader(http.StatusUpgradeRequired)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	_, err = api.startPairing(context.Background(), "ACDEFGHJK7", "Teste")
	if !errors.Is(err, errUpdateReader) {
		t.Fatal("426 ignorado")
	}
	for _, language := range []string{"pt", "en", "es"} {
		r := reader{reading: true, current: 6, settings: settingsPairing, labels: translations[language]}
		if err := r.completeReaderPairing(context.Background(), readerPairResult{err: err}, false); err != nil {
			t.Fatal(err)
		}
		if r.settings != settingsUpdate || r.current != 6 || !r.reading || r.updateMessage() == "" {
			t.Fatal("aviso ausente ou leitura alterada")
		}
	}
}

func TestExportacaoLimitadaSemHistoricoAntigo(t *testing.T) {
	dir := t.TempDir()
	r := reader{data: filepath.Join(dir, "posicoes"), proofLog: filepath.Join(dir, "legado.log"), labels: translations["pt"]}
	if err := os.WriteFile(r.proofLog, []byte(strings.Repeat("antigo", diagnosticLimit)), 0600); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		r.recordProof("%s", strings.Repeat("x", 100000))
	}
	r.recordProof("reinício")
	r.exportDiagnostics()
	for _, path := range []string{r.proofLog, filepath.Join(dir, "diagnostico-reader.txt")} {
		b, err := os.ReadFile(path)
		if err != nil || len(b) > diagnosticLimit || strings.Contains(string(b), "antigo") || !strings.Contains(string(b), "reinício") {
			t.Fatal("rotação ou exportação incorreta")
		}
	}
}
