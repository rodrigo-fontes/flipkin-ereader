package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSessaoOfflineRecuperaDiaEDeduplicaReenvio(t *testing.T) {
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "fkd_teste", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	wantStart := time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC)
	key := "k1:" + strings.Repeat("a", 32)
	other := "k1:" + strings.Repeat("b", 32)
	path := readingSessionsPath(state, device)
	if err := storePendingReadingSessions(path, []pendingReadingSession{
		{ID: "mesmo-boot", BookKey: key, LinkRef: "vinculo", BootID: "boot-offline", FromBoot: 5 * time.Minute, ToBoot: 7 * time.Minute, ClockUncertain: true, ReadingActivity: true},
		{ID: "boot-sem-ancora", BookKey: key, LinkRef: "vinculo", BootID: "boot-anterior", FromBoot: 5 * time.Minute, ToBoot: 7 * time.Minute, ClockUncertain: true, ReadingActivity: true},
		{ID: "abertura-legada", BookKey: key, LinkRef: "vinculo", Started: wantStart, Ended: wantStart.Add(2 * time.Minute)},
		{ID: "outro-vinculo", BookKey: other, LinkRef: "vinculo-antigo", Started: wantStart, Ended: wantStart.Add(time.Minute)},
	}); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	ids := make(chan string, 2)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var body struct {
			ID      string                 `json:"lote_id"`
			Records []readingSessionRecord `json:"registros"`
		}
		if req.URL.Path != "/lote" || json.NewDecoder(req.Body).Decode(&body) != nil || len(body.Records) != 1 {
			t.Error("lote de sessão não respeitou os vínculos ou o relógio")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		record := body.Records[0]
		if record.Type != "sessao" || record.Key != key || !record.Start.Equal(wantStart) ||
			!record.End.Equal(wantStart.Add(2*time.Minute)) || body.ID != device.DeviceID+"-b-"+strings.TrimPrefix(record.ID, device.DeviceID+"-") {
			t.Errorf("sessão fora do contrato: %+v", record)
		}
		select {
		case ids <- record.ID:
		default:
			t.Error("envio excedente")
		}
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintf(w, `{"hora_servidor":"2026-12-23T19:00:00Z","resultados":[{"id":%q,"situacao":"ja_aplicado"}]}`, record.ID)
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
	ctx := context.Background()
	var result syncResult
	client.replaceEditionLinks(map[string]bool{key: true, other: false}, map[string]string{key: "vinculo"})
	if err := client.sendReadingSessions(ctx, &result); err != nil || requests.Load() != 0 {
		t.Fatalf("enviou sem referência temporal: %v", err)
	}
	offset := int64(0)
	device.deviceClock = deviceClock{BootID: "boot-offline", Offset: &offset, ServerBoot: wantStart.Add(-5 * time.Minute)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	if err := client.sendReadingSessions(ctx, &result); err == nil {
		t.Fatal("falha simulada deveria ser retornada")
	}
	if err := client.sendReadingSessions(ctx, &result); err != nil || len(ids) != 2 || result.confirmed != 1 {
		t.Fatalf("reenvio: %v", err)
	}
	if first, second := <-ids, <-ids; first == "" || first != second {
		t.Fatal("reenvio mudou o ID da sessão")
	}
	pending, err := loadPendingReadingSessions(path)
	if err != nil || len(pending) != 3 || pending[0].ID != "boot-sem-ancora" || pending[1].ID != "abertura-legada" || pending[2].ID != "outro-vinculo" {
		t.Fatalf("retirou entradas que não foram enviadas: %+v, %v", pending, err)
	}
}
