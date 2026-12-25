package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPareamentoConcluiSemToqueDepoisDaConfirmacao(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var exchanges atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		reply := map[string]any{"hora_servidor": time.Now().UTC()}
		switch req.URL.Path {
		case "/pareamento/iniciar":
			reply["codigo"], reply["segredo_espera"] = "ACDE2345", strings.Repeat("a", 64)
			reply["expira_em"] = time.Now().UTC().Add(time.Minute)
		case "/pareamento/trocar":
			reply["situacao"] = "aguardando"
			if exchanges.Add(1) == 2 {
				reply["situacao"] = "pareado"
				reply["token"], reply["segredo_chave"], reply["conta_ref"] = "fkd_teste", strings.Repeat("b", 64), "c_0123456789abcdef"
			}
		default:
			t.Errorf("rota inesperada: %s", req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(reply)
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "K7MQ3TW4XA"}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{panel: &testDisplay{}, style: style, labels: translations["pt"], settings: settingsAutoSync,
		network:         &deviceNetwork{state: [2]int{1, 1}, connected: 1},
		integrationSync: &integrationSync{device: device, api: api, statePath: state}}
	complete := func() {
		t.Helper()
		select {
		case result := <-r.pairingWork:
			if err := r.completeReaderPairing(ctx, result, false); err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("a consulta do pareamento não terminou")
		}
	}
	if err := r.startReaderPairing(ctx); err != nil {
		t.Fatal(err)
	}
	complete()
	if err := r.tickReaderPairing(ctx, r.pairing.nextCheck, false); err != nil || r.pairingWork != nil {
		t.Fatal("o Reader iniciou a troca com a tela suspensa")
	}
	for range 2 {
		if err := r.tickReaderPairing(ctx, r.pairing.nextCheck, true); err != nil {
			t.Fatal(err)
		}
		complete()
	}
	persisted, err := loadPairedDevice(state)
	if err != nil || persisted.Token != "fkd_teste" || r.settings != settingsAutoSync || !r.pairingWakeAt(true).IsZero() {
		t.Fatalf("a confirmação deveria salvar o vínculo e encerrar as consultas: %v", err)
	}
}

func TestPareamentoExpiraSemToqueERetiraCodigo(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	display := &testDisplay{}
	expiry := time.Now().Add(time.Minute)
	r := &reader{
		style: style, labels: translations["pt"], settings: settingsPairing, panel: display,
		pairing: pairingForm{request: pairingRequest{Code: "ABCD1234", WaitSecret: "temporario"}, expires: expiry, name: "Reader de exemplo"},
	}
	valid := r.pairCanvas(image.Rectangle{})
	if err := r.expirePairing(context.Background(), expiry.Add(-time.Millisecond), true); err != nil || r.pairing.expired {
		t.Fatalf("o código sumiu antes do prazo: %v", err)
	}
	if err := r.expirePairing(context.Background(), expiry, true); err != nil {
		t.Fatal(err)
	}
	expired := r.pairCanvas(image.Rectangle{})
	cell := image.Rect(116, 484, 228, 636)
	if !r.pairing.expired || r.pairing.request.Code != "" || r.pairing.request.WaitSecret != "" ||
		len(display.renders) != 1 || bytes.Equal(valid.SubImage(cell).(*image.Gray).Pix, expired.SubImage(cell).(*image.Gray).Pix) {
		t.Fatal("o prazo deve redesenhar a tela e remover o código e o segredo expirados")
	}
	if pairingDeviceName(pairedDevice{Name: "Reader da Família"}) != "Reader da Família" ||
		pairingDeviceName(pairedDevice{Name: "Wing"}) != readerProductName ||
		pairingDeviceName(pairedDevice{Name: "FlipKin Wing"}) != readerProductName {
		t.Fatal("o nome personalizado ou o nome padrão aprovado foi perdido")
	}
}
