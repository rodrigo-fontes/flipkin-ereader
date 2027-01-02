package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func pairCitationReader(t *testing.T, r *reader, device pairedDevice) {
	t.Helper()
	state := filepath.Join(r.data, "estado.json")
	if err := storePairedDevice(state, device); err != nil {
		t.Fatal(err)
	}
	r.integrationSync = &integrationSync{statePath: state, device: device, queue: progressCapture{
		filename: filepath.Join(r.data, "fila.json"), statePath: state, device: device.DeviceID,
	}}
	r.progressCapture = &r.integrationSync.queue
}

func TestCitacaoPorContaNoMesmoGrifo(t *testing.T) {
	data := t.TempDir()
	path := filepath.Join(data, "livro.epub")
	writeIntegrationEPUB(t, path, "Livro")
	b, err := openBook(path)
	if err != nil {
		t.Fatal(err)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := &reader{data: data, style: style, labels: translations["pt"], reading: true, panel: &testDisplay{}}
	r.useBookPages(path, b, paginate(b, style))
	selected := readingHighlight{Start: anchor{"chapter.xhtml", 0, 0}, End: anchor{"chapter.xhtml", 0, 10}}
	a := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_conta_a", BookSecret: strings.Repeat("ab", 32), Account: "c_1234567890abcdef"}
	other := pairedDevice{DeviceID: a.DeviceID, Token: "fkd_conta_b", BookSecret: strings.Repeat("cd", 32), Account: "c_234567890abcdef1"}
	pairCitationReader(t, r, a)
	if err := r.setHighlight(selected, true); err != nil {
		t.Fatal(err)
	}
	r.settings, r.highlightDraft = settingsHighlight, highlightSelection{value: selected, existing: true}
	if err := r.storeReadingCitation(); err != nil {
		t.Fatal(err)
	}
	if len(r.notes) != 1 || !r.hasReadingCitation() {
		t.Fatal("a citação de A não foi salva")
	}
	original := r.notes[0]
	checkA := func() {
		t.Helper()
		notes, err := loadReadingNotes(data, b)
		if err != nil {
			t.Fatal(err)
		}
		if len(notes) == 0 || notes[0].ID != original.ID || notes[0].Text != original.Text || notes[0].Deleted || notes[0].Hidden ||
			notes[0].Sync == nil || notes[0].Sync.Account != a.Account || notes[0].Sync.Version != 1 {
			t.Fatal("a citação original de A foi alterada")
		}
	}
	pairCitationReader(t, r, pairedDevice{DeviceID: a.DeviceID})
	if r.hasReadingCitation() {
		t.Error("sem conta não deve constar citação salva")
	}
	if err := r.setHighlight(selected, false); err != nil {
		t.Fatal(err)
	}
	checkA()
	pairCitationReader(t, r, other)
	if err := r.setHighlight(selected, true); err != nil {
		t.Fatal(err)
	}
	if r.hasReadingCitation() {
		t.Fatal("B não pode herdar a citação de A")
	}
	if err := r.setHighlight(selected, false); err != nil {
		t.Fatal(err)
	}
	checkA()
	if err := r.setHighlight(selected, true); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := r.storeReadingCitation(); err != nil {
			t.Fatal(err)
		}
	}
	if !r.hasReadingCitation() || len(r.notes) != 2 || r.notes[1].Sync.Account != other.Account || r.notes[1].ID == original.ID {
		t.Fatal("B precisa ter uma única citação própria")
	}
	ctx := context.Background()
	if err := r.touchHighlight(ctx, highlightSave.Min); err != nil || !r.highlightDraft.confirmRemoval {
		t.Fatalf("confirmação em B: %v", err)
	}
	pairCitationReader(t, r, a)
	if err := r.touchHighlight(ctx, highlightRemoveBoth.Min); err != nil {
		t.Fatal(err)
	}
	checkA()
	if !hasVisibleHighlight(r.highlights, selected, other.Account) || !hasVisibleHighlight(r.highlights, selected, a.Account) || r.notes[1].Deleted || r.highlightDraft.confirmRemoval {
		t.Fatal("a troca deve cancelar a confirmação de B")
	}
	pairCitationReader(t, r, other)
	if err := r.touchHighlight(ctx, highlightSave.Min); err != nil {
		t.Fatal(err)
	}
	if err := r.touchHighlight(ctx, highlightRemoveBoth.Min); err != nil {
		t.Fatal(err)
	}
	checkA()
	if hasVisibleHighlight(r.highlights, selected, other.Account) || !hasVisibleHighlight(r.highlights, selected, a.Account) || !r.notes[1].Deleted || r.notes[1].Sync.Version != 2 {
		t.Fatal("B não apagou a própria citação")
	}
	pairCitationReader(t, r, a)
	r.useBookPages(path, b, paginate(b, style))
	r.highlightDraft = highlightSelection{value: selected, existing: true}
	if !r.hasReadingCitation() {
		t.Fatal("ao retornar, A deve reconhecer a citação original")
	}
}
