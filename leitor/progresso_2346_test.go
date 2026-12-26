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
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const partial2346 = "md5p:0123456789abcdef0123456789abcdef"

func paired2346(t *testing.T) *integrationSync {
	t.Helper()
	path := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{DeviceID: "K7MQ3TW4XA", Account: "c_0123456789abcdef", Token: "token-ficticio", BookSecret: strings.Repeat("a", 64)}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	c, err := newIntegrationSync(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestProgresso2346Relogio(t *testing.T) {
	id, uptime := currentBootID, deviceUptime
	t.Cleanup(func() { currentBootID, deviceUptime = id, uptime })
	for _, tt := range []struct {
		name, boot string
		year       int
		correct    bool
	}{
		{"mesmo boot", "b", 1970, true}, {"hora local possível", "b", 2026, true}, {"reinício", "c", 1970, false}, {"hora preservada", "c", 2026, false}, {"sem amostra", "", 1970, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := paired2346(t)
			currentBootID = func() string { return "b" }
			deviceUptime = func() (time.Duration, bool) { return 2 * time.Minute, true }
			local := time.Date(tt.year, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := c.queue.store(partial2346, 3300, local); err != nil {
				t.Fatal(err)
			}
			q, _, err := loadOfflineQueue(c.queue.filename, c.device.Account)
			if err != nil || len(q.Records) != 1 || len(q.ProgressBoots) != 1 {
				t.Fatalf("fila sem amostra: %v", err)
			}
			if bytes.Contains(q.Records[0], []byte("boot")) {
				t.Fatal("boot no lote")
			}
			server := time.Date(2026, 12, 24, 3, 1, 0, 0, time.UTC)
			deviceUptime = func() (time.Duration, bool) { return 5 * time.Minute, true }
			currentBootID = func() string { return tt.boot }
			saveClockSample(c.statePath, server, local.Add(3*time.Minute), tt.boot)
			if err := c.bindQueue(); err != nil {
				t.Fatal(err)
			}
			q, items, err := loadOfflineQueue(c.queue.filename, c.device.Account)
			if err != nil || len(items) != 1 {
				t.Fatal("perdeu registro", err)
			}
			var got progressRecord
			if err := json.Unmarshal(items[0].raw, &got); err != nil {
				t.Fatal(err)
			}
			want := local
			if tt.correct {
				want = server.Add(-3 * time.Minute)
			}
			if !got.Created.Equal(want) || got.ClockUncertain == tt.correct || got.ID != "K7MQ3TW4XA-000001" || got.Progress != 3300 {
				t.Fatalf("registro inesperado: %+v", got)
			}
			if tt.correct && len(q.ProgressBoots) != 0 {
				t.Fatal("amostra resolvida ficou na fila")
			}
			batch, _ := selectOfflineBatch(items, nil)
			if err := updateOfflineQueue(c.queue.filename, c.device.Account, batch, &batchReview{Records: []recordReview{{Action: "confirmar"}}}); err != nil {
				t.Fatal(err)
			}
			q, _, err = loadOfflineQueue(c.queue.filename, c.device.Account)
			if err != nil || len(q.ProgressBoots) != 0 || len(q.Records) != 0 {
				t.Fatal("confirmação incompleta", err)
			}
		})
	}
}

func TestProgresso2346BasePorVinculo(t *testing.T) {
	c := paired2346(t)
	k, err := integrationBookKey(partial2346, c.device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := c.queue.store(partial2346, 2300, now); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"edicao1", "edicao2"} {
		c.replaceEditionLinks(map[string]bool{k: true}, map[string]string{k: ref})
		for _, pos := range []readingProgress{2300, 2300, 2800} {
			if _, err := c.queue.recordPosition(partial2346, pos, now, ref); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := c.queue.recordPosition(partial2346, 3000, now, "edicao1"); err == nil {
		t.Fatal("aceitou confirmação antiga")
	}
	if err := c.queue.store(partial2346, 3500, now); err != nil {
		t.Fatal(err)
	}
	q, _, err := loadOfflineQueue(c.queue.filename, c.device.Account)
	if err != nil || len(q.Records) != 4 || q.ProgressLinks[2] != "edicao1" || q.ProgressLinks[3] != "edicao2" || q.LastCapture[partial2346] != 3500 {
		t.Fatal("base perdida ou duplicada", err)
	}
}

func TestProgresso2346AdotarNaoContaLeitura(t *testing.T) {
	c := paired2346(t)
	k, err := integrationBookKey(partial2346, c.device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	c.replaceEditionLinks(map[string]bool{k: true}, map[string]string{k: "edicao"})
	volume := &book{partialKey: partial2346, key: "volume"}
	dir := t.TempDir()
	if _, err := c.queue.captureLinkBase(volume, dir, "edicao"); err != nil {
		t.Fatal(err)
	}
	if err := c.queue.adoptPosition(partial2346, "edicao", 5000, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := c.queue.captureLinkBase(volume, dir, "edicao"); err != nil {
		t.Fatal(err)
	}
	for i, pos := range []readingProgress{5000, 6000} {
		if err := c.queue.store(partial2346, pos, time.Now()); err != nil {
			t.Fatal(err)
		}
		q, _, err := loadOfflineQueue(c.queue.filename, c.device.Account)
		if err != nil || len(q.Records) != i+1 || q.LastCapture[partial2346] != pos {
			t.Fatal("adoção gerou movimento ou perdeu leitura", err)
		}
		var base progressRecord
		if err := json.Unmarshal(q.Records[0], &base); err != nil || base.Progress != 0 {
			t.Fatal("alterou a base anterior à adoção", err)
		}
	}
}

func TestProgresso2346Fluxos(t *testing.T) {
	for _, flow := range []string{"confirmar", "abrir", "consulta"} {
		t.Run(flow, func(t *testing.T) {
			ctx := context.Background()
			r := readerForPositionTest(t)
			c := paired2346(t)
			r.progressCapture, r.integrationSync = &c.queue, c
			file := filepath.Join(r.data, "teste.epub")
			if output, err := exec.Command("python3", "teste/gerar_epub.py", file).CombinedOutput(); err != nil {
				t.Fatal(err, string(output))
			}
			r.shelf = &shelf{dir: r.data, data: r.data}
			if err := r.shelf.refresh(); err != nil {
				t.Fatal(err)
			}
			volume, err := openBook(file)
			if err != nil {
				t.Fatal(err)
			}
			k, err := integrationBookKey(volume.partialKey, c.device.BookSecret)
			if err != nil {
				t.Fatal(err)
			}
			_, start, before := volume.anchorForProgress(2000)
			_, next, after := volume.anchorForProgress(6000)
			if err := storeAnchor(filepath.Join(r.data, volume.key+".json"), start); err != nil {
				t.Fatal(err)
			}
			r.loadBook(file, volume)
			const ref = "482b0cd4-b913-438b-b518-130f5cfa2a03"
			records := func(want ...readingProgress) {
				t.Helper()
				q, _, err := loadOfflineQueue(c.queue.filename, c.device.Account)
				if err != nil || len(q.Records) != len(want) {
					t.Fatalf("fila %d, esperava %v: %v", len(q.Records), want, err)
				}
				for i, raw := range q.Records {
					var rec progressRecord
					if err := json.Unmarshal(raw, &rec); err != nil || rec.Progress != want[i] || q.ProgressLinks[uint64(i+1)] != ref {
						t.Fatalf("amostra %d: %v %v", i, rec.Progress, err)
					}
				}
			}
			switch flow {
			case "confirmar":
				r.bookLink = &bookLinkView{entry: r.shelf.books[0]}
				result := bookLinkResult{device: c.device, request: bookLinkRequest{Key: k}, bookLinkResponse: bookLinkResponse{Reference: ref, Status: "confirmado"}}
				if err := r.finishBookLink(ctx, result, false); err != nil {
					t.Fatal(err)
				}
				r.bookLink = nil
				records(before)
			case "abrir":
				c.replaceEditionLinks(map[string]bool{k: true}, map[string]string{k: ref})
			case "consulta":
				server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
					fmt.Fprintf(w, `{"hora_servidor":"2026-12-24T03:00:00Z","livros":[{"chave_livro":%q,"conhecido":true,"vinculado":true,"vinculo_ref":%q,"ficha_id":"f","na_estante":true,"pos_bp":5000,"confirmacao_pendente":false}]}`, k, ref)
				}))
				defer server.Close()
				c.api, err = newDeviceAPI(server.URL)
				if err != nil {
					t.Fatal(err)
				}
				c.api.client.Transport = server.Client().Transport
				moves, _, err := c.readProgress(ctx, r.shelf)
				if err != nil {
					t.Fatal(err)
				}
				records(before)
				if n, _, err := r.applyRemoteMoves(moves); err != nil || n != 1 {
					t.Fatal("adoção", n, err)
				}
			}
			if err := r.activate(ctx, false); err != nil {
				t.Fatal(err)
			}
			r.captureReading()
			records(before)
			if err := storeAnchor(r.position, next); err != nil {
				t.Fatal(err)
			}
			if err := r.captureSavedProgress(); err != nil {
				t.Fatal(err)
			}
			records(before, after)
			if err := c.queue.adoptPosition(volume.partialKey, ref, 8000, func() error { return errors.New("falha de escrita") }); err == nil {
				t.Fatal("falha ignorada")
			}
			if err := r.captureSavedProgress(); err != nil {
				t.Fatal(err)
			}
			records(before, after)
		})
	}
}

func TestProgresso2346FalhaLocalNaoBloqueiaBiblioteca(t *testing.T) {
	for _, tc := range []string{"json inválido", "capítulo inexistente", "fila cheia", "base ausente"} {
		t.Run(tc, func(t *testing.T) {
			c := paired2346(t)
			dir := t.TempDir()
			a, b := filepath.Join(dir, "a.epub"), filepath.Join(dir, "b.epub")
			writeIntegrationEPUB(t, a, "Livro A")
			if out, err := exec.Command("python3", "teste/gerar_epub.py", b).CombinedOutput(); err != nil {
				t.Fatal(err, string(out))
			}
			lib := &shelf{dir: dir, data: dir}
			if err := lib.refresh(); err != nil {
				t.Fatal(err)
			}
			first, err := openBook(a)
			if err != nil {
				t.Fatal(err)
			}
			other, err := openBook(b)
			if err != nil {
				t.Fatal(err)
			}
			firstFile := filepath.Join(dir, first.key+".json")
			secondFile := filepath.Join(dir, other.key+".json")
			switch tc {
			case "json inválido":
				if err := os.WriteFile(firstFile, []byte("{"), 0600); err != nil {
					t.Fatal(err)
				}
			case "capítulo inexistente":
				if err := storeAnchor(firstFile, anchor{Chapter: "ausente"}); err != nil {
					t.Fatal(err)
				}
			case "fila cheia":
				key, err := integrationBookKey(other.partialKey, c.device.BookSecret)
				if err != nil {
					t.Fatal(err)
				}
				c.replaceEditionLinks(map[string]bool{key: true}, map[string]string{key: "ref"})
				if _, err = c.queue.captureLinkBase(other, dir, "ref"); err != nil {
					t.Fatal(err)
				}
				q, err := c.queue.loadDeviceQueue()
				if err != nil {
					t.Fatal(err)
				}
				for len(q.Records) < offlineQueueCount {
					q.LastSequence++
					raw, err := json.Marshal(newProgressRecord(q.Device, q.LastSequence, "outro", 10, time.Now()))
					if err != nil {
						t.Fatal(err)
					}
					q.Records = append(q.Records, raw)
				}
				if err := storeOfflineQueue(c.queue.filename, q); err != nil {
					t.Fatal(err)
				}
			}
			original, _ := os.ReadFile(firstFile)
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				var body struct {
					Keys []string `json:"chaves"`
				}
				if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
					t.Error(err)
					return
				}
				var books []consultedBook
				yes, no, pos := true, false, readingProgress(5000)
				for _, k := range body.Keys {
					books = append(books, consultedBook{Key: k, Known: &yes, Linked: &yes, LinkRef: "ref", Card: k, OnShelf: &yes, Progress: &pos, Pending: &no, TotalPages: json.RawMessage("300")})
				}
				json.NewEncoder(w).Encode(map[string]any{"livros": books, "hora_servidor": "2026-12-24T03:00:00Z"})
			}))
			defer srv.Close()
			c.api, err = newDeviceAPI(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			c.api.client.Transport = srv.Client().Transport
			moves, count, err := c.readProgress(context.Background(), lib)
			if err != nil || count == nil || *count != 2 {
				t.Fatalf("consulta interrompida: %v, %v", count, err)
			}
			q, err := c.queue.loadDeviceQueue()
			if err != nil {
				t.Fatal(err)
			}
			if tc == "base ausente" {
				delete(q.CaptureRefs, first.partialKey)
				if err := storeOfflineQueue(c.queue.filename, q); err != nil {
					t.Fatal(err)
				}
			} else if q.CaptureRefs[first.partialKey] != "" {
				t.Fatal("gravou base inválida")
			}
			if len(moves) == 2 && moves[0].key != first.key {
				moves[0], moves[1] = moves[1], moves[0]
			}
			r := reader{shelf: lib, integrationSync: c}
			if n, _, err := r.applyRemoteMoves(moves); err != nil || n != 1 {
				t.Fatalf("adoção interrompida: %d, %v", n, err)
			}
			if data, _ := os.ReadFile(firstFile); !bytes.Equal(original, data) {
				t.Fatal("substituiu a posição sem base")
			}
			_, want, _ := other.anchorForProgress(5000)
			if got, err := loadAnchor(secondFile); err != nil || got != want {
				t.Fatal("livro seguinte não avançou", err)
			}
		})
	}
}
