package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func protectedExitInputs(t *testing.T) (release, checkReleased func()) {
	t.Helper()
	input := func() *os.File {
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { w.Close() })
		return r
	}
	touch, keys := input(), input()
	release = startOasisInputs([]device{{file: touch, touch: &touchInfo{}}, {file: keys, pageKeys: true}}, make(chan inputEvent))
	t.Cleanup(release) // runOasis also defers release on every exit path.
	return release, func() {
		t.Helper()
		for name, file := range map[string]*os.File{"toque": touch, "botões": keys} {
			if _, err := file.Stat(); !errors.Is(err, os.ErrClosed) {
				t.Errorf("%s ainda reservado antes de sincronizar: %v", name, err)
			}
		}
	}
}

func TestProtectedExitSync(t *testing.T) {
	for _, tc := range []string{"online", "offline", "desativado", "legado sem vínculo", "outra conta", "cota", "troca de conta", "sem confirmação", "manual em andamento", "atualização obrigatória"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			state := filepath.Join(dir, "estado.json")
			device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "fkd_teste", BookSecret: strings.Repeat("a", 64)}
			if err := storePairedDevice(state, device); err != nil {
				t.Fatal(err)
			}
			var calls, batches atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				calls.Add(1)
				reply := map[string]any{"hora_servidor": "2026-12-23T19:05:00Z"}
				switch req.URL.Path {
				case "/aparelho/verificar":
					reply["aparelho_id"] = device.DeviceID
				case "/lote":
					batches.Add(1)
					var lot batchPayload
					var record progressRecord
					if json.NewDecoder(req.Body).Decode(&lot) != nil || len(lot.Records) != 1 || json.Unmarshal(lot.Records[0], &record) != nil || record.ID == "" {
						t.Error("lote inesperado")
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if tc == "sem confirmação" {
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					reply["resultados"] = []recordReview{{ID: record.ID, Status: "aplicado"}}
				case "/vinculos/resumo":
					reply["lista"] = "igual"
				case "/pet":
					reply["versao"], reply["sem_pet"], reply["png_bytes"] = "sem_pet", true, 0
				default:
					t.Errorf("rota inesperada %s", req.URL.Path)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				json.NewEncoder(w).Encode(reply)
			}))
			defer server.Close()
			api, err := newDeviceAPI(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			api.client.Transport = server.Client().Transport
			client, err := newIntegrationSync(api, state)
			if err != nil {
				t.Fatal(err)
			}
			volume := "md5p:" + strings.Repeat("b", 32)
			if err := client.queue.store(volume, 2000, time.Now().UTC()); err != nil {
				t.Fatal(err)
			}
			wireKey, err := integrationBookKey(volume, device.BookSecret)
			if err != nil {
				t.Fatal(err)
			}
			client.replaceEditionLinks(map[string]bool{wireKey: true}, map[string]string{wireKey: "ficha"})
			release, checkReleased := protectedExitInputs(t)
			app := &reader{data: dir, integrationSync: client, updateRequired: tc == "atualização obrigatória",
				labels: translations["pt"], shelf: &shelf{dir: dir, data: dir},
				network: &deviceNetwork{
					read: func(context.Context, networkRadio) (int, error) {
						checkReleased()
						return 1, nil
					},
					connection: func(context.Context) (bool, error) { return tc != "offline", nil },
				}}
			if tc != "desativado" {
				if err := app.setAutoSync(true); err != nil {
					t.Fatal(err)
				}
			}
			ctx := context.Background()
			switch tc {
			case "legado sem vínculo":
				if err := saveReaderPreferences(dir, readerPreferences{AutoSync: true, Reading: defaultReaderProfile}); err != nil {
					t.Fatal(err)
				}
				app.autoSync = true
			case "outra conta":
				if err := saveReaderPreferences(dir, readerPreferences{
					AutoSync:        true,
					AutoSyncAccount: "c_9999999999999999",
					AutoSyncDevice:  device.DeviceID,
					Reading:         defaultReaderProfile,
				}); err != nil {
					t.Fatal(err)
				}
				app.autoSync = true
			case "cota":
				client.quotaUntil = time.Now().Add(time.Hour)
			case "troca de conta":
				client.device.Token = "fkd_anterior"
			case "manual em andamento":
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 30*time.Millisecond)
				defer cancel()
				app.manualSync = make(chan manualSyncResult)
				app.manualSyncCancel = checkReleased
			}
			var rest restSync
			rest.syncBeforeProtectedExit(ctx, app, release)
			checkReleased()
			if tc == "manual em andamento" && !app.manualSyncCancelled {
				t.Error("sincronização manual não cancelada ao esgotar o prazo")
			}
			stored, err := loadPairedDevice(state)
			if err != nil {
				t.Fatal(err)
			}
			success := tc == "online"
			if client.pendingAutoProgress() == success || (stored.LastSyncAt != "") != success {
				t.Fatalf("fila ou histórico após encerramento incorretos, chamadas=%d, lotes=%d", calls.Load(), batches.Load())
			}
			if success {
				before := calls.Load()
				rest.syncBeforeProtectedExit(ctx, app, release)
				if batches.Load() != 1 || calls.Load() != before {
					t.Error("envio ausente ou repetido com a fila vazia")
				}
			} else if tc == "sem confirmação" {
				if batches.Load() == 0 {
					t.Error("o envio não foi tentado")
				}
			} else if calls.Load() != 0 {
				t.Error("envio indevido")
			}
		})
	}
}
