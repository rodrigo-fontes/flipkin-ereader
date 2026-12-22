package main

import (
	"context"
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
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

func TestNotaPermiteCorrigirNoMeioSemPerderAcentosEAvisaNoLimite(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, labels: translations["pt"], panel: &testDisplay{},
		settings: settingsReadingNote, noteForm: readingNoteForm{note: readingNote{Text: "Café frio"}},
	}
	layout := r.readingNoteLayout()
	ctx := context.Background()
	textPoint := image.Pt(layout.input.Min.X+24+measure(style.detail, "Café"), layout.input.Min.Y+noteTextTop)
	if err := r.touchReadingNote(ctx, textPoint); err != nil {
		t.Fatal(err)
	}
	if at := r.noteForm.caretByte(); at != len("Café") {
		t.Fatalf("toque no texto posicionou o cursor em %d", at)
	}
	r.noteForm.eraseRune()
	r.noteForm.appendRune('ê')
	if r.noteForm.note.Text != "Cafê frio" {
		t.Fatalf("edição no meio chegou a %q", r.noteForm.note.Text)
	}

	r.noteForm = readingNoteForm{note: readingNote{Text: strings.Repeat("á", readingNoteLimit)}}
	full := r.readingNoteCanvas(image.Rectangle{})
	if err := r.touchReadingNote(ctx, keyErase.Min); err != nil {
		t.Fatal(err)
	}
	after := r.readingNoteCanvas(image.Rectangle{})
	notice := image.Rect(margin, 1415, right, 1500)
	if slices.Equal(full.SubImage(notice).(*image.Gray).Pix, after.SubImage(notice).(*image.Gray).Pix) {
		t.Fatal("o aviso de limite deve aparecer ao completar a nota e sumir depois de apagar")
	}
	if len(r.noteForm.note.Text) != (readingNoteLimit-1)*len("á") {
		t.Fatal("apagar precisa tirar um caractere completo")
	}
}

