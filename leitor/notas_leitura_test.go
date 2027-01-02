package main

import (
	"context"
	"encoding/json"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// darkPixels conta pixels de tinta na região, para provar que nada foi pintado.
func darkPixels(canvas *image.Gray, area image.Rectangle) int {
	total := 0
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if canvas.GrayAt(x, y).Y < 128 {
				total++
			}
		}
	}
	return total
}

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
	if err := r.touchReadingNote(ctx, footerArea.Min); err != nil || r.noteForm.discard || r.noteForm.note.Text != note.Text+" " {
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
	device := pairedDevice{DeviceID: "ACDEFGHJKM", Token: "fkd_teste", BookSecret: strings.Repeat("cd", 32), Account: "c_1234567890abcdef"}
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
	r.useBookPages(filepath.Join(r.data, "livro.epub"), b, paginate(b, style))
	pairCitationReader(t, &r, device)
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
			Account: device.Account, BookKey: "k1:" + strings.Repeat("a", 32), Position: 1200, Version: 1, Changed: time.Now(),
		}},
		{ID: "citacao", Text: "O café chegou quente.", Citation: true, Sync: &readingNoteSync{
			Account: device.Account, BookKey: "k1:" + strings.Repeat("a", 32), Position: 2500, Version: 1, Changed: time.Now(),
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

func TestNotasDaContaOriginalPreservadasAoTrocarDeConta(t *testing.T) {
	const text = "Primeiro trecho. Segundo trecho."
	b := &book{key: "troca", length: len(text), chapters: []chapter{{href: "c.xhtml", paragraphs: []string{text}}}}
	first := readingHighlight{Start: anchor{"c.xhtml", 0, 0}, End: anchor{"c.xhtml", 0, 16}}
	second := readingHighlight{Start: anchor{"c.xhtml", 0, 17}, End: anchor{"c.xhtml", 0, len(text)}}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	state := filepath.Join(data, "estado.json")
	a := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_conta_a", BookSecret: strings.Repeat("ab", 32), Account: "c_1234567890abcdef"}
	other := a
	other.Account, other.Token = "c_234567890abcdef1", "fkd_conta_b"
	dest := &readingNoteSync{Account: a.Account, BookKey: "k1:" + strings.Repeat("a", 32), Version: 1, Changed: time.Now().UTC()}
	if err := storeReadingNotes(data, b, []readingNote{
		{ID: "original-editada", Range: first, Text: "Original A", Sync: dest},
		{ID: "outra-de-a", Range: second, Text: "Outra nota A", Sync: dest},
	}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	open := func(device pairedDevice, selected readingHighlight) *reader {
		t.Helper()
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}
		client := &integrationSync{statePath: state, device: device, queue: progressCapture{
			filename: progressQueuePath(data, device.Account, device.DeviceID), statePath: state, device: device.DeviceID,
		}}
		r := &reader{data: data, style: style, labels: translations["pt"], reading: true, panel: &testDisplay{},
			integrationSync: client, progressCapture: &client.queue}
		r.useBookPages(filepath.Join(data, "livro.epub"), b, paginate(b, style))
		r.highlightDraft.value = selected
		if err := r.openReadingNote(ctx); err != nil {
			t.Fatal(err)
		}
		return r
	}

	// A conta B e o Reader sem conta veem o trecho da conta A vazio.
	r := open(other, first)
	if r.noteForm.note.ID != "" || r.noteForm.note.Text != "" {
		t.Fatalf("a conta B viu a nota da conta A: %+v", r.noteForm.note)
	}
	r = open(pairedDevice{DeviceID: a.DeviceID}, first)
	if r.noteForm.note.ID != "" || r.noteForm.note.Text != "" {
		t.Fatalf("o Reader sem conta viu a nota da conta A: %+v", r.noteForm.note)
	}

	// B cria nota própria no mesmo trecho sem tocar a de A.
	r = open(other, first)
	r.noteForm.note.Text = "Nota da conta B"
	if err := r.touchReadingNote(ctx, noteSave.Min); err != nil {
		t.Fatal(err)
	}
	notes, err := loadReadingNotes(data, b)
	if err != nil {
		t.Fatal(err)
	}
	original := slices.IndexFunc(notes, func(n readingNote) bool { return n.ID == "original-editada" })
	if original < 0 || notes[original].Text != "Original A" || notes[original].Sync == nil || notes[original].Sync.Version != 1 {
		t.Fatalf("a nota da conta A foi alterada pela conta B: %+v", notes)
	}
	own := slices.IndexFunc(notes, func(n readingNote) bool { return n.Text == "Nota da conta B" })
	if own < 0 {
		t.Fatalf("a nota da conta B não foi gravada: %+v", notes)
	}

	// A volta e vê a original, não a cópia de B.
	r = open(a, first)
	if r.noteForm.note.ID != "original-editada" || r.noteForm.note.Text != "Original A" {
		t.Fatalf("a conta A não encontrou a nota original: %+v", r.noteForm.note)
	}

	// A guarda de troca de pareamento com o formulário aberto continua: sem a
	// conta no meio da edição, o formulário fecha sem gravar nada e a nota
	// original não muda (#2790 — o texto não pode ficar exposto nem virar
	// cópia visível a outra conta).
	r = open(a, first)
	if err := storePairedDevice(state, pairedDevice{DeviceID: a.DeviceID}); err != nil {
		t.Fatal(err)
	}
	r.noteForm.note.Text = "Tentativa de cópia após sair da conta"
	if err := r.touchReadingNote(ctx, noteSave.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings == settingsReadingNote || r.noteForm.note.ID != "" {
		t.Fatalf("o formulário não fechou ao perder a conta: %+v", r.noteForm.note)
	}
	notes, err = loadReadingNotes(data, b)
	if err != nil {
		t.Fatal(err)
	}
	original = slices.IndexFunc(notes, func(n readingNote) bool { return n.ID == "original-editada" })
	copyLocal := slices.IndexFunc(notes, func(n readingNote) bool { return n.Text == "Tentativa de cópia após sair da conta" })
	if original < 0 || notes[original].Text != "Original A" || copyLocal >= 0 {
		t.Fatalf("a tentativa de cópia gravou ou alterou a original: %+v", notes)
	}

	// Com a troca de conta no meio da remoção, apagar é recusado e nenhuma
	// nota é escondida: o campo oculta_no_reader nunca é gravado.
	r = open(a, second)
	if r.noteForm.note.ID != "outra-de-a" {
		t.Fatalf("a conta A não abriu a segunda nota: %+v", r.noteForm.note)
	}
	if err := r.touchReadingNote(ctx, noteDelete.Min); err != nil {
		t.Fatal(err)
	}
	if err := storePairedDevice(state, other); err != nil {
		t.Fatal(err)
	}
	if err := r.touchReadingNote(ctx, noteConfirm.Min); err != nil {
		t.Fatal(err)
	}
	notes, err = loadReadingNotes(data, b)
	if err != nil {
		t.Fatal(err)
	}
	for _, note := range notes {
		if note.Hidden {
			t.Fatalf("oculta_no_reader foi gravada: %+v", note)
		}
		if note.ID == "outra-de-a" && (note.Deleted || note.Text != "Outra nota A") {
			t.Fatalf("a troca de conta no meio da remoção apagou a nota: %+v", note)
		}
	}
	if slices.IndexFunc(notes, func(n readingNote) bool { return n.ID == "outra-de-a" }) < 0 {
		t.Fatalf("a nota da conta A sumiu: %+v", notes)
	}
}

func TestNotaFechaSemExporQuandoPareamentoCaiComFormularioAberto(t *testing.T) {
	const text = "Trecho com segredo da conta."
	b := &book{key: "revoga", length: len(text), chapters: []chapter{{href: "c.xhtml", paragraphs: []string{text}}}}
	excerpt := readingHighlight{Start: anchor{"c.xhtml", 0, 0}, End: anchor{"c.xhtml", 0, 16}}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	state := filepath.Join(data, "estado.json")
	a := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_conta_a", BookSecret: strings.Repeat("ab", 32), Account: "c_1234567890abcdef"}
	dest := &readingNoteSync{Account: a.Account, BookKey: "k1:" + strings.Repeat("a", 32), Version: 1, Changed: time.Now().UTC()}
	if err := storeReadingNotes(data, b, []readingNote{{ID: "secreta", Range: excerpt, Text: "segredo de A", Sync: dest}}); err != nil {
		t.Fatal(err)
	}
	if err := storePairedDevice(state, a); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	client := &integrationSync{statePath: state, device: a, queue: progressCapture{
		filename: progressQueuePath(data, a.Account, a.DeviceID), statePath: state, device: a.DeviceID,
	}}
	r := &reader{data: data, style: style, labels: translations["pt"], reading: true, panel: &testDisplay{},
		integrationSync: client, progressCapture: &client.queue}
	r.useBookPages(filepath.Join(data, "livro.epub"), b, paginate(b, style))
	r.highlightDraft.value = excerpt
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	if r.noteForm.note.ID != "secreta" {
		t.Fatalf("a nota não abriu na conta dona: %+v", r.noteForm.note)
	}

	// Pareada com a conta dona, a repintura mantém o formulário aberto.
	if canvas := r.readingNoteCanvas(image.Rectangle{}); canvas == nil || r.settings != settingsReadingNote {
		t.Fatal("o formulário fechou ainda pareado com a conta dona")
	}

	// A sincronização no repouso reconhece a revogação e limpa o pareamento.
	if err := storePairedDevice(state, pairedDevice{DeviceID: a.DeviceID}); err != nil {
		t.Fatal(err)
	}

	// Ao acordar, a primeira repintura fecha o formulário em vez de pintar o texto.
	r.readingNoteCanvas(image.Rectangle{})
	if r.settings == settingsReadingNote || r.noteForm.note.ID != "" || r.noteForm.note.Text != "" {
		t.Fatalf("o texto seguiu exposto após a revogação: %+v", r.noteForm.note)
	}

	// Mesmo desfecho pelo toque: nada é gravado e a original fica intacta.
	if err := storePairedDevice(state, a); err != nil {
		t.Fatal(err)
	}
	r.highlightDraft.value = excerpt
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	if err := storePairedDevice(state, pairedDevice{DeviceID: a.DeviceID}); err != nil {
		t.Fatal(err)
	}
	if err := r.touchReadingNote(ctx, noteSave.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings == settingsReadingNote {
		t.Fatal("o toque não fechou o formulário exposto")
	}
	notes, err := loadReadingNotes(data, b)
	if err != nil || len(notes) != 1 || notes[0].ID != "secreta" || notes[0].Text != "segredo de A" || notes[0].Sync == nil {
		t.Fatalf("a nota original mudou: %+v (%v)", notes, err)
	}
}

func TestNotaSobreviveAFalhaDeLeituraDoPareamento(t *testing.T) {
	const text = "Trecho com segredo da conta."
	b := &book{key: "falha-leitura", length: len(text), chapters: []chapter{{href: "c.xhtml", paragraphs: []string{text}}}}
	excerpt := readingHighlight{Start: anchor{"c.xhtml", 0, 0}, End: anchor{"c.xhtml", 0, 16}}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	state := filepath.Join(data, "estado.json")
	a := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_conta_a", BookSecret: strings.Repeat("ab", 32), Account: "c_1234567890abcdef"}
	dest := &readingNoteSync{Account: a.Account, BookKey: "k1:" + strings.Repeat("a", 32), Version: 1, Changed: time.Now().UTC()}
	if err := storeReadingNotes(data, b, []readingNote{{ID: "secreta", Range: excerpt, Text: "segredo de A", Sync: dest}}); err != nil {
		t.Fatal(err)
	}
	if err := storePairedDevice(state, a); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	client := &integrationSync{statePath: state, device: a, queue: progressCapture{
		filename: progressQueuePath(data, a.Account, a.DeviceID), statePath: state, device: a.DeviceID,
	}}
	r := &reader{data: data, style: style, labels: translations["pt"], reading: true, panel: &testDisplay{},
		integrationSync: client, progressCapture: &client.queue}
	r.useBookPages(filepath.Join(data, "livro.epub"), b, paginate(b, style))
	r.highlightDraft.value = excerpt
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	if r.noteForm.note.ID != "secreta" {
		t.Fatalf("a nota não abriu na conta dona: %+v", r.noteForm.note)
	}

	// A leitura do pareamento falha (arquivo corrompido): não é troca nem
	// revogação, então o formulário e o texto digitado ficam guardados —
	// mas o texto não aparece na tela enquanto a conta não puder ser confirmada.
	normal := r.readingNoteCanvas(image.Rectangle{})
	if normal == nil || r.settings != settingsReadingNote {
		t.Fatal("o formulário fechou ainda pareado com a conta dona")
	}
	areaTexto := image.Rect(margin, 220, right, 380)
	if darkPixels(normal, areaTexto) == 0 {
		t.Fatal("o trecho e o texto não pintaram no formulário normal")
	}
	if err := os.WriteFile(state, []byte("{corrompido"), 0600); err != nil {
		t.Fatal(err)
	}
	oculto := r.readingNoteCanvas(image.Rectangle{})
	if oculto == nil || r.settings != settingsReadingNote {
		t.Fatal("a falha de leitura fechou o formulário")
	}
	if darkPixels(oculto, areaTexto) != 0 {
		t.Fatal("o texto pintou durante a falha de leitura")
	}
	if r.noteForm.note.Text != "segredo de A" {
		t.Fatalf("o texto guardado mudou na falha: %q", r.noteForm.note.Text)
	}

	// Tocar em Salvar durante a falha não grava nada: nenhuma cópia sem
	// vínculo da nota de A pode parar no disco, visível a outra conta.
	if err := r.touchReadingNote(ctx, noteSave.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsReadingNote || r.noteForm.note.ID != "secreta" {
		t.Fatalf("o toque em Salvar na falha mexeu no formulário: %+v", r.noteForm.note)
	}
	notes, err := loadReadingNotes(data, b)
	if err != nil || len(notes) != 1 || notes[0].ID != "secreta" || notes[0].Text != "segredo de A" || notes[0].Sync == nil {
		t.Fatalf("o toque em Salvar na falha gravou no disco: %+v (%v)", notes, err)
	}

	// Arquivo ausente não é falha: é sem pareamento, e o formulário fecha.
	if err := os.Remove(state); err != nil {
		t.Fatal(err)
	}
	r.readingNoteCanvas(image.Rectangle{})
	if r.settings == settingsReadingNote || r.noteForm.note.Text != "" {
		t.Fatalf("o arquivo ausente manteve o formulário aberto: %+v", r.noteForm.note)
	}

	// Reaberta na conta dona, a nota fecha ao aparecer outra conta legível.
	if err := storePairedDevice(state, a); err != nil {
		t.Fatal(err)
	}
	r.highlightDraft.value = excerpt
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}

	// Recuperada a leitura com a mesma conta, o formulário segue aberto.
	if canvas := r.readingNoteCanvas(image.Rectangle{}); canvas == nil || r.settings != settingsReadingNote {
		t.Fatal("o formulário fechou com a conta dona de volta")
	}

	// Mas se a leitura recuperada mostra outra conta, o texto não aparece:
	// a privacidade vale na primeira repintura legível.
	outra := pairedDevice{DeviceID: a.DeviceID, Token: "fkd_conta_b", BookSecret: strings.Repeat("cd", 32), Account: "c_fedcba0987654321"}
	if err := storePairedDevice(state, outra); err != nil {
		t.Fatal(err)
	}
	r.readingNoteCanvas(image.Rectangle{})
	if r.settings == settingsReadingNote || r.noteForm.note.Text != "" {
		t.Fatalf("o texto seguiu exposto com outra conta pareada: %+v", r.noteForm.note)
	}

	// E o despareamento legítimo (token vazio, arquivo íntegro) também fecha.
	if err := storePairedDevice(state, a); err != nil {
		t.Fatal(err)
	}
	r.highlightDraft.value = excerpt
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	if err := storePairedDevice(state, pairedDevice{DeviceID: a.DeviceID}); err != nil {
		t.Fatal(err)
	}
	r.readingNoteCanvas(image.Rectangle{})
	if r.settings == settingsReadingNote {
		t.Fatal("o despareamento legítimo não fechou o formulário")
	}
	notes, err = loadReadingNotes(data, b)
	if err != nil || len(notes) != 1 || notes[0].Text != "segredo de A" {
		t.Fatalf("a nota original mudou: %+v (%v)", notes, err)
	}
}

func TestNotaApagadaAntesDoEnvioNaoBloqueiaPrimeiroRegistro(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fila.json")
	device := pairedDevice{DeviceID: "ACDEFGHJK7", Account: "c_1234567890abcdef"}
	queue, _, err := readOfflineQueue(path, device.Account)
	if err != nil {
		t.Fatal(err)
	}
	queue.Notes = make(map[string]queuedNoteState)
	dest := &readingNoteSync{Account: device.Account, BookKey: "k1:" + strings.Repeat("a", 32), Version: 2, Changed: time.Now().UTC()}
	deleted := readingNote{ID: "apagada", Sync: dest, Deleted: true}
	if changed, err := stageReadingNote(&queue, device, deleted); changed || err != nil || len(queue.Notes) != 0 {
		t.Fatalf("nota sem ID remoto alterou a fila: %+v (%v)", queue, err)
	}

	// Estado persistido por versões anteriores ao apagar a primeira nota.
	queue.Notes[deleted.ID] = queuedNoteState{Version: dest.Version}
	if err := storeOfflineQueue(path, queue); err != nil {
		t.Fatal(err)
	}
	queue, items, err := loadOfflineQueue(path, device.Account)
	if err != nil || len(items) != 0 || queue.Notes[deleted.ID].Version != dest.Version {
		t.Fatalf("fila legada não abriu com sua marca de exclusão: %+v (%v)", queue, err)
	}
	if _, _, err := loadOfflineQueue(path, "c_234567890abcdef1"); err == nil {
		t.Fatal("a fila legada foi aceita para outra conta")
	}
	active := readingNote{ID: "ativa", Text: "Primeira nota a enviar", Sync: dest}
	if changed, err := stageReadingNote(&queue, device, active); !changed || err != nil {
		t.Fatalf("primeira nota após recuperação: %v", err)
	}
	if err := storeOfflineQueue(path, queue); err != nil {
		t.Fatal(err)
	}
	queue, items, err = loadOfflineQueue(path, device.Account)
	if err != nil || queue.Device != device.DeviceID || queue.LastSequence != 1 || len(items) != 1 {
		t.Fatalf("fila recuperada inválida: %+v (%v)", queue, err)
	}
}

func TestNotaSoNoReaderComContaGravaDonoLocalSemSubirEInvisivelParaOutraConta(t *testing.T) {
	const paragraph = "Há lembranças que só valem enquanto ninguém mais as lê por cima do nosso ombro."
	section := chapter{href: "c.xhtml", paragraphs: []string{paragraph}}
	b := &book{key: "nota-local-dono", length: len(paragraph), chapters: []chapter{section}}
	selected := readingHighlight{
		Start: anchor{section.href, 0, strings.Index(paragraph, "só valem")},
		End:   anchor{section.href, 0, strings.Index(paragraph, "ombro") + len("ombro")},
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	state := filepath.Join(data, "estado.json")
	contaA := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_a", BookSecret: strings.Repeat("ab", 32), Account: "c_1234567890abcdef"}
	contaB := pairedDevice{DeviceID: contaA.DeviceID, Token: "fkd_b", BookSecret: strings.Repeat("cd", 32), Account: "c_234567890abcdef1"}
	ctx := context.Background()

	open := func(dev pairedDevice) *reader {
		t.Helper()
		if err := storePairedDevice(state, dev); err != nil {
			t.Fatal(err)
		}
		client := &integrationSync{statePath: state, device: dev, queue: progressCapture{
			filename: progressQueuePath(data, dev.Account, dev.DeviceID), statePath: state, device: dev.DeviceID,
		}}
		r := &reader{data: data, style: style, labels: translations["pt"], reading: true, panel: &testDisplay{},
			integrationSync: client, progressCapture: &client.queue}
		r.useBookPages(filepath.Join(data, "livro.epub"), b, paginate(b, style))
		return r
	}

	r := open(contaA)
	cleanPage := r.readingCanvas(false)
	r.highlightDraft.value = selected
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	r.noteForm.note.Text = "Lembrança da casa da avó em Campinas"
	// Toca em noteSave ("Salvar só no Reader"), não em noteSyncSave.
	if err := r.touchReadingNote(ctx, noteSave.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	r.readingWarning = ""
	notes, err := loadReadingNotes(data, b)
	if err != nil || len(notes) != 1 || notes[0].Sync != nil {
		t.Fatalf("nota só no Reader deveria ter Sync=nil: %+v (%v)", notes, err)
	}
	rawNotes, err := os.ReadFile(notesPath(data, b))
	if err != nil || !strings.Contains(string(rawNotes), `"conta":"`+contaA.Account+`"`) {
		t.Fatalf("nota só no Reader deveria gravar conta_ref local em disco: %s (%v)", rawNotes, err)
	}
	if err := r.integrationSync.stageReadingNotes(data); err != nil {
		t.Fatal(err)
	}
	if queue, err := r.integrationSync.queue.loadDeviceQueue(); err != nil || len(queue.Records) != 0 {
		t.Fatalf("nota só no Reader entrou na fila de envio ao servidor: %+v (%v)", queue.Records, err)
	}
	underlinedPage := r.readingCanvas(false)
	if string(underlinedPage.Pix) == string(cleanPage.Pix) {
		t.Fatal("sublinhado da nota só no Reader não pintou para a conta A")
	}

	// Sem conta e na conta B: sublinhado oculto, formulário vazio e Caderno vazio.
	for name, dev := range map[string]pairedDevice{
		"sem conta": {DeviceID: contaA.DeviceID},
		"conta B":   contaB,
	} {
		other := open(dev)
		if string(other.readingCanvas(false).Pix) != string(cleanPage.Pix) {
			t.Fatalf("sublinhado da nota só no Reader vazou para %s", name)
		}
		other.highlightDraft.value = selected
		if err := other.openReadingNote(ctx); err != nil {
			t.Fatal(err)
		}
		if other.noteForm.note.ID != "" || other.noteForm.note.Text != "" {
			t.Fatalf("editor abriu nota só no Reader de A para %s: %+v", name, other.noteForm.note)
		}
		if entries := other.notebookEntries(other.readingNoteDestination()); len(entries) != 0 {
			t.Fatalf("Caderno mostrou nota só no Reader de A para %s: %+v", name, entries)
		}
	}

	// Reconectando a conta A: nota e sublinhado voltam intactos.
	back := open(contaA)
	if string(back.readingCanvas(false).Pix) != string(underlinedPage.Pix) {
		t.Fatal("sublinhado da nota só no Reader não voltou para a conta A")
	}
	back.highlightDraft.value = selected
	if err := back.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	if back.noteForm.note.Text != "Lembrança da casa da avó em Campinas" {
		t.Fatalf("conta A não recuperou sua nota só no Reader: %+v", back.noteForm.note)
	}
}
