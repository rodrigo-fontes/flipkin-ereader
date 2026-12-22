package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEPUBExtrasAbremSomenteRecursosDoArquivo(t *testing.T) {
	source := strings.Join([]string{
		"<html xmlns:epub='http://www.idpf.org/2007/ops'><body>",
		"<p>Texto <a epub:type='noteref' href='../notas.xhtml#n1'>1</a>.</p>",
		"<a href='https://example.com/n.html#note-2' role='doc-noteref'>2</a>",
		"<a href='../../../outside#note-3' role='doc-noteref'>3</a>",
		"<a href='#um-capitulo'>Sumário</a>",
		"<img src='figura.jpg' alt='Mapa da costa'/>",
		"<img src='figura.jpg'/>",
		"</body></html>",
	}, "")
	items, err := epubExtraItems([]byte(source), "EPUB/texto/capitulo.xhtml")
	if err != nil || len(items) != 2 || items[0].file != "EPUB/notas.xhtml" || items[0].fragment != "n1" ||
		items[1].file != "EPUB/texto/figura.jpg" || items[1].label != "Mapa da costa" {
		t.Fatalf("itens inesperados: %+v, %v", items, err)
	}
	note, err := epubNote([]byte("<aside id='n1'><p>Uma nota.</p><p>Outra linha.</p><a role='doc-backlink'>Voltar</a></aside>"), "n1")
	if err != nil || note != "Uma nota. Outra linha." {
		t.Fatalf("nota encontrada: %q, %v", note, err)
	}
}

func TestLembreteLocalReapareceSemTrocarAncora(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	section := chapter{href: "cap.xhtml", paragraphs: []string{strings.Repeat("Algumas palavras sobre o mar. ", 800)}}
	volume := &book{title: "Leitura", key: "lembrete", chapters: []chapter{section}, length: len(section.paragraphs[0]) + 1}
	r := reader{style: style, labels: translations["pt"], language: "pt", data: t.TempDir(), panel: &testDisplay{}, reading: true}
	r.loadBook("book.epub", volume)
	ctx := context.Background()
	initial := r.pages[1].start
	if err := r.jumpToReadingAnchor(ctx, 1, initial); err != nil {
		t.Fatal(err)
	}
	if err := r.openReminder(ctx); err != nil {
		t.Fatal(err)
	}
	if err := r.touchReminder(ctx, keyboardSubmit.Min); err != nil || r.settings != settingsReadingReminder {
		t.Fatalf("um lembrete novo e vazio deve manter o editor aberto: %v", err)
	}
	r.readingReminder.text = "Rever a viagem"
	if err := r.touchReminder(ctx, keyboardSubmit.Min); err != nil {
		t.Fatal(err)
	}
	r.useBookPages("book.epub", volume, r.pages)
	if err := r.activate(ctx, false); err != nil {
		t.Fatal(err)
	}
	if !r.readingReminder.prompt || r.readingReminder.text != "Rever a viagem" || r.activeAnchor() != initial {
		t.Fatalf("lembrete e posição: %+v, %+v", r.readingReminder, r.activeAnchor())
	}
	if err := r.touchReminder(ctx, reminderDismiss.Min); err != nil {
		t.Fatal(err)
	}
	if reminder, err := r.loadReminder(); err != nil || reminder != "" || r.activeAnchor() != initial {
		t.Fatalf("dispensar deve apagar apenas o lembrete: %q, %v", reminder, err)
	}
}

func TestBuscaNaBibliotecaLocalizaTrechoSemAcento(t *testing.T) {
	epub := filepath.Join(t.TempDir(), "busca.epub")
	writeIntegrationEPUB(t, epub, "Uma leitura")
	result := findLibraryContent(context.Background(), []string{epub}, "aaa")
	if result.failed != 0 || len(result.hits) != 1 ||
		result.hits[0].at != (anchor{Chapter: "chapter.xhtml"}) || result.hits[0].key == "" {
		t.Fatalf("resultado inesperado: %+v", result)
	}
	if result.hits[0].excerpt == "" || !strings.HasPrefix(result.hits[0].excerpt, "ááá") {
		t.Fatalf("prévia inesperada: %q", result.hits[0].excerpt)
	}
}

func TestMeuAnoGravaDiasSomenteQuandoAtivado(t *testing.T) {
	r := reader{data: t.TempDir(), book: &book{key: "livro"}}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.Local)
	r.readingJournal.load(r.data)
	r.recordReadingDay(now)
	if len(r.readingJournal.data.Days) != 0 {
		t.Fatal("ativação deve ser voluntária")
	}
	r.readingJournal.data.Recording = true
	r.recordReadingDay(now)
	r.recordReadingDay(now.Add(time.Hour))
	r.recordJournalCompletion(now)
	r.recordJournalCompletion(now)
	var reopened readingJournal
	reopened.load(r.data)
	if reopened.readErr != nil || !reopened.recording() || len(reopened.data.Days) != 1 || len(reopened.data.Completed) != 1 {
		t.Fatalf("registro inesperado: %+v", reopened)
	}
}
