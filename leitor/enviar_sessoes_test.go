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
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSessaoOfflineRecuperaDiaEDeduplicaReenvio(t *testing.T) {
	for _, motivo := range []string{"motivo_novo", "formato_invalido", "livro_sem_ficha"} {
		t.Run(motivo, func(t *testing.T) { verificarReenvioSessao(t, motivo) })
	}
}

func verificarReenvioSessao(t *testing.T, motivo string) {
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
		{ID: "abertura-legada", BookKey: key, LinkRef: "vinculo", Started: wantStart, Ended: wantStart.Add(2 * time.Minute)},
		{ID: "outro-vinculo", BookKey: other, LinkRef: "vinculo-antigo", Started: wantStart, Ended: wantStart.Add(time.Minute)},
	}); err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	ids := make(chan string, 3)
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
		switch requests.Add(1) {
		case 1:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		case 2:
			fmt.Fprintf(w, `{"hora_servidor":"2026-12-23T19:00:00Z","resultados":[{"id":%q,"situacao":"rejeitado","motivo":%q}]}`, record.ID, motivo)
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
	offset := int64(0)
	device.deviceClock = deviceClock{BootID: "boot-offline", Offset: &offset, ServerBoot: wantStart.Add(-5 * time.Minute)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	if err := client.sendReadingSessions(ctx, &result); err == nil {
		t.Fatal("falha simulada deveria ser retornada")
	}
	if err := client.sendReadingSessions(ctx, &result); err != nil || len(ids) != 2 {
		t.Fatalf("reenvio após 503: %v, envios=%d", err, len(ids))
	}
	first, second := <-ids, <-ids
	if first == "" || first != second {
		t.Fatal("reenvio mudou o ID da sessão")
	}
	if motivo == "formato_invalido" {
		if result.rejected != 1 || result.pending != 0 {
			t.Fatalf("rejeição definitiva: %+v", result)
		}
	} else {
		fila, err := loadPendingReadingSessions(path)
		if err != nil || len(fila) != 3 || fila[0].WireID != first || result.pending != 1 || result.rejected != 0 {
			t.Fatalf("sessão não ficou pendente: fila=%+v, resultado=%+v, erro=%v", fila, result, err)
		}
		result = syncResult{}
		if err := client.sendReadingSessions(ctx, &result); err != nil || len(ids) != 1 || <-ids != first || result.confirmed != 1 {
			t.Fatalf("confirmação com o mesmo ID: %+v, erro=%v", result, err)
		}
	}
	pending, err := loadPendingReadingSessions(path)
	if err != nil || len(pending) != 2 || pending[0].ID != "abertura-legada" || pending[1].ID != "outro-vinculo" {
		t.Fatalf("retirou entradas que não foram enviadas: %+v, %v", pending, err)
	}
}

func TestSessaoNaoChamaLoteDuranteJanelaDeCota(t *testing.T) {
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "fkd_teste", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	const key = "livro-cota"
	start := time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC)
	sessionPath := readingSessionsPath(state, device)
	if err := storePendingReadingSessions(sessionPath, []pendingReadingSession{{
		ID: "sessao-cota", BookKey: key, LinkRef: "vinculo", Started: start, Ended: start.Add(2 * time.Minute), ReadingActivity: true,
	}}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(sessionPath)
	if err != nil {
		t.Fatal(err)
	}
	var lots atomic.Int32
	now := time.Date(2026, 12, 23, 19, 5, 0, 0, time.UTC)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		reply := map[string]any{"hora_servidor": now}
		switch req.URL.Path {
		case "/aparelho/verificar":
			reply["aparelho_id"] = device.DeviceID
		case "/vinculos/resumo":
			reply["lista"] = "igual"
		case "/pet":
			reply["versao"], reply["sem_pet"], reply["png_bytes"] = "sem_pet", true, 0
		case "/lote":
			lots.Add(1)
			w.WriteHeader(http.StatusBadRequest)
			return
		default:
			t.Errorf("rota inesperada durante a cota: %s", req.URL.Path)
			w.WriteHeader(http.StatusNotFound)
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
	client.replaceEditionLinks(map[string]bool{key: true}, map[string]string{key: "vinculo"})
	expectQuota := func(t *testing.T, err error) {
		t.Helper()
		var quota *deviceQuotaError
		if !errors.As(err, &quota) || quota.Delay <= 0 {
			t.Fatalf("esperava a espera da cota, veio %v", err)
		}
	}
	setQuota := func() { client.quotaUntil = time.Now().Add(10 * time.Minute) }
	ctx := context.Background()
	t.Run("sessoes_diretas", func(t *testing.T) {
		setQuota()
		var result syncResult
		expectQuota(t, client.sendReadingSessions(ctx, &result))
		if lots.Load() != 0 {
			t.Fatalf("sessões chamaram /lote durante a cota: %d", lots.Load())
		}
		after, err := os.ReadFile(sessionPath)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("a cota alterou a fila de sessões: %v", err)
		}
	})
	t.Run("progresso_vazio", func(t *testing.T) {
		setQuota()
		_, err := client.sendProgress(ctx, &shelf{}, false)
		expectQuota(t, err)
		if lots.Load() != 0 {
			t.Fatalf("progresso vazio chamou /lote durante a cota: %d", lots.Load())
		}
	})
	t.Run("sendManual_fila_vazia_e_sessao", func(t *testing.T) {
		setQuota()
		_, _, err := client.sendManual(ctx, &shelf{})
		expectQuota(t, err)
		if lots.Load() != 0 {
			t.Fatalf("sendManual chamou /lote durante a cota: %d", lots.Load())
		}
		pending, err := loadPendingReadingSessions(sessionPath)
		if err != nil || len(pending) != 1 || pending[0].WireID != "" {
			t.Fatalf("a cota consumiu a sessão pendente: %+v, %v", pending, err)
		}
		after, err := os.ReadFile(sessionPath)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("a cota alterou a fila de sessões: %v", err)
		}
	})
}

