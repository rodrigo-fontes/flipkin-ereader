package main

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// CR 900000003: dados 100% sintéticos. A conta A anota e salva citação pela
// própria tela; depois o aparelho é despareado e/ou pareado com a conta B.
func TestCadernoNaoMostraNotaDeOutraConta(t *testing.T) {
	const text = "Primeiro trecho. Segundo trecho."
	const segredo, local = "SEGREDO DA CONTA A", "Nota só no Reader"
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	state := filepath.Join(data, "estado.json")
	path := filepath.Join(data, "livro.epub")
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, content := range map[string]string{
		"META-INF/container.xml": `<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`,
		"book.opf":               `<package><metadata><title>Livro Sintético</title></metadata><manifest><item id="c" href="c.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="c"/></spine></package>`,
		"c.xhtml":                `<html><body><p>` + text + `</p></body></html>`,
	} {
		part, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		part.Write([]byte(content))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	a := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_conta_a", BookSecret: strings.Repeat("ab", 32), Account: "c_1234567890abcdef"}
	contaB := a
	contaB.Account, contaB.Token = "c_234567890abcdef1", "fkd_conta_b"
	ctx := context.Background()
	open := func(device pairedDevice) *reader {
		t.Helper()
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}
		client := &integrationSync{statePath: state, device: device, queue: progressCapture{
			filename: progressQueuePath(data, device.Account, device.DeviceID), statePath: state, device: device.DeviceID,
		}}
		r := &reader{data: data, style: style, labels: translations["pt"], reading: true, panel: &testDisplay{},
			integrationSync: client, progressCapture: &client.queue}
		if err := r.chooseBook(path); err != nil {
			t.Fatal(err)
		}
		return r
	}
	dump := func(who string, r *reader) {
		t.Helper()
		if err := r.openNotebook(ctx); err != nil {
			t.Fatal(err)
		}
		t.Logf("--- Caderno visto por %s", who)
		for _, item := range r.notebook {
			t.Logf("    [%s] %q", item.label, item.text)
		}
	}
	center := func(a image.Rectangle) image.Point { return a.Min.Add(a.Max).Div(2) }
	leaks := func(r *reader) (found []string) {
		for _, item := range r.notebook {
			if item.text == segredo || item.label == "Citação" {
				found = append(found, item.label+": "+item.text)
			}
		}
		return
	}

	href := open(a).book.chapters[0].href
	first := readingHighlight{Start: anchor{href, 0, 0}, End: anchor{href, 0, 16}}
	second := readingHighlight{Start: anchor{href, 0, 17}, End: anchor{href, 0, len(text)}}

	// Conta A: uma nota enviada ao FlipKin, uma só no Reader e uma citação.
	r := open(a)
	r.highlightDraft.value = first
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	r.noteForm.note.Text = segredo
	if err := r.saveReadingNote(ctx, false, true); err != nil {
		t.Fatal(err)
	}
	r.highlightDraft.value = second
	if err := r.openReadingNote(ctx); err != nil {
		t.Fatal(err)
	}
	r.noteForm.note.Text = local
	if err := r.saveReadingNote(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	if err := r.setHighlight(second, true); err != nil {
		t.Fatal(err)
	}
	r.highlightDraft = highlightSelection{value: second, existing: true}
	if err := r.storeReadingCitation(); err != nil {
		t.Fatal(err)
	}
	model := r.notes[slices.IndexFunc(r.notes, func(n readingNote) bool { return n.Text == segredo })]
	for i := range r.chaptersPerPage() {
		extra, synced := model, *model.Sync
		extra.ID, extra.Text, extra.Sync = fmt.Sprintf("extra-%d", i), segredo, &synced
		r.notes = append(r.notes, extra)
	}
	if err := storeReadingNotes(data, r.book, r.notes); err != nil {
		t.Fatal(err)
	}
	disk, err := os.ReadFile(notesPath(data, r.book))
	if err != nil {
		t.Fatal(err)
	}
	dump("conta A", r)
	wantA := slices.Clone(r.notebook)
	if err := r.touchNotebook(ctx, center(chaptersNext)); err != nil || r.notebookScreen != 1 {
		t.Fatalf("preparo: segunda página: tela %d, erro %v", r.notebookScreen, err)
	}
	if len(leaks(r)) != 2+r.chaptersPerPage() {
		t.Fatalf("preparo: a conta A deveria ver nota e citação: %+v", r.notebook)
	}
	// A deixa o Caderno aberto e o aparelho é despareado (fluxo real de logout).
	if err := r.integrationSync.clearPairing(false); err != nil {
		t.Fatal(err)
	}
	// Pintura seguinte: igual à de um Caderno aberto já sem conta.
	painted := r.notebookCanvas(image.Rectangle{})
	fresh := open(pairedDevice{DeviceID: a.DeviceID})
	if err := fresh.openNotebook(ctx); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(painted.Pix, fresh.notebookCanvas(image.Rectangle{}).Pix) {
		t.Error("Caderno que ficou aberto após o despareamento ainda pinta as notas de A")
	}
	// Toque seguinte, mesmo depois de uma repintura parcial: tela inteira
	// de novo, na primeira página, sem saltar para o item antigo.
	panel := r.panel.(*testDisplay)
	shown := len(panel.renders)
	if err := r.touchNotebook(ctx, center(r.chapterListRow(0))); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsNotebook || r.notebookScreen != 0 || len(panel.renders) != shown+1 || !panel.renders[shown] {
		t.Errorf("toque após o despareamento: ajuste %v, página %d, pinturas %v", r.settings, r.notebookScreen, panel.renders[shown:])
	}
	if got := leaks(r); len(got) != 0 {
		t.Errorf("Caderno que ficou aberto após o despareamento ainda mostra: %q", got)
	}
	// Grifo e nota só do Reader não têm conta e continuam.
	has := func(r *reader, label, value string) bool {
		return slices.ContainsFunc(r.notebook, func(e notebookEntry) bool { return e.label == label && e.text == value })
	}
	if !has(r, "Nota", local) || !has(r, "Grifo", "Segundo trecho.") {
		t.Errorf("sumiu item sem conta: %+v", r.notebook)
	}

	for _, c := range []struct {
		name   string
		device pairedDevice
	}{
		{"aparelho sem conta (logout/revendido)", pairedDevice{DeviceID: a.DeviceID}},
		{"conta B (troca de conta/novo dono)", contaB},
	} {
		r := open(c.device)
		dump(c.name, r)
		if !has(r, "Nota", local) || !has(r, "Grifo", "Segundo trecho.") {
			t.Errorf("%s: sumiu item sem conta: %+v", c.name, r.notebook)
		}
		if got := leaks(r); len(got) != 0 {
			t.Errorf("VAZOU para %s: %q", c.name, got)
		}
		// Caminhos irmãos que já filtram por conta (controle).
		r.highlightDraft.value = first
		if err := r.openReadingNote(ctx); err != nil {
			t.Fatal(err)
		}
		if r.noteForm.note.Text != "" {
			t.Errorf("formulário de nota mostrou %q para %s", r.noteForm.note.Text, c.name)
		}
		for _, note := range r.notes {
			if note.Text == segredo && note.visibleFor(r.readingNoteDestination()) {
				t.Errorf("sublinhado/menu mostraria a nota de A para %s", c.name)
			}
		}
	}

	// Pareamento ilegível: notas com dono ficam escondidas.
	r = open(a)
	if err := r.openNotebook(ctx); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, failed := r.readingNotePairing(); !failed {
		t.Fatal("preparo: a leitura do pareamento deveria falhar")
	}
	if err := r.openNotebook(ctx); err != nil {
		t.Fatal(err)
	}
	if got := leaks(r); len(got) != 0 || !has(r, "Nota", local) {
		t.Errorf("pareamento ilegível: %+v", r.notebook)
	}

	// A mesma conta volta: vê as suas, inclusive no Caderno que mostrava B,
	// e nada mudou no disco.
	r = open(contaB)
	if err := r.openNotebook(ctx); err != nil {
		t.Fatal(err)
	}
	if err := storePairedDevice(state, a); err != nil {
		t.Fatal(err)
	}
	if err := r.touchNotebook(ctx, center(r.chapterListRow(0))); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.notebook, wantA) {
		t.Errorf("a conta A não voltou a ver as suas: %+v", r.notebook)
	}
	if after, err := os.ReadFile(notesPath(data, r.book)); err != nil || !bytes.Equal(after, disk) {
		t.Errorf("o arquivo de notas mudou (erro %v)", err)
	}

	// Sincronização: a conta B não enfileira as anotações de A.
	r = open(contaB)
	if err := r.integrationSync.stageReadingNotes(data); err != nil {
		t.Fatal(err)
	}
	queue, err := r.integrationSync.queue.loadDeviceQueue()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("fila de envio da conta B: %d registros", len(queue.Records))
	if len(queue.Records) != 0 {
		t.Errorf("a conta B enfileirou anotações de A: %s", queue.Records)
	}
}
