package main

import (
	"context"
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type journalTransport func(*http.Request) (*http.Response, error)

func (f journalTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestEnvioPrivadoDoDiarioManualEPorPareamento(t *testing.T) {
	oldFlag := readerFeatureJournalShare
	readerFeatureJournalShare = true
	t.Cleanup(func() { readerFeatureJournalShare = oldFlag })
	r := readerForPositionTest(t)
	ctx := context.Background()
	now := time.Now()
	device := pairedDevice{DeviceID: "K7MQ3TW4XA", Token: "fkd_" + strings.Repeat("A", 43),
		Account: "c_1111111111111111", PairedAt: "2026-12-22T12:00:00Z"}
	api, err := newDeviceAPI("https://reader.invalid")
	if err != nil {
		t.Fatal(err)
	}
	requests := make(chan journalSummary, 1)
	api.client.Transport = journalTransport(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path != "/leitura/diario" || req.Method != http.MethodPut || req.Header.Get("Authorization") != "Bearer "+device.Token {
			t.Errorf("requisição inesperada: %s %s", req.Method, req.URL)
		}
		var body journalSummary
		payload := map[string]json.RawMessage{}
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil || len(payload) != 5 {
			t.Errorf("JSON inesperado: %v", err)
		}
		raw, _ := json.Marshal(payload)
		if err := json.Unmarshal(raw, &body); err != nil || strings.Contains(string(raw), device.Account) {
			t.Errorf("o corpo deve conter somente o resumo: %v", err)
		}
		requests <- body
		res := httptest.NewRecorder()
		_ = json.NewEncoder(res).Encode(map[string]any{"ok": true, "hora_servidor": time.Now().UTC()})
		return res.Result(), nil
	})
	statePath := filepath.Join(r.data, "pareamento.json")
	if err := storePairedDevice(statePath, device); err != nil {
		t.Fatal(err)
	}
	r.integrationSync = &integrationSync{device: device, statePath: statePath, api: api}
	r.network = &deviceNetwork{state: [2]int{1, 1}, connected: 1,
		read:       func(context.Context, networkRadio) (int, error) { return 1, nil },
		connection: func(context.Context) (bool, error) { return true, nil },
	}
	j := &r.readingJournal
	legacy := time.Date(now.Year(), time.February, 1, 12, 0, 0, 0, time.Local)
	newDay := legacy.AddDate(0, 1, 0)
	j.data = journalData{Recording: true, Days: map[string]bool{legacy.Format(time.DateOnly): true},
		Completed: map[string]int{"livro-local": now.Year()}, Postcards: []time.Time{legacy}}
	if err := j.save(r.data); err != nil {
		t.Fatal(err)
	}
	if err := r.openReadingJournal(ctx, false); err != nil {
		t.Fatal(err)
	}
	tap := func(area image.Rectangle) {
		t.Helper()
		if err := r.touchReadingJournal(ctx, area.Min.Add(image.Pt(1, 1))); err != nil {
			t.Fatal(err)
		}
	}
	tap(journalShareEntry)
	tap(journalShareSend)
	if j.shareWork != nil || !j.summary(device.Account).empty() {
		t.Fatal("o registro antigo e o botão de envio não equivalem a consentimento")
	}
	tap(journalShareOptIn)
	if j.shareWork != nil || r.journalShareAccount() != device.Account {
		t.Fatal("ativar deve gravar a preferência sem enviar")
	}
	tap(footerArea)
	r.recordReadingDay(newDay)
	r.recordReadingDay(newDay)
	r.recordJournalCompletion(newDay)
	r.session.last.Ended = newDay
	tap(journalAction)
	tap(footerArea)
	tap(journalShareEntry)
	summary := j.summary(device.Account)
	if summary.Months[1] != 0 || summary.Months[2] != 1 || summary.Books != 1 ||
		len(summary.Postcards) != 1 || summary.Postcards[0].Day != newDay.Format(time.DateOnly) || len(summary.Postcards[0].ID) != 32 {
		t.Fatalf("resumo deve excluir dados antigos e duplicados: %+v", summary)
	}
	if len(requests) != 0 || j.shareWork != nil {
		t.Fatal("guardar registros não inicia envio em segundo plano")
	}
	r.network.connected = 0
	tap(journalShareSend)
	if j.shareWork != nil {
		t.Fatal("sem Wi-Fi, o envio deve ficar indisponível")
	}
	r.network.connected = 1
	tap(journalShareSend)
	select {
	case result := <-j.shareWork:
		if result != nil {
			t.Fatal(result)
		}
		if err := r.finishJournalShare(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("envio manual não ocorreu")
	}
	got := <-requests
	if got.Year != summary.Year || !got.Consent || got.Months != summary.Months || got.Postcards[0] != summary.Postcards[0] {
		t.Fatalf("resumo enviado incorretamente: %+v", got)
	}
	tap(journalShareOptIn)
	tap(journalShareSend)
	if r.journalShareAccount() != "" || !j.recording() || j.shareWork != nil {
		t.Fatal("desativar o envio deve preservar o registro local sem permitir novo envio")
	}
	tap(journalShareOptIn)
	r.integrationSync.device.Account = "c_2222222222222222"
	tap(journalShareSend)
	if r.journalShareAccount() != "" || j.shareWork != nil || !j.summary(r.integrationSync.device.Account).empty() {
		t.Fatal("outro pareamento não pode enviar os registros dessa conta")
	}
	if len(j.data.Days) != 2 || len(j.data.Completed) != 2 || len(j.data.Postcards) != 2 {
		t.Fatal("o histórico local precisa permanecer intacto")
	}
	var reopened readingJournal
	reopened.load(r.data)
	reopened.year = now.Year()
	if copied := reopened.summary(device.Account); len(copied.Postcards) != 1 || copied.Postcards[0] != summary.Postcards[0] {
		t.Fatal("o ID precisa permanecer estável após reabrir o Reader")
	}
}

func TestEnvioPrivadoDoDiarioComecaDesligado(t *testing.T) {
	if readerFeatureJournalShare {
		t.Fatal("o envio do diário precisa entrar desligado por padrão")
	}
	t.Cleanup(func() { readerFeatureJournalShare = false })
	r := readerForPositionTest(t)
	ctx := context.Background()
	device := pairedDevice{DeviceID: "K7MQ3TW4XA", Token: "fkd_" + strings.Repeat("A", 43),
		Account: "c_1111111111111111", PairedAt: "2026-12-22T12:00:00Z"}
	api, err := newDeviceAPI("https://reader.invalid")
	if err != nil {
		t.Fatal(err)
	}
	requests := make(chan struct{}, 1)
	api.client.Transport = journalTransport(func(req *http.Request) (*http.Response, error) {
		requests <- struct{}{}
		res := httptest.NewRecorder()
		_ = json.NewEncoder(res).Encode(map[string]any{"ok": true})
		return res.Result(), nil
	})
	statePath := filepath.Join(r.data, "pareamento.json")
	if err := storePairedDevice(statePath, device); err != nil {
		t.Fatal(err)
	}
	r.integrationSync = &integrationSync{device: device, statePath: statePath, api: api}
	r.network = &deviceNetwork{state: [2]int{1, 1}, connected: 1,
		read:       func(context.Context, networkRadio) (int, error) { return 1, nil },
		connection: func(context.Context) (bool, error) { return true, nil },
	}
	j := &r.readingJournal
	j.data = journalData{Recording: true, ShareAccount: device.Account, SharePairing: journalPairing(device)}
	if err := j.save(r.data); err != nil {
		t.Fatal(err)
	}
	if account := r.journalShareAccount(); account != "" {
		t.Fatalf("escolha antiga não pode valer com a flag desligada: %q", account)
	}
	if err := r.openReadingJournal(ctx, true); err != nil {
		t.Fatal(err)
	}
	tap := func(area image.Rectangle) {
		t.Helper()
		if err := r.touchReadingJournal(ctx, area.Min.Add(image.Pt(1, 1))); err != nil {
			t.Fatal(err)
		}
	}
	areaDesenhada := func() bool {
		canvas := r.readingJournalCanvas(image.Rectangle{})
		for y := journalShareEntry.Min.Y; y < footerTop; y++ {
			for x := journalShareEntry.Min.X; x < journalShareEntry.Max.X; x++ {
				if canvas.GrayAt(x, y).Y != 255 {
					return true
				}
			}
		}
		return false
	}
	if areaDesenhada() {
		t.Fatal("a entrada do envio precisa ficar visualmente escondida com a flag desligada")
	}
	readerFeatureJournalShare = true
	if !areaDesenhada() {
		t.Fatal("a prova visual precisa enxergar a entrada quando a flag está ligada")
	}
	readerFeatureJournalShare = false
	tap(journalShareEntry)
	if j.sharing {
		t.Fatal("o toque na área escondida não pode abrir o envio")
	}
	j.data.ShareAccount, j.data.SharePairing = "", ""
	j.sharing = true
	tap(journalShareOptIn)
	if j.data.ShareAccount != "" || j.data.SharePairing != "" {
		t.Fatal("o toque direto não pode ativar o envio com a flag desligada")
	}
	day := time.Now()
	r.recordReadingDay(day)
	r.recordJournalCompletion(day)
	if len(j.data.DayAccounts) != 0 || len(j.data.BookAccounts) != 0 {
		t.Fatal("registros novos não podem ser marcados com a conta enquanto a flag estiver desligada")
	}
	r.session.last.Ended = day
	if err := r.openReadingJournal(ctx, false); err != nil {
		t.Fatal(err)
	}
	tap(journalAction)
	if len(j.data.PostcardShares) != 0 {
		t.Fatal("postal novo não pode ser marcado com a conta enquanto a flag estiver desligada")
	}
	j.data.ShareAccount, j.data.SharePairing = device.Account, journalPairing(device)
	if err := r.sendJournalSummary(ctx, journalSummary{Year: day.Year(), Months: [12]int{1}, Consent: true}); err != nil {
		t.Fatal(err)
	}
	if j.shareWork != nil || len(requests) != 0 {
		t.Fatal("nem a chamada direta pode sair pela rede com a flag desligada")
	}
}
