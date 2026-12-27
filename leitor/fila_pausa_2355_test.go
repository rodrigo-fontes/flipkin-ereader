package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSyncPausadoPreservaFilaEPareamento(t *testing.T) {
	for _, code := range []string{"pausado_pelo_plano", "conta_pausada"} {
		testProgressClocks(t, code+"/", func(t *testing.T, clock progressClockCase) {
			dir := t.TempDir()
			state := filepath.Join(dir, "estado.json")
			device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "fkd_teste", BookSecret: strings.Repeat("a", 64)}
			if err := storePairedDevice(state, device); err != nil {
				t.Fatal(err)
			}
			var blockedAt atomic.Value
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				blocked := blockedAt.Load()
				if req.URL.Path == blocked {
					w.WriteHeader(http.StatusForbidden)
					fmt.Fprintf(w, `{"erro":%q}`, code)
					return
				}
				if req.URL.Path == "/aparelho/desparear" {
					fmt.Fprint(w, `{"hora_servidor":"2026-12-23T19:05:00Z","revogado":true}`)
					return
				}
				if req.URL.Path != "/aparelho/verificar" {
					t.Errorf("sincronização prosseguiu em %s após bloqueio em %s", req.URL.Path, blocked)
					w.WriteHeader(http.StatusInternalServerError)
					return
				}
				fmt.Fprintf(w, `{"hora_servidor":"2026-12-23T19:05:00Z","aparelho_id":%q}`, device.DeviceID)
			}))
			defer server.Close()
			api, err := newDeviceAPI(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			api.client.Transport = server.Client().Transport
			sync, err := newIntegrationSync(api, state)
			if err != nil {
				t.Fatal(err)
			}
			volume := "md5p:" + strings.Repeat("b", 32)
			if err := sync.queue.store(volume, 2000, time.Date(2026, 12, 23, 19, 0, 0, 0, time.UTC)); err != nil {
				t.Fatal(err)
			}
			queueFile := sync.queue.filename
			before, err := os.ReadFile(queueFile)
			if err != nil {
				t.Fatal(err)
			}
			clock.startSend()
			wantQueue := clock.expectedQueue(t, before, time.Date(2026, 12, 23, 19, 5, 0, 0, time.UTC))
			// A consulta da ficha já foi feita antes; o lote vai direto ao servidor.
			wireKey, err := integrationBookKey(volume, device.BookSecret)
			if err != nil {
				t.Fatal(err)
			}
			sync.replaceEditionLinks(map[string]bool{wireKey: true}, map[string]string{wireKey: "ficha"})
			// Uma recusa inesperada de controle não confirma vínculo nem revogação.
			blockedAt.Store("/aparelho/verificar")
			if _, err := sync.prepareSend(context.Background()); !errors.Is(err, deviceHTTPError(http.StatusForbidden)) {
				t.Errorf("verificar: %v", err)
			}
			blockedAt.Store("/aparelho/desparear")
			refused := sync.disconnectAccount(context.Background())
			if !errors.Is(refused.remoteErr, deviceHTTPError(http.StatusForbidden)) || !refused.after.samePairing(device) {
				t.Errorf("desparear sem confirmação: %v", refused.remoteErr)
			}
			blockedAt.Store("/lote")
			result, moves, err := sync.sendManual(context.Background(), &shelf{})
			if !errors.Is(err, errDevicePaused) || errors.Is(err, errDeviceToken) || len(moves) != 0 {
				t.Fatalf("lote retornou erro ou alterações indevidas: %v %v", err, moves)
			}
			r := &reader{integrationSync: sync, labels: translations["pt"], settings: settingsAutoSync, manualSyncBack: settingsAutoSync}
			if err := r.finishManualSync(context.Background(), manualSyncResult{client: sync, result: result, err: err}, false); err != nil ||
				!strings.Contains(r.settingsNotice, "A sincronização está pausada") {
				t.Fatalf("aviso da pausa: %q (%v)", r.settingsNotice, err)
			}
			got, err := loadPairedDevice(state)
			if err != nil || !got.samePairing(device) || got.Revoked {
				t.Fatalf("a pausa alterou o pareamento: %+v (%v)", got, err)
			}
			after, err := os.ReadFile(queueFile)
			if err != nil || !bytes.Equal(after, wantQueue) {
				t.Fatalf("a pausa alterou a fila: %v", err)
			}
			// A pausa do lote não impede novas consultas nem o despareamento confirmado.
			if status, err := sync.prepareSend(context.Background()); err != nil || status.DeviceID != device.DeviceID {
				t.Fatalf("verificar durante a pausa: %v", err)
			}
			disconnected := sync.disconnectAccount(context.Background())
			if disconnected.localErr != nil || disconnected.remoteErr != nil || disconnected.after.Token != "" {
				t.Fatalf("desparear durante a pausa: %v %v", disconnected.localErr, disconnected.remoteErr)
			}
			if after, err := os.ReadFile(queueFile); err != nil || !bytes.Equal(after, wantQueue) {
				t.Fatalf("a desconexão alterou a fila: %v", err)
			}
		})
	}
}

