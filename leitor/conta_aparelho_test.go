package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestContaGuardaDataEZeroDeLivrosConfirmados(t *testing.T) {
	state := filepath.Join(t.TempDir(), "aparelho.json")
	device := pairedDevice{DeviceID: "K7MQ3TW4XA", Account: "c_1234567890abcdef", Token: "fkd_teste"}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client := integrationSync{device: device, statePath: state}
	first := time.Date(2026, 12, 17, 20, 5, 0, 0, time.UTC)
	zero := 0
	if err := client.saveAccountSync(first, &zero, nil); err != nil {
		t.Fatal(err)
	}
	worker := integrationSync{device: device, statePath: state}
	if err := worker.saveAccountSync(first.Add(time.Minute), nil, nil); err != nil {
		t.Fatal(err)
	}
	restored, err := loadPairedDevice(state)
	if err != nil {
		t.Fatal(err)
	}
	if !restored.BooksKnown || restored.SyncedBooks != 0 || restored.LastSyncAt != "2026-12-17T20:06:00Z" {
		t.Fatal("o envio automático deve avançar a data e preservar a contagem confirmada de zero livros")
	}
	if err := client.updatePetCache(filepath.Join(filepath.Dir(state), "pet.json"), petCache{}); err != nil {
		t.Fatalf("atualizar o horário não deve invalidar a sessão usada na tela de descanso: %v", err)
	}
	if err := storePairedDevice(state, pairedDevice{DeviceID: device.DeviceID}); err != nil {
		t.Fatal(err)
	}
	if err := worker.saveAccountSync(first.Add(2*time.Minute), &zero, nil); err != errDeviceStateChanged {
		t.Fatalf("uma sessão de outro pareamento não deve restaurar a conta: %v", err)
	}
}

func TestDesconectarReaderPreservaFilaEPosicao(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		status int
		body   map[string]any
	}{
		{"servidor confirma", http.StatusOK, map[string]any{"revogado": true}},
		{"sessão foi revogada", http.StatusUnauthorized, map[string]any{"erro": "token_invalido"}},
		{"serviço indisponível", http.StatusServiceUnavailable, map[string]any{"erro": "indisponivel"}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			dir := t.TempDir()
			state := filepath.Join(dir, "aparelho.json")
			device := pairedDevice{DeviceID: "K7MQ3TW4XA", Account: "c_1234567890abcdef", Token: "fkd_teste", BookSecret: strings.Repeat("a", 64)}
			if err := storePairedDevice(state, device); err != nil {
				t.Fatal(err)
			}
			queue, anchor := filepath.Join(dir, "fila-"+device.DeviceID+".json"), filepath.Join(dir, "posicao.json")
			for _, file := range []string{queue, anchor} {
				if err := os.WriteFile(file, []byte("estado local"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				if request.Method != http.MethodPost || request.URL.Path != "/v1/aparelho/desparear" ||
					request.Header.Get("Authorization") != "Bearer "+device.Token {
					t.Error("requisição de desconexão inválida")
				}
				body := map[string]any{"hora_servidor": "2026-12-17T20:06:00Z"}
				for key, value := range scenario.body {
					body[key] = value
				}
				w.WriteHeader(scenario.status)
				_ = json.NewEncoder(w).Encode(body)
			}))
			defer server.Close()
			api, err := newDeviceAPI(server.URL + "/v1")
			if err != nil {
				t.Fatal(err)
			}
			api.client.Transport = server.Client().Transport
			client := integrationSync{device: device, statePath: state, api: api, workGate: make(chan struct{}, 1)}
			result := client.disconnectAccount(context.Background())
			if result.localErr != nil || (result.remoteErr != nil) != (scenario.status == http.StatusServiceUnavailable) {
				t.Fatalf("desconexão inesperada: local=%v remoto=%v", result.localErr, result.remoteErr)
			}
			got, err := loadPairedDevice(state)
			want := pairedDevice{DeviceID: device.DeviceID}
			if scenario.status == http.StatusServiceUnavailable {
				want = device
			}
			if err != nil || got != want || result.after != got {
				t.Fatalf("estado local de desconexão inválido: %v", err)
			}
			for _, file := range []string{queue, anchor} {
				data, err := os.ReadFile(file)
				if err != nil || string(data) != "estado local" {
					t.Fatal("a posição ou a fila foi alterada pela desconexão")
				}
			}
		})
	}
}

func TestAvisoDeSincronizacaoExplicaRegistrosPendentes(t *testing.T) {
	labels := translations["pt"]
	got := syncReadingNotice(labels, syncResult{pending: 2})
	want := "2 registros de leitura aguardam sincronização. Seu progresso está salvo no FlipKin Reader."
	if got != want {
		t.Errorf("aviso dos registros pendentes = %q, esperado %q", got, want)
	}
	got = syncReadingNotice(labels, syncResult{confirmed: 1, pending: 1, rejected: 2})
	want = "1 registro sincronizado. 1 registro de leitura aguarda sincronização. Registros recusados pelo FlipKin: 2."
	if got != want {
		t.Errorf("aviso dos registros mistos = %q, esperado %q", got, want)
	}
}

func TestPerfilAtualizaVinculoAntigoPreservandoHistorico(t *testing.T) {
	state := filepath.Join(t.TempDir(), "estado.json")
	pairing := pairedDevice{DeviceID: "K7MQ3TW4XA", Account: "c_1234567890abcdef", Token: "fkd_teste"}
	current := pairing
	current.BooksKnown, current.SyncedBooks = true, 1
	current.LastSyncAt = "2026-12-17T19:30:49Z"
	if err := storePairedDevice(state, current); err != nil {
		t.Fatal(err)
	}
	client := integrationSync{statePath: state, device: pairing}
	result := accountProfileResult{
		pairing: pairing,
		profile: accountProfile{
			DisplayName: " Nome de exibição ",
			PairedAt:    time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC),
		},
	}
	if err := client.saveAccountProfile(result); err != nil {
		t.Fatal(err)
	}
	current.DisplayName, current.PairedAt = "Nome de exibição", "2026-12-14T12:00:00Z"
	if client.device != current {
		t.Fatal("atualizar o perfil alterou outros dados do vínculo")
	}
	if err := storePairedDevice(state, pairedDevice{DeviceID: pairing.DeviceID}); err != nil {
		t.Fatal(err)
	}
	if err := client.saveAccountProfile(result); err != errDeviceStateChanged {
		t.Fatalf("a resposta de um vínculo anterior não deve ser gravada: %v", err)
	}
}

func TestFilaDaContaExplicaPendenciasSemCortarOTexto(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	available := right - margin - 124
	for _, language := range []string{"pt", "en", "es"} {
		for _, counts := range [][2]int{{0, 0}, {1, 1}, {2, 2}, {5, 2}, {10000, 981}} {
			r := reader{labels: translations[language], accountPendingKnown: true, accountPending: counts[0], accountPendingReview: counts[1]}
			title, detail := r.accountQueueText()
			if title == "" || (counts[1] > 0 && detail == "") {
				t.Errorf("%s: fila %v sem a explicação esperada", language, counts)
			}
			if measure(style.ui, title) > available || measure(style.settingsDetail, detail) > available {
				t.Errorf("%s: fila %v fora da margem: %q / %q", language, counts, title, detail)
			}
		}
	}
}
