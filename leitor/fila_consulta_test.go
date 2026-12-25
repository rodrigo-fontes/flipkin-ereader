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
	query(0)
	c = open()
	// A consulta calibra o relógio em sistemas que informam o boot.
	now := time.Now().UTC().Add(-time.Minute).Truncate(time.Millisecond)
	expected, uncertain := c.device.deviceClock.stamp(now, currentBootID())
	for _, pos := range []readingProgress{123, 456, 789} {
		if err := c.queue.store(volume.partialKey, pos, now); err != nil {
			t.Fatal(err)
		}
	}
	q, err := c.queue.loadDeviceQueue()
	if err != nil || len(q.Records) != 0 || q.LastSequence != 0 {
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
	if err != nil || len(q.Records) != 0 || q.LastSequence != 1 {
		t.Fatal("retomada não confirmada ou duplicada", err)
	}
}