func TestCompactacaoPreservaAmostrasEDivisoesDoProgresso(t *testing.T) {
	const device = "ACDEFGHJK7"
	const account = "c_1234567890abcdef"
	path := filepath.Join(t.TempDir(), "fila.json")
	queue := offlineQueue{Format: offlineQueueFormat, Account: account, Device: device,
		LastCapture: map[string]readingProgress{"a": 1900}, ProgressLinks: make(map[uint64]string)}
	original := make(map[uint64]json.RawMessage)
	day := time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
	add := func(book, link string, progress readingProgress, date time.Time, uncertain, known bool) {
		t.Helper()
		queue.LastSequence++
		rec := newProgressRecord(device, queue.LastSequence, book, progress, date)
		rec.ClockUncertain = uncertain
		raw, err := json.Marshal(rec)
		if err != nil {
			t.Fatal(err)
		}
		queue.Records = append(queue.Records, raw)
		original[queue.LastSequence] = raw
		if known {
			queue.ProgressLinks[queue.LastSequence] = link
		}
	}
	add("a", "", 100, day, false, true)                     // 1 primeiro antes do vínculo
	add("b", "B", 200, day, false, true)                    // 2 outro livro
	add("a", "", 900, day, false, true)                     // 3 maior antes do vínculo
	add("a", "", 700, day, false, true)                     // 4 intermediário
	add("a", "", 500, day, false, true)                     // 5 último antes do vínculo
	add("a", "A", 600, day, false, true)                    // 6 primeiro após vínculo
	add("a", "A", 1500, day, false, true)                   // 7 maior após vínculo
	add("a", "A", 1100, day, false, true)                   // 8 intermediário
	add("a", "A", 1000, day, false, true)                   // 9 último do dia confiável
	add("a", "A", 1200, day, true, true)                    // 10 relógio incerto
	add("a", "A", 1300, day.Add(24*time.Hour), false, true) // 11 outro dia
	add("a", "", 1400, day.Add(24*time.Hour), false, true)  // 12 desvinculado
	add("a", "A", 1500, day.Add(24*time.Hour), false, true) // 13 revinculado
	add("a", "", 1600, day.Add(24*time.Hour), false, false) // 14 legado sem fase
	add("a", "A", 1900, day.Add(24*time.Hour), false, true) // 15 marcador depois do legado
	queue.LastSequence++
	note := noteRecord{ID: fmt.Sprintf("%s-%06d", device, queue.LastSequence), Type: "nota", BookKey: "a", Created: day, Comment: "Nota intacta"}
	pos := readingProgress(100)
	note.Position = &pos
	noteRaw, err := json.Marshal(note)
	if err != nil {
		t.Fatal(err)
	}
	queue.Records = append(queue.Records, noteRaw)
	original[queue.LastSequence] = noteRaw
	// O dia vira à meia-noite local. A posição das 23h59 e a primeira
	// do dia seguinte sumiriam se a divisão ocorresse às 21h (00h UTC).
	local := time.FixedZone("UTC-3", -3*60*60)
	evening := time.Date(2026, 12, 23, 20, 0, 0, 0, local)
	for i, minutes := range []int{0, 90, 239, 240, 250} {
		add("d", "D", readingProgress(100+i), evening.Add(time.Duration(minutes)*time.Minute), false, true)
	}
	for i := 0; len(queue.Records) < offlineCompactAt; i++ {
		add("c", "C", readingProgress(i), day, false, true)
	}
	oldZone := time.Local
	time.Local = local
	t.Cleanup(func() { time.Local = oldZone })
	if err := storeOfflineQueue(path, queue); err != nil {
		t.Fatal(err)
	}
	restored, items, err := loadOfflineQueue(path, account)
	if err != nil {
		t.Fatal(err)
	}
	want := []uint64{1, 2, 3, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15, 16, 17, 19, 20, 21, 22, uint64(offlineCompactAt)}
	got := make([]uint64, 0, len(items))
	for _, item := range items {
		got = append(got, item.sequence)
		if !bytes.Equal(item.raw, original[item.sequence]) {
			t.Fatalf("mudou o registro %d no arquivo", item.sequence)
		}
	}
	if !slices.Equal(got, want) || restored.LastSequence != uint64(offlineCompactAt) ||
		restored.LastCapture["a"] != 1900 || len(restored.ProgressLinks) != len(want)-2 {
		t.Fatalf("fila compactada: registros %v, seq_max %d, fases %d", got, restored.LastSequence, len(restored.ProgressLinks))
	}
}