func TestEnvioAutomaticoAcordaApenasParaSessaoEnviavel(t *testing.T) {
	state := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "fkd_teste", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	api, err := newDeviceAPI("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(api, state)
	if err != nil {
		t.Fatal(err)
	}
	const key, unlinked = "livro-vinculado", "livro-desvinculado"
	client.replaceEditionLinks(map[string]bool{key: true, unlinked: false}, map[string]string{key: "origem"})
	start := time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC)
	ready := pendingReadingSession{ID: "valida", BookKey: key, LinkRef: "origem", Started: start, Ended: start.Add(2 * time.Minute), ReadingActivity: true}
	tests := []struct {
		name string
		edit func(*pendingReadingSession)
		want bool
	}{
		{"antiga sem avanço", func(s *pendingReadingSession) { s.ReadingActivity = false }, false},
		{"relógio incerto", func(s *pendingReadingSession) { s.ClockUncertain = true }, true},
		{"livro desvinculado", func(s *pendingReadingSession) { s.BookKey = unlinked }, false},
		{"vínculo mudou", func(s *pendingReadingSession) { s.LinkRef = "anterior" }, false},
		{"sessão confirmada", func(*pendingReadingSession) {}, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			entry := ready
			test.edit(&entry)
			if err := storePendingReadingSessions(readingSessionsPath(state, device), []pendingReadingSession{entry}); err != nil {
				t.Fatal(err)
			}
			if got := client.pendingAutoProgress(); got != test.want {
				t.Fatalf("envio automático = %v, esperava %v", got, test.want)
			}
			batch, err := client.prepareReadingSessionBatch()
			if err != nil || (len(batch.Records) != 0) != test.want {
				t.Fatalf("o lote divergiu do gatilho automático: %+v (%v)", batch, err)
			}
		})
	}
}

func TestSessaoComRelogioIncertoVaiMarcada(t *testing.T) {
	prepare := func(t *testing.T, entry pendingReadingSession) map[string]any {
		t.Helper()
		state := filepath.Join(t.TempDir(), "estado.json")
		device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "fkd_teste", BookSecret: strings.Repeat("a", 64)}
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}
		api, err := newDeviceAPI("https://example.com")
		if err != nil {
			t.Fatal(err)
		}
		client, err := newIntegrationSync(api, state)
		if err != nil {
			t.Fatal(err)
		}
		if err := storePendingReadingSessions(readingSessionsPath(state, device), []pendingReadingSession{entry}); err != nil {
			t.Fatal(err)
		}
		client.replaceEditionLinks(map[string]bool{entry.BookKey: true}, map[string]string{entry.BookKey: entry.LinkRef})
		batch, err := client.prepareReadingSessionBatch()
		if err != nil || len(batch.Records) != 1 {
			t.Fatalf("sessão marcada ficou fora do lote: %+v (%v)", batch, err)
		}
		var record map[string]any
		if err := json.Unmarshal(batch.Records[0], &record); err != nil {
			t.Fatal(err)
		}
		return record
	}
	key := "k1:" + strings.Repeat("c", 32)
	start := time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC)
	entry := pendingReadingSession{
		ID: "sem-desvio", BookKey: key, LinkRef: "origem", Started: start, Ended: start.Add(2 * time.Minute),
		StartProgress: 1000, EndProgress: 1100, ClockUncertain: true, ReadingActivity: true,
	}

	t.Run("sem medida de inicialização", func(t *testing.T) {
		record := prepare(t, entry)
		if record["relogio_incerto"] != true || record["inicio"] != "2026-12-23T16:00:00Z" || record["fim"] != "2026-12-23T16:02:00Z" {
			t.Fatalf("sessão perdeu a marca ou inventou hora: %+v", record)
		}
	})

	t.Run("duração medida pela inicialização", func(t *testing.T) {
		measured := entry
		measured.Ended = start.Add(10 * time.Minute)
		measured.BootID, measured.FromBoot, measured.ToBoot = "boot-anterior", 5*time.Minute, 7*time.Minute
		record := prepare(t, measured)
		if record["relogio_incerto"] != true || record["inicio"] != "2026-12-23T16:08:00Z" || record["fim"] != "2026-12-23T16:10:00Z" {
			t.Fatalf("sessão não usou a duração medida: %+v", record)
		}
	})
}

