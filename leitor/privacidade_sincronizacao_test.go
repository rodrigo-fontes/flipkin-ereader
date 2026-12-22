package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readerForPrivacyTest(t *testing.T) *reader {
	t.Helper()
	dir := t.TempDir()
	state := filepath.Join(dir, "estado.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef", BookSecret: strings.Repeat("ab", 32)}
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	return &reader{integrationSync: client, progressCapture: &client.queue, data: dir, position: filepath.Join(dir, "posicao.json")}
}

func TestArquivosLocaisSemCapturaNotaRemotaOuCabecalhoPet(t *testing.T) {
	r := readerForPrivacyTest(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/pet" || req.Header.Values("X-FK-Livro") != nil {
			t.Error("o pedido do pet identificou um arquivo local")
		}
		json.NewEncoder(w).Encode(map[string]any{"hora_servidor": time.Now(), "versao": "sem_pet", "sem_pet": true, "png_bytes": 0})
	}))
	defer server.Close()
	api, err := newDeviceAPI(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api.client.Transport = server.Client().Transport
	r.integrationSync.api = api
	ctx := context.Background()
	for _, name := range []string{"pessoal.TxT", "local.PDF"} {
		r.bookPath = filepath.Join(r.data, name)
		if err := os.WriteFile(r.bookPath, []byte("Texto local"), 0600); err != nil {
			t.Fatal(err)
		}
		r.book, err = openReaderBookContext(ctx, filepath.Join(r.data, "pessoal.TxT"))
		if err != nil {
			t.Fatal(err)
		}
		at := anchor{Chapter: r.book.chapters[0].href}
		if err := storeAnchor(r.position, at); err != nil {
			t.Fatal(err)
		}
		// Inclusive se uma chave de captura anterior ainda estiver na memória.
		r.captureKey = "md5p:" + strings.Repeat("a", 32)
		if err := r.captureSavedProgress(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(r.progressCapture.filename); !os.IsNotExist(err) {
			t.Fatal("arquivo local entrou na fila")
		}
		if _, err := r.currentAnnotationSync(at); err == nil || r.canSyncReadingNote() {
			t.Fatal("nota de um arquivo local com destino remoto")
		}
		if err := r.integrationSync.refreshPet(ctx, &shelf{books: []shelfBook{{path: r.bookPath}}}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLegadoSoEnviaEPUBConfirmadoAposLimiteDoLote(t *testing.T) {
	r := readerForPrivacyTest(t)
	client := r.integrationSync
	d := client.device
	epub, txt := filepath.Join(r.data, "livro.EPUB"), filepath.Join(r.data, "local.txt")
	writeIntegrationEPUB(t, epub, "Livro confirmado")
	if err := os.WriteFile(txt, []byte("Texto local"), 0600); err != nil {
		t.Fatal(err)
	}
	volume, err := openBook(epub)
	if err != nil {
		t.Fatal(err)
	}
	wireKey := petBookKey(epub, d.BookSecret)
	localKey := localBookKey(txt, d.BookSecret)
	queue := offlineQueue{Format: offlineQueueFormat, Device: d.DeviceID, Account: d.Account}
	add := func(key string) {
		queue.LastSequence++
		record, err := json.Marshal(newProgressRecord(d.DeviceID, queue.LastSequence, key, 124, time.Now()))
		if err != nil {
			t.Fatal(err)
		}
		queue.Records = append(queue.Records, record)
	}
	for range batchCount + 1 {
		add(localKey)
	}
	add(volume.partialKey)
	add("md5p:" + strings.Repeat("0", 32))
	add(wireKey)
	if err := storeOfflineQueue(client.queue.filename, queue); err != nil {
		t.Fatal(err)
	}
	if client.pendingAutoProgress() {
		t.Fatal("legado sozinho não deve armar o despertador")
	}
	ctx := context.Background()
	library := &shelf{books: []shelfBook{{path: txt}, {path: epub}}}
	batch, held, err := client.progressBatch(ctx, library)
	if err != nil || held != batchCount+2 || len(batch.Records) != 2 || batch.ID != d.DeviceID+"-b-000102" {
		t.Fatalf("lote do legado = %q, registros=%d, retidos=%d, erro=%v", batch.ID, len(batch.Records), held, err)
	}
	// Uma cópia local com a mesma chave torna a identificação ambígua.
	copyPath := filepath.Join(r.data, "copia.pdf")
	if err := os.Link(epub, copyPath); err != nil {
		t.Fatal(err)
	}
	ambiguous := &shelf{books: []shelfBook{{path: epub}, {path: copyPath}}}
	if batch, _, err := client.progressBatch(ctx, ambiguous); err != nil || len(batch.Records) != 0 {
		t.Fatal("origem ambígua não deve ser enviada")
	}
	review, err := reviewBatchResults(batch, true, []recordReview{{ID: d.DeviceID + "-000102", Status: "aplicado"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := updateOfflineQueue(client.queue.filename, d.Account, batch, &review); err != nil {
		t.Fatal(err)
	}
	saved, _, err := loadOfflineQueue(client.queue.filename, d.Account)
	if err != nil || saved.LastSequence != queue.LastSequence || len(saved.Records) != len(queue.Records)-1 {
		t.Fatal("a confirmação parcial alterou itens retidos ou a sequência")
	}
	remaining, held, err := client.progressBatch(ctx, library)
	if err != nil || held != batchCount+2 || len(remaining.Records) != 1 || remaining.ID != d.DeviceID+"-b-000104" {
		t.Fatal("não foi possível retomar a fila antiga")
	}
}

func TestCapturaEPUBSobreviveARemocaoSemExporOrigem(t *testing.T) {
	r := readerForPrivacyTest(t)
	r.bookPath = filepath.Join(r.data, "exemplo.epub")
	writeIntegrationEPUB(t, r.bookPath, "Livro")
	var err error
	r.book, err = openBook(r.bookPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := storeAnchor(r.position, anchor{Chapter: r.book.chapters[0].href}); err != nil {
		t.Fatal(err)
	}
	if err := r.captureSavedProgress(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(r.bookPath); err != nil {
		t.Fatal(err)
	}
	client := r.integrationSync
	if !client.pendingAutoProgress() {
		t.Fatal("a captura de EPUB deve ser elegível para envio automático")
	}
	batch, held, err := client.progressBatch(context.Background(), &shelf{})
	if err != nil || held != 0 || len(batch.Records) != 1 || strings.Contains(string(batch.Records[0]), "origem_epub") {
		t.Fatalf("a captura perdeu a origem local ou expôs a marca no registro: %v", err)
	}
	review, err := reviewBatchResults(batch, true, []recordReview{{ID: client.device.DeviceID + "-000001", Status: "aplicado"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := updateOfflineQueue(client.queue.filename, client.device.Account, batch, &review); err != nil {
		t.Fatal(err)
	}
	if client.pendingAutoProgress() {
		t.Fatal("a confirmação deixou a marca de origem na fila")
	}
}

func TestNotaEPUBSozinhaPodeDispararEnvioEmRepouso(t *testing.T) {
	r := readerForPrivacyTest(t)
	client := r.integrationSync
	note := readingNote{
		ID: "nota", Text: "Uma nota para o app.",
		Sync: &readingNoteSync{
			EPUB: true, Account: client.device.Account, BookKey: "k1:" + strings.Repeat("a", 32),
			Version: 1, Changed: time.Now(),
		},
	}
	if err := storeReadingNotes(r.data, &book{key: "teste"}, []readingNote{note}); err != nil {
		t.Fatal(err)
	}
	if client.pendingAutoProgress() {
		t.Fatal("o caso deve começar sem eventos na fila")
	}
	if !client.hasRestSyncWork(r.data) {
		t.Fatal("uma nota elegível deve ser preparada para envio em repouso")
	}
}

func TestExclusaoAntesDaPrimeiraCapturaNaoInvalidaFila(t *testing.T) {
	r := readerForPrivacyTest(t)
	client := r.integrationSync
	deleted := readingNote{ID: "removida", Deleted: true, Sync: &readingNoteSync{Account: client.device.Account, Version: 2}}
	if err := storeReadingNotes(r.data, &book{key: "teste"}, []readingNote{deleted}); err != nil {
		t.Fatal(err)
	}
	if err := client.stageReadingNotes(r.data); err != nil {
		t.Fatal(err)
	}
	if err := client.queue.store("md5p:"+strings.Repeat("a", 32), 100, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestNotaECitacaoDaContaOriginalFicamIntactasAoTrocarConta(t *testing.T) {
	r := readerForPrivacyTest(t)
	owner := r.integrationSync.device
	other := owner
	other.Account = "c_0000000000000002"
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r.style, r.labels, r.panel, r.reading = style, translations["pt"], &testDisplay{}, true
	text := "Uma página inteira."
	b := &book{key: "teste", length: len(text), chapters: []chapter{{href: "c.xhtml", paragraphs: []string{text}}}}
	r.useBookPages(filepath.Join(r.data, "livro.epub"), b, paginate(b, style))
	selected := readingHighlight{Start: anchor{"c.xhtml", 0, 0}, End: anchor{"c.xhtml", 0, len(text)}}
	destination := &readingNoteSync{EPUB: true, Account: owner.Account, BookKey: "k1:" + strings.Repeat("a", 32), Version: 1, Changed: time.Now()}
	note := readingNote{ID: "nota", Text: "Original", Sync: destination, Range: selected}
	quote := readingNote{ID: "citacao", Text: text, Sync: destination, Range: selected, Citation: true}
	r.notes = []readingNote{note, quote}
	if err := storeReadingNotes(r.data, b, r.notes); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, device := range []pairedDevice{other, {DeviceID: owner.DeviceID}} {
		if err := storePairedDevice(r.integrationSync.statePath, device); err != nil {
			t.Fatal(err)
		}
		r.integrationSync.device = device
		r.settings, r.highlightDraft = settingsHighlight, highlightSelection{value: selected, existing: true}
		if err := r.openReadingNote(ctx); err != nil || r.settings == settingsReadingNote || r.settingsNotice != r.annotationOwnerNotice() {
			t.Fatalf("o formulário permitiu editar a nota de outra conta: %v", err)
		}
		// A troca também pode ocorrer quando o formulário já estiver aberto.
		r.settings = settingsReadingNote
		r.noteForm = readingNoteForm{note: note, syncAccount: owner.Account}
		r.noteForm.note.Text = "Alterada"
		for _, remove := range []bool{false, true} {
			if err := r.saveReadingNote(ctx, remove, false); err != nil {
				t.Fatal(err)
			}
		}
		if err := r.removeReadingCitation(selected); err != errDeviceStateChanged {
			t.Fatalf("a remoção da citação não foi bloqueada: %v", err)
		}
		saved, err := loadReadingNotes(r.data, b)
		if err != nil || len(saved) != 2 || saved[0].Text != note.Text || saved[0].Sync.Version != 1 || saved[0].Deleted || saved[1].Deleted {
			t.Fatal("uma anotação da conta original mudou")
		}
	}
}

func TestCadernoProtegeTextoDasAnotacoesDeOutraConta(t *testing.T) {
	r := readerForPrivacyTest(t)
	owner := r.integrationSync.device
	text := "Uma página."
	r.book = &book{chapters: []chapter{{href: "c.xhtml", paragraphs: []string{text}}}}
	r.bookPath = "livro.epub"
	selected := readingHighlight{Start: anchor{Chapter: "c.xhtml"}, End: anchor{Chapter: "c.xhtml", Byte: len(text)}}
	r.highlights = []readingHighlight{selected}
	r.notes = []readingNote{
		{ID: "privada", Range: selected, Text: "Texto da conta original", Sync: &readingNoteSync{Account: owner.Account}},
		{ID: "local", Range: selected, Text: "Nota só no Reader"},
	}
	r.notebookAccount = r.readingNoteDestination()
	r.notebook = r.notebookEntries(r.notebookAccount)
	if len(r.notebook) != 3 || r.notebook[1].text != r.notes[0].Text {
		t.Fatalf("a conta original deve ver sua anotação: %+v", r.notebook)
	}
	other := owner
	other.Account = "c_0000000000000002"
	for _, device := range []pairedDevice{other, {DeviceID: owner.DeviceID}} {
		if err := storePairedDevice(r.integrationSync.statePath, device); err != nil {
			t.Fatal(err)
		}
		r.integrationSync.device = device
		r.refreshNotebookAccount()
		if len(r.notebook) != 2 || r.notebook[0].text != text || r.notebook[1].text != r.notes[1].Text {
			t.Fatalf("só o grifo e a nota local devem aparecer: %+v", r.notebook)
		}
	}
	if err := storePairedDevice(r.integrationSync.statePath, owner); err != nil {
		t.Fatal(err)
	}
	r.integrationSync.device = owner
	if !r.refreshNotebookAccount() || len(r.notebook) != 3 {
		t.Fatal("a conta original deve voltar a ver a anotação preservada")
	}
}
