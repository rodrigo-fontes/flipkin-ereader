package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestNotaLocalPodeSerEditadaERemovida(t *testing.T) {
	b := &book{key: "teste", chapters: []chapter{{href: "c.xhtml", paragraphs: []string{"O café chegou quente."}}}}
	notedRange := readingHighlight{Start: anchor{"c.xhtml", 0, 0}, End: anchor{"c.xhtml", 0, len("O café")}}
	note := readingNote{Range: notedRange, Text: "Rever a tradução."}
	data := t.TempDir()
	notes, err := changeReadingNote(nil, b, note, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := storeReadingNotes(data, b, notes); err != nil {
		t.Fatal(err)
	}
	restored, err := loadReadingNotes(data, b)
	if err != nil || len(restored) != 1 || restored[0].ID == "" || restored[0].Text != note.Text || restored[0].Sync != nil {
		t.Fatalf("nota local inválida: %+v (%v)", restored, err)
	}
	edited := restored[0]
	edited.Text = "Tradução conferida."
	notes, err = changeReadingNote(restored, b, edited, false)
	if err != nil || len(notes) != 1 || notes[0].Text != edited.Text {
		t.Fatalf("a edição não substituiu a nota: %+v (%v)", notes, err)
	}
	notes, err = changeReadingNote(notes, b, edited, true)
	if err != nil || len(notes) != 0 {
		t.Fatalf("a nota local não foi removida: %+v (%v)", notes, err)
	}
}

func TestNotaEnviaSoParaContaEscolhidaENaoDuplicaNoReenvio(t *testing.T) {
	device := pairedDevice{DeviceID: "ACDEFGHJKM", Account: "conta-a"}
	queue := offlineQueue{Notes: map[string]queuedNoteState{}}
	note := readingNote{ID: "identificador-local", Text: "Minha observação"}
	if ok, err := stageReadingNote(&queue, device, note); ok || err != nil || len(queue.Records) != 0 {
		t.Fatal("a nota local entrou na fila")
	}
	note.Sync = &readingNoteSync{Account: "conta-b", BookKey: "k1:bbbb", Position: 2500, Version: 1, Changed: time.Now()}
	if ok, err := stageReadingNote(&queue, device, note); ok || err != nil || len(queue.Records) != 0 {
		t.Fatal("a nota entrou na fila de outra conta")
	}
	note.Sync.Account = device.Account
	if ok, err := stageReadingNote(&queue, device, note); !ok || err != nil {
		t.Fatalf("a nota opt-in não entrou na fila: %v", err)
	}
	if ok, err := stageReadingNote(&queue, device, note); ok || err != nil || len(queue.Records) != 1 {
		t.Fatal("a mesma versão foi duplicada")
	}
	note.Sync.Version++
	note.Text = "Minha observação, editada"
	if _, err := stageReadingNote(&queue, device, note); err != nil {
		t.Fatal(err)
	}
	note.Sync.Version++
	note.Deleted = true
	if _, err := stageReadingNote(&queue, device, note); err != nil {
		t.Fatal(err)
	}
	if _, err := offlineItems(queue.Records); err != nil {
		t.Fatal(err)
	}
	remote := queue.Notes[note.ID].RemoteID
	for i, want := range []string{"nota", "nota_editar", "apagado"} {
		var record noteRecord
		if err := json.Unmarshal(queue.Records[i], &record); err != nil ||
			record.Type != want || (i > 0 && record.Target != remote) {
			t.Fatalf("lote [%d] inconsistente: %+v (%v)", i, record, err)
		}
	}
}

func TestSincronizacaoEnviaSomenteNotaAutorizadaUmaVez(t *testing.T) {
	data := t.TempDir()
	state := filepath.Join(data, "estado.json")
	device := pairedDevice{
		DeviceID: "ACDEFGHJK7", Token: "fkd_teste", BookSecret: strings.Repeat("cd", 32), Account: "c_1234567890abcdef",
	}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		calls++
		var batch struct {
			Records []noteRecord `json:"registros"`
		}
		if request.URL.Path != "/lote" || request.Header.Get("Authorization") != "Bearer "+device.Token ||
			json.NewDecoder(request.Body).Decode(&batch) != nil || len(batch.Records) != 1 {
			t.Error("lote da nota inválido")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		note := batch.Records[0]
		if note.Type != "nota" || note.Comment != "Enviar esta nota" || note.Position == nil || *note.Position != 1200 {
			t.Error("o lote não contém exclusivamente a nota compartilhada")
		}
		json.NewEncoder(w).Encode(map[string]any{
			"hora_servidor": "2026-12-21T12:00:00Z",
			"resultados":    []recordReview{{ID: note.ID, Status: "aplicado"}},
		})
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
	b := &book{key: "livro"}
	if err := storeReadingNotes(data, b, []readingNote{
		{ID: "local", Text: "Só no Reader"},
		{ID: "enviar", Text: "Enviar esta nota", Sync: &readingNoteSync{
			Account: device.Account, BookKey: "k1:" + strings.Repeat("a", 32), Position: 1200, Version: 1, Changed: time.Now(),
		}},
	}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := sync.stageReadingNotes(data); err != nil {
			t.Fatal(err)
		}
		if _, err := sync.sendProgress(context.Background(), &shelf{}, false); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("o servidor recebeu %d lotes, esperava 1", calls)
	}
}
