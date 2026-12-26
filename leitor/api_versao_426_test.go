package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// O mesmo teste roda no build local e com -ldflags=-X do pacote.
func TestVersaoBuildEAtualizacaoNoLote(t *testing.T) {
	testProgressClocks(t, "", checkVersaoBuildEAtualizacaoNoLote)
}

func checkVersaoBuildEAtualizacaoNoLote(t *testing.T, clock progressClockCase) {
	if !regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,3}$`).MatchString(readerVersion) {
		t.Fatal("versão não comparável pelo servidor")
	}
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "teste", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("X-FK-Cliente") != "wing" || req.Header.Get("X-FK-Plugin") != readerVersion {
			t.Error("cabeçalhos do build ausentes ou incorretos")
		}
		switch req.URL.Path {
		case "/aparelho/verificar":
			fmt.Fprintf(w, `{"hora_servidor":"2026-12-23T19:05:00Z","aparelho_id":%q}`, device.DeviceID)
		case "/lote":
			w.WriteHeader(http.StatusUpgradeRequired)
		default:
			t.Error("sincronização continuou após 426", req.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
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
	if err := client.queue.store("md5p:"+strings.Repeat("a", 32), 2300, time.Now()); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(client.queue.filename)
	if err != nil {
		t.Fatal(err)
	}
	clock.startSend()
	wantQueue := clock.expectedQueue(t, before, time.Date(2026, 12, 23, 19, 5, 0, 0, time.UTC))
	ctx := context.Background()
	result, moves, err := client.sendManual(ctx, &shelf{})
	if !errors.Is(err, errUpdateReader) || len(moves) != 0 {
		t.Fatal("426 não interrompeu o lote", err)
	}
	for lang, phrase := range map[string]string{"pt": "continuar lendo", "en": "keep reading", "es": "seguir leyendo"} {
		r := reader{integrationSync: client, labels: translations[lang], reading: true, current: 6, settings: settingsSyncing, manualSyncBack: settingsAutoSync}
		if e := r.finishManualSync(ctx, manualSyncResult{client: client, result: result, err: err}, false); e != nil {
			t.Fatal(e)
		}
		if !r.updateRequired || r.settings != settingsUpdate || !strings.Contains(r.updateMessage(), phrase) || !r.reading || r.current != 6 {
			t.Fatalf("aviso ou leitura incorretos em %s", lang)
		}
	}
	if cur, err := loadPairedDevice(state); err != nil || !cur.samePairing(device) {
		t.Fatal("426 alterou o pareamento", err)
	}
	if after, err := os.ReadFile(client.queue.filename); err != nil || !bytes.Equal(wantQueue, after) {
		t.Fatal("426 alterou a fila de progresso", err)
	}
}
