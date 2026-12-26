package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFilaConsultaForaEVolta(t *testing.T) {
	t.Run("leitura durante a pausa", func(t *testing.T) { testFilaConsulta(t, false) })
	t.Run("rejeição antes da pausa sem nova leitura", func(t *testing.T) { testFilaConsulta(t, true) })
}

func testFilaConsulta(t *testing.T, rejected bool) {
	dir := t.TempDir()
	path := filepath.Join(dir, "estado.json")
	file := filepath.Join(dir, "livro.epub")
	if out, err := exec.Command("python3", "teste/gerar_epub.py", file).CombinedOutput(); err != nil {
		t.Fatalf("EPUB: %v %s", err, out)
	}
	lib := &shelf{dir: dir, data: dir}
	if err := lib.refresh(); err != nil {
		t.Fatal(err)
	}
	volume, err := openBook(file)
	if err != nil {
		t.Fatal(err)
	}
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_0123456789abcdef", Token: "token-ficticio", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	key, err := integrationBookKey(volume.partialKey, device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	var onShelf atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/v1/livros/ficha":
			fmt.Fprint(w, `{"hora_servidor":"2026-12-24T03:00:00Z","ficha_id":"f","na_estante":true}`)
			return
		case "/v1/lote":
			var batch struct {
				Records []progressRecord `json:"registros"`
			}
			if err := json.NewDecoder(req.Body).Decode(&batch); err != nil || len(batch.Records) != 1 || batch.Records[0].BookKey != key || batch.Records[0].Progress != 789 {
				t.Error("lote incorreto ao recolocar na estante", err)
				w.WriteHeader(400)
				return
			}
			fmt.Fprintf(w, `{"hora_servidor":"2026-12-24T03:00:00Z","resultados":[{"id":%q,"situacao":"aplicado"}]}`, batch.Records[0].ID)
			return
		case "/v1/progresso/consulta":
		default:
			t.Errorf("rota %s", req.URL.Path)
			w.WriteHeader(404)
			return
		}
		fmt.Fprintf(w, `{"hora_servidor":"2026-12-24T03:00:00Z","livros":[{"chave_livro":%q,"conhecido":true,"vinculado":true,"vinculo_ref":"ref","ficha_id":"f","na_estante":%t,"pos_bp":0,"confirmacao_pendente":false}]}`, key, onShelf.Load())
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL + "/v1")
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	open := func() *integrationSync {
		c, err := newIntegrationSync(api, path)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := open()
	query := func(want int) {
		_, count, err := c.readProgress(context.Background(), lib)
		if err != nil || count == nil || *count != want {
			t.Fatal("consulta", err, count)
		}
	}
	if rejected {
		onShelf.Store(true)
		query(1)
	} else {
		query(0)
	}
	c = open()
	// A consulta calibra o relógio em sistemas que informam o boot.
	now := time.Now().UTC().Add(-time.Minute).Truncate(time.Millisecond)
	expected, uncertain := c.device.deviceClock.stamp(now, currentBootID())
	for _, pos := range []readingProgress{123, 456, 789} {
		if err := c.queue.store(volume.partialKey, pos, now); err != nil {
			t.Fatal(err)
		}
	}
	var seq uint64
	if rejected {
		seq = 4 // base do vínculo e as três posições de leitura
		batch, err := nextOfflineBatch(c.queue.filename, device.Account)
		if err != nil {
			t.Fatal(err)
		}
		var results []recordReview
		for i := 1; i <= int(seq); i++ {
			results = append(results, recordReview{ID: fmt.Sprintf("%s-%06d", device.DeviceID, i), Status: "rejeitado", Reason: "alvo_inexistente"})
		}
		review, err := reviewBatchResults(batch, true, results)
		if err != nil {
			t.Fatal(err)
		}
		if err := updateOfflineQueue(c.queue.filename, device.Account, batch, &review); err != nil {
			t.Fatal(err)
		}
		c = open()
		onShelf.Store(false)
		query(0)
	}
	q, err := c.queue.loadDeviceQueue()
	if err != nil || len(q.Records) != 0 || q.LastSequence != seq {
		t.Errorf("fora da estante: %d registros, seq %d, erro %v", len(q.Records), q.LastSequence, err)
	}
	link := readingSessionLink{pairingCachePath(path, device, "sessoes"), key, "ref"}
	if err := c.queueReadingSession(link, now.Add(-2*time.Minute), now, 123, 789); err != nil {
		t.Fatal(err)
	}
	sessions, err := loadPendingReadingSessions(readingSessionsPath(path, device))
	if err != nil || len(sessions) != 0 {
		t.Errorf("fora da estante: %d sessões, erro %v", len(sessions), err)
	}
	c = open()
	onShelf.Store(true)
	var resumed []json.RawMessage
	if _, count, err := c.consultProgress(context.Background(), lib, &resumed); err != nil || count == nil || *count != 1 || len(resumed) != 1 {
		t.Fatal("retomada", err, count, len(resumed))
	}
	query(1)
	q, err = c.queue.loadDeviceQueue()
	if err != nil || len(q.Records) != 1 {
		t.Fatalf("volta: %d registros, erro %v", len(q.Records), err)
	}
	var rec progressRecord
	if err := json.Unmarshal(q.Records[0], &rec); err != nil || rec.Type != "progresso" || rec.Progress != 789 {
		t.Fatal("não retomou a última posição", err)
	}

	if !rec.Created.Equal(expected) || rec.ClockUncertain != uncertain {
		t.Fatal("alterou hora ou confiança do relógio na retomada")
	}
	if err := c.sendResumed(context.Background(), lib, resumed, &syncResult{}); err != nil {
		t.Fatal(err)
	}
	query(1)
	q, err = c.queue.loadDeviceQueue()
	if err != nil || len(q.Records) != 0 || q.LastSequence != seq+1 {
		t.Fatal("retomada não confirmada ou duplicada", err)
	}
}

