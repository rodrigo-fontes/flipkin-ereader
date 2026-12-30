package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/image/font/sfnt"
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

func TestPareamentoOrientaCaminhoAtualNosTresIdiomasSemSobreporPasso2(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string][]string{
		"pt": {"Dispositivos FlipKin", "Parear dispositivos", "Gerenciar dispositivos", "Parear outro dispositivo"},
		"en": {"FlipKin Devices", "Pair devices", "Manage devices", "Pair another device"},
		"es": {"Dispositivos FlipKin", "Emparejar dispositivos", "Gestionar dispositivos", "Emparejar otro dispositivo"},
	}
	var glyphBuf sfnt.Buffer
	if missingIdx, err := style.bookFont.GlyphIndex(&glyphBuf, '→'); err != nil || missingIdx != 0 {
		t.Fatalf("esperava que '→' não existisse em Inter-Regular: idx=%d err=%v", missingIdx, err)
	}
	descent := style.detail.Metrics().Descent.Ceil()
	for lang, terms := range expected {
		r := &reader{
			style: style, labels: translations[lang], language: lang, settings: settingsPairing,
			pairing: pairingForm{request: pairingRequest{Code: "ABCD1234"}, expires: time.Now().Add(5 * time.Minute), name: readerProductName},
		}
		text := pairingStepOneText(r.pairingText)
		for _, term := range terms {
			if !strings.Contains(text, term) {
				t.Fatalf("%s: falta %q em %q", lang, term, text)
			}
		}
		for _, ch := range text {
			idx, err := style.bookFont.GlyphIndex(&glyphBuf, ch)
			if err != nil || idx == 0 {
				t.Fatalf("%s: caractere %q (%U) sem glifo em Inter-Regular (idx=%d err=%v)", lang, ch, ch, idx, err)
			}
		}
		rows := wrap(style.detail, text, 1030)
		if len(rows) == 0 || 224+30+(len(rows)-1)*48+descent >= 388 {
			t.Fatalf("%s: passo 1 (%d linhas) invade o passo 2 em y=388", lang, len(rows))
		}
		if canvas := r.pairCanvas(image.Rectangle{}); canvas == nil {
			t.Fatalf("%s: tela de pareamento vazia", lang)
		}
	}
}

func TestPareamentoAdotaFilaPrePareamentoEAtualizaContagemNaConta(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	state := filepath.Join(dir, "estado.json")
	const deviceID = "K7MQ3TW4XA"
	const account = "c_0123456789abcdef"
	device := pairedDevice{DeviceID: deviceID}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	legacyPath := legacyProgressQueuePath(dir, deviceID)
	rec := func(seq uint64, page readingProgress) json.RawMessage {
		raw, err := json.Marshal(newProgressRecord(deviceID, seq, "livro-pre", page, time.Date(2026, 12, 30, 10, int(seq), 0, 0, time.UTC)))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	preQueue := offlineQueue{
		Format:       offlineQueueFormat,
		Device:       deviceID,
		LastSequence: 2,
		Records:      []json.RawMessage{rec(1, 10), rec(2, 25)},
	}
	if err := storeOfflineQueue(legacyPath, preQueue); err != nil {
		t.Fatal(err)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	client := &integrationSync{
		device:    device,
		statePath: state,
		queue:     progressCapture{filename: legacyPath, device: deviceID, statePath: state},
	}
	r := reader{
		panel:           &testDisplay{},
		style:           style,
		labels:          translations["pt"],
		settings:        settingsPairing,
		pairingBack:     settingsAutoSync,
		network:         &deviceNetwork{state: [2]int{1, 1}, connected: 1},
		integrationSync: client,
	}
	result := readerPairResult{
		exchange: pairingExchange{
			Status:     "pareado",
			Token:      "fkd_teste",
			BookSecret: strings.Repeat("b", 64),
			Account:    account,
		},
	}
	if err := r.completeReaderPairing(ctx, result, false); err != nil {
		t.Fatal(err)
	}
	if !r.accountPendingKnown || r.accountPending != 2 {
		t.Fatalf("esperava 2 registros pendentes após parear, veio known=%v count=%d", r.accountPendingKnown, r.accountPending)
	}
	wantPath := accountQueuePath(dir, account, deviceID)
	if client.queue.filename != wantPath || client.queue.account != account {
		t.Fatalf("fila da integração não apontou para a conta: file=%q account=%q", client.queue.filename, client.queue.account)
	}
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("fila pré-pareamento deveria ter sido adotada e removida, stat err=%v", err)
	}
	adopted, items, err := loadOfflineQueue(wantPath, account)
	if err != nil || adopted.Account != account || len(items) != 2 {
		t.Fatalf("fila adotada inválida: err=%v account=%q len=%d", err, adopted.Account, len(items))
	}
	// Reabrir Conta FlipKin continua mostrando os 2 registros.
	r.refreshAccountQueue()
	if !r.accountPendingKnown || r.accountPending != 2 {
		t.Fatalf("ao reabrir a conta esperava 2 registros, veio known=%v count=%d", r.accountPendingKnown, r.accountPending)
	}
}

func TestPareamentoMesclaFilaPrePareamentoComFilaExistenteDaConta(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	state := filepath.Join(dir, "estado.json")
	const deviceID = "K7MQ3TW4XA"
	const account = "c_0123456789abcdef"
	device := pairedDevice{DeviceID: deviceID}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	rec := func(seq uint64, page readingProgress) json.RawMessage {
		raw, err := json.Marshal(newProgressRecord(deviceID, seq, "livro-pre", page, time.Date(2026, 12, 30, 10, int(seq), 0, 0, time.UTC)))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	accountPath := accountQueuePath(dir, account, deviceID)
	if err := storeOfflineQueue(accountPath, offlineQueue{
		Format:       offlineQueueFormat,
		Account:      account,
		Device:       deviceID,
		LastSequence: 1,
		Records:      []json.RawMessage{rec(1, 10)},
	}); err != nil {
		t.Fatal(err)
	}
	legacyPath := legacyProgressQueuePath(dir, deviceID)
	if err := storeOfflineQueue(legacyPath, offlineQueue{
		Format:       offlineQueueFormat,
		Device:       deviceID,
		LastSequence: 2,
		Records:      []json.RawMessage{rec(2, 25)},
	}); err != nil {
		t.Fatal(err)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{
		panel:       &testDisplay{},
		style:       style,
		labels:      translations["pt"],
		settings:    settingsPairing,
		pairingBack: settingsAutoSync,
		network:     &deviceNetwork{state: [2]int{1, 1}, connected: 1},
		integrationSync: &integrationSync{
			device:    device,
			statePath: state,
			queue:     progressCapture{filename: legacyPath, device: deviceID, statePath: state},
		},
	}
	result := readerPairResult{
		exchange: pairingExchange{
			Status:     "pareado",
			Token:      "fkd_teste",
			BookSecret: strings.Repeat("b", 64),
			Account:    account,
		},
	}
	if err := r.completeReaderPairing(ctx, result, false); err != nil {
		t.Fatal(err)
	}
	if !r.accountPendingKnown || r.accountPending != 2 {
		t.Fatalf("esperava 2 registros após mesclar fila pré-pareamento com fila da conta, veio known=%v count=%d", r.accountPendingKnown, r.accountPending)
	}
}