func TestSessaoUsaDuracaoMedidaNoCriterio(t *testing.T) {
	links := editionLinks{books: map[string]bool{"livro": true}, refs: map[string]string{"livro": "origem"}}
	device := pairedDevice{DeviceID: "ACDEFGHJK7"}
	start := time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC)
	entry := pendingReadingSession{
		ID: "medida", BookKey: "livro", LinkRef: "origem", Started: start, Ended: start.Add(30 * time.Second),
		StartProgress: 1000, EndProgress: 1100, ClockUncertain: true, BootID: "boot-anterior", FromBoot: 5 * time.Minute, ToBoot: 7 * time.Minute,
	}
	if !entry.readyToSend(links, device) {
		t.Fatal("sessão com duração medida suficiente ficou presa pelo relógio")
	}
	entry.Ended = start.Add(10 * time.Minute)
	entry.ToBoot = 5*time.Minute + 30*time.Second
	if entry.readyToSend(links, device) {
		t.Fatal("sessão abaixo de um minuto medido passou pela duração do relógio")
	}
}

func TestFilaDeSessoesReservaEspacoParaLeiturasRecuperaveis(t *testing.T) {
	links := editionLinks{books: map[string]bool{"livro": true, "removido": false}, refs: map[string]string{"livro": "origem"}}
	start := time.Date(2026, 12, 23, 16, 0, 0, 0, time.UTC)
	ready := pendingReadingSession{ID: "valida", BookKey: "livro", LinkRef: "origem", Started: start, Ended: start.Add(2 * time.Minute), ReadingActivity: true}
	recoverable := ready
	recoverable.ID, recoverable.ClockUncertain, recoverable.BootID = "recuperavel", true, "boot-atual"
	recoverable.FromBoot, recoverable.ToBoot = time.Minute, 3*time.Minute
	sendableUncertain := ready
	sendableUncertain.ID, sendableUncertain.ClockUncertain, sendableUncertain.BootID = "incerto-enviavel", true, "boot-anterior"
	sendableUncertain.FromBoot, sendableUncertain.ToBoot = time.Minute, 3*time.Minute
	entries := make([]pendingReadingSession, offlineQueueCount)
	entries[0], entries[1], entries[2] = ready, recoverable, sendableUncertain
	for i := 3; i < len(entries); i++ {
		entry := ready
		entry.ID = fmt.Sprint(i)
		switch i % 3 {
		case 0:
			entry.ReadingActivity = false
		case 1:
			entry.ClockUncertain, entry.BootID, entry.LinkRef = true, "boot-anterior", "vinculo-trocado"
			entry.FromBoot, entry.ToBoot = time.Minute, 3*time.Minute
		case 2:
			entry.BookKey = "removido"
		}
		entries[i] = entry
	}
	kept := limitDeferredReadingSessions(entries, links, pairedDevice{}, "boot-atual")
	if len(kept) != deferredReadingSessionLimit+3 || kept[0].ID != ready.ID || kept[1].ID != recoverable.ID || kept[2].ID != sendableUncertain.ID ||
		kept[3].ID != fmt.Sprint(offlineQueueCount-deferredReadingSessionLimit) || kept[len(kept)-1].ID != fmt.Sprint(offlineQueueCount-1) {
		t.Fatal("a fila deve preservar os casos enviáveis ou recuperáveis e as sessões locais mais recentes")
	}
}