func TestRetomadaComFilaCheiaMantemConsulta(t *testing.T) {
	path := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef", Token: "teste", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	c, err := newIntegrationSync(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	partial := "md5p:0123456789abcdef0123456789abcdef"
	key, err := integrationBookKey(partial, device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.applyEditionLinks(map[string]bool{key: true}, nil, map[string]bool{key: false}, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := c.queue.store(partial, 789, now); err != nil {
		t.Fatal(err)
	}
	q := offlineQueue{Format: offlineQueueFormat, Device: device.DeviceID, Account: device.Account, LastSequence: offlineQueueCount}
	for i := uint64(1); i <= q.LastSequence; i++ {
		raw, err := json.Marshal(newProgressRecord(q.Device, i, fmt.Sprint(i), 10, now))
		if err != nil {
			t.Fatal(err)
		}
		q.Records = append(q.Records, raw)
	}
	if err := storeOfflineQueue(c.queue.filename, q); err != nil {
		t.Fatal(err)
	}
	var resumed []json.RawMessage
	query := func() {
		if err := c.applyEditionLinks(map[string]bool{key: true, "outro": true}, map[string]string{"outro": "ref"}, map[string]bool{key: true, "outro": true}, &resumed); err != nil {
			t.Fatal(err)
		}
	}
	query()
	links := loadEditionLinks(path, device)
	if len(resumed) != 0 || links.refs["outro"] != "ref" || links.outside[key] == nil {
		t.Fatal("consulta perdida ou envio sem vaga")
	}
	q, err = c.queue.loadDeviceQueue()
	if err != nil || len(q.Records) != offlineQueueCount || q.LastSequence != offlineQueueCount {
		t.Fatal("fila alterada sem vaga", err)
	}
	q.Records = q.Records[1:]
	if err := storeOfflineQueue(c.queue.filename, q); err != nil {
		t.Fatal(err)
	}
	query()
	if len(resumed) != 1 || c.links.outside[key] != nil {
		t.Fatal("não retomou quando houve vaga")
	}
}
