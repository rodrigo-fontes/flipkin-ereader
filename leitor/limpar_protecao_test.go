package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A CLI pareia pelo mesmo bloqueio da interface: com limpeza pendente, o token
// novo não é gravado (senão a retomada descartaria o marcador sem apagar nada).
func TestPareamentoPelaCLIBloqueadoPorLimpezaPendente(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		now := time.Now().UTC().Truncate(time.Second)
		data := map[string]any{"hora_servidor": now}
		if strings.HasSuffix(r.URL.Path, "/iniciar") {
			data["codigo"], data["segredo_espera"], data["expira_em"] = "ACDEFGHJ", strings.Repeat("ab", 32), now.Add(10*time.Minute)
		} else {
			data["situacao"], data["token"], data["conta_ref"], data["segredo_chave"] = "pareado", "fkd_novo", "c_2222222222222222", strings.Repeat("cd", 32)
		}
		json.NewEncoder(w).Encode(data)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL + "/functions/v1/aparelho/v1")
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport

	state := filepath.Join(t.TempDir(), "estado.json")
	if err := storePairedDevice(state, pairedDevice{DeviceID: "K7MQ3TW4XA"}); err != nil {
		t.Fatal(err)
	}
	if err := storePendingWipeMarker(filepath.Join(filepath.Dir(state), pendingWipeMarker), pendingWipeState{Pending: true}); err != nil {
		t.Fatal(err)
	}
	err = pairDevice(context.Background(), api, state, "", "FlipKin Reader", strings.NewReader("\n"), io.Discard)
	if !errors.Is(err, errPendingWipeBlocksPairing) {
		t.Errorf("pairDevice com limpeza pendente: %v", err)
	}
	current, err := loadPairedDevice(state)
	if err != nil || current.Token != "" {
		t.Fatalf("token gravado com limpeza pendente: %+v %v", current, err)
	}

	// O marcador pode existir só em posicoes/.
	if err := os.Remove(filepath.Join(filepath.Dir(state), pendingWipeMarker)); err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	if err := storePendingWipeMarker(filepath.Join(data, pendingWipeMarker), pendingWipeState{Pending: true}); err != nil {
		t.Fatal(err)
	}
	err = pairDevice(context.Background(), api, state, data, "FlipKin Reader", strings.NewReader("\n"), io.Discard)
	if !errors.Is(err, errPendingWipeBlocksPairing) {
		t.Fatalf("marcador em posicoes/ ignorado: %v", err)
	}
}

// Sem nenhum marcador gravado, a limpeza não começa: uma exclusão parcial não
// teria como ser retomada.
func TestLimpezaNaoComecaSemMarcador(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignora permissão 0500 de diretório")
	}
	root := t.TempDir()
	data, intDir := filepath.Join(root, "posicoes"), filepath.Join(root, "privado")
	highlight := filepath.Join(data, "grifos", "livro.json")
	for _, dir := range []string{filepath.Dir(highlight), intDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(highlight, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{data, intDir} {
		if err := os.Chmod(dir, 0500); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(dir, 0700)
	}
	if err := wipeDeviceReadingData(data, filepath.Join(intDir, "estado.json")); err == nil {
		t.Error("limpeza sem marcador não relatou erro")
	}
	if _, err := os.Stat(highlight); err != nil {
		t.Fatalf("apagou sem marcador para retomar: %v", err)
	}
}

// Os marcadores só saem depois de a exclusão estar no disco.
func TestLimpezaSincronizaODiscoAntesDeRemoverOsMarcadores(t *testing.T) {
	root := t.TempDir()
	data, state := filepath.Join(root, "posicoes"), filepath.Join(root, "privado", "estado.json")
	record := filepath.Join(data, "meu-ano.json")
	if err := os.MkdirAll(data, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(record, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	original := syncDisks
	defer func() { syncDisks = original }()

	var synced bool
	syncDisks = func() error {
		_, err := os.Stat(record)
		synced = os.IsNotExist(err) && hasPendingWipeMarker(data, state)
		return nil
	}
	if err := wipeDeviceReadingData(data, state); err != nil {
		t.Fatal(err)
	}
	if !synced {
		t.Fatal("o disco não foi sincronizado entre a exclusão e a remoção dos marcadores")
	}

	syncDisks = func() error { return syscall.EIO }
	if err := wipeDeviceReadingData(data, state); !errors.Is(err, syscall.EIO) {
		t.Fatalf("falha de sincronização ignorada: %v", err)
	}
	if !hasPendingWipeMarker(data, state) {
		t.Fatal("marcadores removidos sem a exclusão estar no disco")
	}
}

// Repetir a limpeza com o disco cheio não pode derrubar o marcador que já
// protegia a limpeza anterior.
func TestFalhaAoRegravarOMarcadorPreservaOAnterior(t *testing.T) {
	root := t.TempDir()
	data, state := filepath.Join(root, "posicoes"), filepath.Join(root, "privado", "estado.json")
	if err := writePendingWipeMarker(data, state); err != nil {
		t.Fatal(err)
	}
	original := storeWipeMarker
	defer func() { storeWipeMarker = original }()
	storeWipeMarker = func(string, pendingWipeState) error { return syscall.ENOSPC }
	if err := writePendingWipeMarker(data, state); !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("falha de gravação: %v", err)
	}
	if !hasPendingWipeMarker(data, state) {
		t.Fatal("a falha removeu o marcador anterior")
	}
}