func TestNotaLongaPodeSerLidaPorInteiroComTecladoRecolhido(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	excerpt := strings.TrimSpace(strings.Repeat("O café chegou quente. ", 11))
	section := chapter{href: "c.xhtml", paragraphs: []string{excerpt}}
	b := &book{key: "teste", chapters: []chapter{section}}
	selected := readingHighlight{Start: anchor{section.href, 0, 0}, End: anchor{section.href, 0, len(excerpt)}}
	note := readingNote{ID: "nota", Range: selected, Text: strings.TrimSpace(strings.Repeat("WWW ", 240))}
	r := reader{data: t.TempDir(), book: b, style: style, labels: translations["pt"], panel: &testDisplay{}}
	r.highlightDraft.value = selected
	if err := storeReadingNotes(r.data, b, []readingNote{note}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := r.openReadingNote(ctx); err != nil || !r.noteForm.keyboardHidden {
		t.Fatalf("a nota existente deve abrir em leitura: %v", err)
	}
	layout := r.readingNoteLayout()
	var words []string
	for _, line := range layout.excerpt {
		words = append(words, strings.Fields(line.text)...)
	}
	if !slices.Equal(words, strings.Fields(excerpt)) || layout.pages < 2 {
		t.Fatal("o trecho deve aparecer inteiro e a nota longa deve ter paginação")
	}
	words = nil
	for page := 0; page < layout.pages; page++ {
		for _, line := range layout.text {
			words = append(words, strings.Fields(line.text)...)
		}
		if err := r.touchReadingNote(ctx, noteNext.Min.Add(image.Pt(10, 10))); err != nil {
			t.Fatal(err)
		}
		layout = r.readingNoteLayout()
	}
	if !slices.Equal(words, strings.Fields(note.Text)) {
		t.Fatal("a leitura paginada perdeu parte da nota")
	}
	if err := r.touchReadingNote(ctx, noteKeyboard.Min.Add(image.Pt(10, 10))); err != nil || r.noteForm.keyboardHidden {
		t.Fatalf("o teclado deve reabrir: %v", err)
	}
	if err := r.touchReadingNote(ctx, keySpace.Min.Add(image.Pt(10, 10))); err != nil || r.noteForm.note.Text != note.Text+" " {
		t.Fatalf("reabrir o teclado deve permitir editar sem substituir a nota: %v", err)
	}
	if err := r.touchReadingNote(ctx, footerArea.Min); err != nil || !r.noteForm.discard || r.noteForm.note.Text != note.Text+" " {
		t.Fatalf("Voltar precisa preservar a edição até que a pessoa confirme: %v", err)
	}
	_, _, keep := r.noteConfirmationLayout()
	if err := r.touchReadingNote(ctx, keep.Min); err != nil || r.noteForm.discard || r.noteForm.note.Text != note.Text+" " {
		t.Fatalf("Continuar editando deve recuperar o rascunho intacto: %v", err)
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

func TestRemoverGrifoRetiraCitacaoSemApagarNotaNoMesmoTrecho(t *testing.T) {
	text := "O café chegou quente."
	b := &book{key: "teste", length: len(text), chapters: []chapter{{href: "c.xhtml", paragraphs: []string{text}}}}
	selected := readingHighlight{Start: anchor{"c.xhtml", 0, 0}, End: anchor{"c.xhtml", 0, len(text)}}
	device := pairedDevice{DeviceID: "ACDEFGHJKM", Account: "c_1234567890abcdef", Token: "fkd_teste", BookSecret: strings.Repeat("cd", 32)}
	queue := offlineQueue{Notes: map[string]queuedNoteState{}}
	quote := readingNote{ID: "citacao", Range: selected, Text: text, Citation: true, Sync: &readingNoteSync{
		Account: device.Account, BookKey: "k1:bbbb", Position: 2500, Version: 1, Changed: time.Now(),
	}}
	if ok, err := stageReadingNote(&queue, device, quote); !ok || err != nil {
		t.Fatalf("enfileirar citação: %v", err)
	}
	note := readingNote{ID: "nota", Range: selected, Text: "Rever a tradução."}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{data: t.TempDir(), style: style, labels: translations["pt"], reading: true, panel: &testDisplay{}}
	state := filepath.Join(r.data, "estado.json")
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	client, err := newIntegrationSync(nil, state)
	if err != nil {
		t.Fatal(err)
	}
	r.integrationSync, r.progressCapture = client, &client.queue
	r.useBookPages(filepath.Join(r.data, "livro.epub"), b, paginate(b, style))
	r.notes = []readingNote{quote, note}
	if err := storeReadingNotes(r.data, b, r.notes); err != nil {
		t.Fatal(err)
	}
	if err := r.setHighlight(selected, true); err != nil {
		t.Fatal(err)
	}
	r.settings, r.highlightDraft = settingsHighlight, highlightSelection{value: selected, existing: true}
	ctx := context.Background()
	remove := highlightSave.Min.Add(image.Pt(12, 12))
	if err := r.touchHighlight(ctx, remove); err != nil || !r.highlightDraft.confirmRemoval || len(r.highlights) != 1 {
		t.Fatalf("o primeiro toque só deve pedir confirmação: %v", err)
	}
	if err := r.touchHighlight(ctx, remove); err != nil || r.highlightDraft.confirmRemoval || len(r.highlights) != 1 {
		t.Fatalf("um toque repetido deve cancelar a confirmação: %v", err)
	}
	if err := r.touchHighlight(ctx, remove); err != nil {
		t.Fatal(err)
	}
	if err := r.touchHighlight(ctx, highlightRemoveBoth.Min.Add(image.Pt(12, 12))); err != nil {
		t.Fatal(err)
	}
	if len(r.highlights) != 0 || len(r.notes) != 2 || !r.notes[0].Deleted || r.notes[1] != note {
		t.Fatalf("a remoção não preservou a nota: %+v", r.notes)
	}
	if ok, err := stageReadingNote(&queue, device, r.notes[0]); !ok || err != nil {
		t.Fatalf("enfileirar remoção da citação: %v", err)
	}
	var deletion noteRecord
	if err := json.Unmarshal(queue.Records[1], &deletion); err != nil || deletion.Type != "apagado" ||
		deletion.TargetType != "citacao" || deletion.Target != queue.Notes[quote.ID].RemoteID {
		t.Fatalf("remoção de citação inválida: %+v (%v)", deletion, err)
	}
}

func TestSincronizacaoEnviaSomenteNotaECitacaoAutorizadasUmaVez(t *testing.T) {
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
			json.NewDecoder(request.Body).Decode(&batch) != nil || len(batch.Records) != 2 {
			t.Error("lote de trechos inválido")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		note, quote := batch.Records[0], batch.Records[1]
		if note.Type != "nota" || note.Comment != "Enviar esta nota" || note.Position == nil || *note.Position != 1200 {
			t.Error("o lote não contém exclusivamente a nota compartilhada")
		}
		if quote.Type != "citacao" || quote.Text != "O café chegou quente." || quote.Comment != "" ||
			quote.Position == nil || *quote.Position != 2500 {
			t.Error("o lote não contém a citação compartilhada na posição correta")
		}
		json.NewEncoder(w).Encode(map[string]any{
			"hora_servidor": "2026-12-21T12:00:00Z",
			"resultados":    []recordReview{{ID: note.ID, Status: "aplicado"}, {ID: quote.ID, Status: "aplicado"}},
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
			EPUB: true, Account: device.Account, BookKey: "k1:" + strings.Repeat("a", 32), Position: 1200, Version: 1, Changed: time.Now(),
		}},
		{ID: "citacao", Text: "O café chegou quente.", Citation: true, Sync: &readingNoteSync{
			EPUB: true, Account: device.Account, BookKey: "k1:" + strings.Repeat("a", 32), Position: 2500, Version: 1, Changed: time.Now(),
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

func TestReciboDaNotaConfirmaSomenteARevisaoEnviada(t *testing.T) {
	device := pairedDevice{DeviceID: "ACDEFGHJKM", Account: "c_1234567890abcdef"}
	queue := offlineQueue{Format: offlineQueueFormat, Account: device.Account, Notes: map[string]queuedNoteState{}}
	note := readingNote{ID: "nota-local", Text: "Primeira versão", Sync: &readingNoteSync{
		Account: device.Account, BookKey: "k1:bbbb", Position: 2500, Version: 1, Changed: time.Now(),
	}}
	if ok, err := stageReadingNote(&queue, device, note); !ok || err != nil {
		t.Fatalf("enfileirar primeira versão: %v", err)
	}
	firstID := queue.Notes[note.ID].EventID
	note.Sync.Version++
	note.Text = "Segunda versão"
	if ok, err := stageReadingNote(&queue, device, note); !ok || err != nil {
		t.Fatalf("enfileirar segunda versão: %v", err)
	}
	secondID := queue.Notes[note.ID].EventID
	filename := filepath.Join(t.TempDir(), "fila.json")
	if err := storeOfflineQueue(filename, queue); err != nil {
		t.Fatal(err)
	}
	r := &reader{labels: translations["pt"], integrationSync: &integrationSync{device: device, queue: progressCapture{filename: filename}}}
	for _, sent := range []struct {
		id, seq, status, reason, label string
	}{
		{firstID, "000001", "aplicado", "", "A enviar"},
		{secondID, "000002", "aplicado", "", "Recebida pelo FlipKin"},
	} {
		index := 0
		if sent.id == secondID {
			index = 1
		}
		batch := batchPayload{ID: device.DeviceID + "-b-" + sent.seq, Records: queue.Records[index : index+1]}
		review, err := reviewBatchResults(batch, true, []recordReview{{ID: sent.id, Status: sent.status, Reason: sent.reason}})
		if err != nil {
			t.Fatal(err)
		}
		if err := updateOfflineQueue(filename, device.Account, batch, &review); err != nil {
			t.Fatal(err)
		}
		if label := r.annotationDelivery(note, r.annotationQueue()); label != sent.label {
			t.Errorf("recibo %s: rótulo %q, esperado %q", sent.id, label, sent.label)
		}
	}
	r.readingNoteWarning, r.readingWarning = note, r.pendingNoteWarning()
	if !r.refreshNoteWarning() || r.readingWarning != "Recebida pelo FlipKin" {
		t.Fatalf("o recibo deve substituir o aviso de envio pendente: %q", r.readingWarning)
	}
	if got := r.annotationDelivery(note, map[string]queuedNoteState{note.ID: {Version: note.Sync.Version, RemoteID: firstID}}); got != "Envio sem confirmação" {
		t.Fatalf("a fila antiga sem recibo deve ficar sem confirmação: %q", got)
	}
}
