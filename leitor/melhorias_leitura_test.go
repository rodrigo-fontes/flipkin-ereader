package main

import (
	"context"
	"fmt"
	"image"
	"os"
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

func TestEPUBNotaComIdEmAncoraSupEVazia(t *testing.T) {
	cases := []struct {
		name, html, id, want string
	}{
		{"id no link de retorno", "<p><a id='footnote1' href='c.xhtml#r1'>1</a> Texto da nota.</p>", "footnote1", "Texto da nota."},
		{"id em sup", "<p><sup><a id='fn2'>2</a></sup> Outra nota.</p>", "fn2", "Outra nota."},
		{"âncora vazia", "<p><a id='fn3' href='c.xhtml#r3'></a> Nota de âncora vazia.</p>", "fn3", "Nota de âncora vazia."},
		{"id em aside segue valendo", "<aside id='n1'><p>Uma nota.</p><p>Outra linha.</p><a role='doc-backlink'>Voltar</a></aside>", "n1", "Uma nota. Outra linha."},
		{"quebra de linha depois da âncora", "<p>Primeira<br/>segunda. <a id='fn5'>5</a></p>", "fn5", "Primeira segunda."},
		{"id em li de lista", "<ul><li><a id='fn4'>4</a> Nota em lista.</li></ul>", "fn4", "Nota em lista."},
	}
	for _, tc := range cases {
		note, err := epubNote([]byte(tc.html), tc.id)
		if err != nil || note != tc.want {
			t.Errorf("%s: epubNote = %q, %v; esperado %q", tc.name, note, err, tc.want)
		}
	}
}

func lembreteReaderSalvo(t *testing.T) (*reader, *book) {
	t.Helper()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	section := chapter{href: "cap.xhtml", paragraphs: []string{strings.Repeat("Algumas palavras sobre o mar. ", 800)}}
	volume := &book{title: "Leitura", key: "lembrete", chapters: []chapter{section}, length: len(section.paragraphs[0]) + 1}
	r := &reader{style: style, labels: translations["pt"], language: "pt", data: t.TempDir(), panel: &testDisplay{}, reading: true}
	r.loadBook("book.epub", volume)
	ctx := context.Background()
	if err := r.openReminder(ctx); err != nil {
		t.Fatal(err)
	}
	r.readingReminder.text = "Rever a viagem"
	if err := r.touchReminder(ctx, keyboardSubmit.Min); err != nil {
		t.Fatal(err)
	}
	return r, volume
}

func TestLembreteApareceAoAbrirPelaBusca(t *testing.T) {
	r, volume := lembreteReaderSalvo(t)
	ctx := context.Background()
	r.useBookPages("book.epub", volume, r.pages)
	r.settings, r.readingReminder = settingsClosed, readingReminder{}
	if len(r.pages) < 2 {
		t.Fatal("o livro do teste precisa de ao menos duas páginas")
	}
	hit := &libraryContentHit{path: "book.epub", key: "lembrete", at: r.pages[1].start}
	if err := r.activateShelfBookAt(ctx, hit); err != nil {
		t.Fatal(err)
	}
	if !r.readingReminder.prompt || r.readingReminder.text != "Rever a viagem" {
		t.Fatalf("abrir pela busca deve mostrar o lembrete: %+v", r.readingReminder)
	}
}

func TestLembreteApareceNaRetomadaAoIniciar(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, automatic := range []bool{false, true} {
		t.Run(fmt.Sprintf("automatic=%v", automatic), func(t *testing.T) {
			dir := t.TempDir()
			filename := filepath.Join(dir, "livro.txt")
			if err := os.WriteFile(filename, []byte(strings.Repeat("Algumas palavras sobre o mar. ", 800)), 0o600); err != nil {
				t.Fatal(err)
			}
			start := func() *reader {
				return &reader{shelf: &shelf{dir: dir, data: dir}, style: style, labels: translations["pt"], language: "pt",
					data: dir, panel: &testDisplay{}, automatic: automatic}
			}
			ctx := context.Background()
			first := start()
			if err := first.shelf.refresh(); err != nil {
				t.Fatal(err)
			}
			if err := first.openShelfBook(ctx, 0); err != nil {
				t.Fatal(err)
			}
			if err := first.openReminder(ctx); err != nil {
				t.Fatal(err)
			}
			first.readingReminder.text = "Rever a viagem"
			if err := first.touchReminder(ctx, keyboardSubmit.Min); err != nil {
				t.Fatal(err)
			}

			r := start()
			r.deferManualResume = true
			r.restoreLibrary()
			if err := r.resumePendingBook(ctx); err != nil {
				t.Fatal(err)
			}
			if !r.reading || r.bookPath != filename {
				t.Fatalf("o livro salvo deve ser retomado: %v, %q", r.reading, r.bookPath)
			}
			if r.settings != settingsReadingReminder || !r.readingReminder.prompt || r.readingReminder.text != "Rever a viagem" {
				t.Fatalf("a retomada ao iniciar deve mostrar o lembrete: %+v", r.readingReminder)
			}
		})
	}
}

func TestBotoesDoIrParaNaAlturaPadrao(t *testing.T) {
	for name, area := range map[string]image.Rectangle{"extras": jumpExtras, "lembrete": jumpReminder} {
		if h := area.Dy(); h < 106 {
			t.Errorf("%s com %d px de altura, abaixo do alvo de toque de 106 px", name, h)
		}
	}
	if jumpExtras.Max.Y >= jumpInput.Min.Y {
		t.Error("a linha de botões não pode invadir o campo de página")
	}
	if jumpInputRegion.Max.Y >= 695 {
		t.Error("o campo de página não pode invadir as teclas")
	}
}

func TestFlagsDeRecursoTXTDesligadoEPostaisOcultos(t *testing.T) {
	defer func() { readerFeatureTXT, readerFeaturePostcards = true, false }()
	if !isPlainTextBook("livro.txt") || !readerBookFile("livro.txt") {
		t.Fatal("TXT ligado por padrão na R1")
	}
	readerFeatureTXT = false
	if isPlainTextBook("livro.txt") || readerBookFile("livro.txt") {
		t.Fatal("com a flag desligada o TXT deixa de ser livro")
	}
	readerFeatureTXT = true

	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := &reader{style: style, labels: translations["pt"], language: "pt", shelf: &shelf{}, panel: &testDisplay{}, data: t.TempDir()}
	if canvas := r.readingSuggestionsCanvas(image.Rectangle{}); canvas == nil {
		t.Fatal("a tela de sugestões deve pintar sem os postais")
	}
	ctx := context.Background()
	if err := r.touchReadingSuggestions(ctx, suggestionsPostcards.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings == settingsReadingJournal {
		t.Fatal("com a flag desligada o toque na área dos postais não abre o diário")
	}
	readerFeaturePostcards = true
	if err := r.touchReadingSuggestions(ctx, suggestionsPostcards.Min); err != nil {
		t.Fatal(err)
	}
	if r.settings != settingsReadingJournal {
		t.Fatal("com a flag ligada o toque nos postais abre o diário")
	}
}

func TestTXTNaPastaNovaENaAntigaEntraNaBiblioteca(t *testing.T) {
	root := t.TempDir()
	primary := filepath.Join(root, "FlipKin", "livros")
	legacy := filepath.Join(root, "extensions", "flipkin-reader", "livros")
	for _, filename := range []string{filepath.Join(primary, "novo.txt"), filepath.Join(legacy, "antigo.txt")} {
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(filepath.Base(filename)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	library := &shelf{dir: primary, data: t.TempDir()}
	if err := library.refresh(); err != nil {
		t.Fatal(err)
	}
	if len(library.books) != 2 || filepath.Dir(library.books[0].path) != primary || filepath.Dir(library.books[1].path) != primary {
		t.Fatalf("os TXT devem aparecer a partir da pasta nova: %+v", library.books)
	}
}
