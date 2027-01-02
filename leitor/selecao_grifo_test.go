package main

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// Simula a fila de entrada quando a tela só fica disponível após soltar.
func releaseReading(ctx context.Context, r *reader, start, end image.Point, elapsed time.Duration) (bool, error) {
	var g highlightGesture
	now := time.Now()
	g.begin(r, start, now)
	return g.update(ctx, r, end, now.Add(elapsed), true)
}

func TestToqueLongoAmpliaSalvaERemoveGrifoLocal(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "O Sr. André chegou. Café na mesa! Depois saíram."
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	book := &book{key: "amostra", length: len(paragraph), chapters: []chapter{section}}
	r := reader{data: t.TempDir(), style: style, labels: translations["pt"], reading: true, panel: &testDisplay{}}
	r.useBookPages(filepath.Join(r.data, "amostra.epub"), book, paginate(book, style))
	ctx := context.Background()
	row := r.pages[0].lines[0]
	left, spacing, stretch, gaps := readingLineLayout(style.book, row, defaultReadingOptions, 0)
	x := highlightLineX(style.book, row.text, strings.Index(row.text, "Café"), left, spacing, stretch, gaps)
	point := image.Pt(x+4, row.y-5)
	if handled, err := releaseReading(ctx, &r, point, point, 100*time.Millisecond); handled || err != nil || r.settings != settingsClosed {
		t.Fatal("o toque comum deve continuar disponível para virar a página")
	}
	if handled, err := releaseReading(ctx, &r, point, point.Add(image.Pt(180, 0)), 90*time.Millisecond); handled || err != nil {
		t.Fatal("arrastar não deve selecionar texto")
	}
	if handled, err := releaseReading(ctx, &r, point, point, time.Second); !handled || err != nil || r.settings != settingsHighlight {
		t.Fatalf("toque longo não abriu a seleção: consumido=%t erro=%v", handled, err)
	}
	rangeBefore := r.highlightDraft.value
	if got := paragraph[rangeBefore.Start.Byte:rangeBefore.End.Byte]; got != "Café" {
		t.Fatalf("seleção inicial = %q", got)
	}
	if _, err := r.touch(ctx, highlightExtend.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	if got := selectionText(book, r.highlightDraft.value); got != "Café na mesa!" {
		t.Fatalf("a primeira expansão deve completar a frase: %q", got)
	}
	if _, err := r.touch(ctx, highlightExtend.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	if got := r.highlightDraft.value.End.Byte; got != len(paragraph) {
		t.Fatalf("a expansão deve incluir apenas a próxima frase, final=%d", got)
	}
	if _, err := r.touch(ctx, highlightSave.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	saved, err := loadHighlights(r.data, book)
	if err != nil || len(saved) != 1 || saved[0].End.Byte != len(paragraph) || r.settings != settingsClosed || r.saved != -1 {
		t.Fatalf("grifo não foi salvo independentemente da posição: %v, %v, página salva=%d", saved, err, r.saved)
	}

	if handled, err := releaseReading(ctx, &r, point, point, time.Second); !handled || err != nil || !r.highlightDraft.existing {
		t.Fatal("o toque longo sobre o grifo precisa oferecer remoção")
	}
	if _, err := r.touch(ctx, highlightSave.Min.Add(image.Pt(10, 10))); err != nil {
		t.Fatal(err)
	}
	saved, err = loadHighlights(r.data, book)
	if err != nil || len(saved) != 0 || r.settings != settingsClosed {
		t.Fatalf("o grifo salvo não foi removido: %v, %v", saved, err)
	}
}

func TestNotaDeOutraContaNaoAmpliaSelecao(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Café na mesa, livro aberto e tempo para ler."
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	volume := &book{key: "amostra", length: len(paragraph), chapters: []chapter{section}}
	start, end := strings.Index(paragraph, "Café"), strings.Index(paragraph, "mesa")+len("mesa")
	noteRange := readingHighlight{Start: anchor{section.href, 0, start}, End: anchor{section.href, 0, end}}
	owner := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_conta_a", BookSecret: strings.Repeat("ab", 32), Account: "c_1234567890abcdef"}
	ctx := context.Background()
	build := func(device pairedDevice) *reader {
		t.Helper()
		data := t.TempDir()
		state := filepath.Join(data, "estado.json")
		if err := storePairedDevice(state, device); err != nil {
			t.Fatal(err)
		}
		client := &integrationSync{statePath: state, device: device, queue: progressCapture{
			filename: progressQueuePath(data, device.Account, device.DeviceID), statePath: state, device: device.DeviceID,
		}}
		r := &reader{data: data, style: style, labels: translations["pt"], reading: true, panel: &testDisplay{},
			integrationSync: client, progressCapture: &client.queue}
		r.useBookPages(filepath.Join(data, "amostra.epub"), volume, paginate(volume, style))
		r.notes = []readingNote{{ID: "da-conta-a", Range: noteRange, Text: "só dela",
			Sync: &readingNoteSync{Account: owner.Account}}}
		return r
	}
	press := func(r *reader) {
		t.Helper()
		row := r.pages[0].lines[0]
		left, spacing, stretch, gaps := readingLineLayout(style.book, row, defaultReadingOptions, 0)
		x := highlightLineX(style.book, row.text, strings.Index(row.text, "Café"), left, spacing, stretch, gaps)
		point := image.Pt(x+4, row.y-5)
		if handled, err := releaseReading(ctx, r, point, point, time.Second); !handled || err != nil || r.settings != settingsHighlight {
			t.Fatalf("toque longo não abriu a seleção: consumido=%t erro=%v", handled, err)
		}
	}

	r := build(owner)
	press(r)
	if r.highlightDraft.value != noteRange {
		t.Fatalf("a conta dona não herdou o trecho da própria nota: %+v", r.highlightDraft.value)
	}

	stranger := owner
	stranger.Account, stranger.Token = "c_234567890abcdef1", "fkd_conta_b"
	for name, device := range map[string]pairedDevice{"outra conta": stranger, "sem conta": {DeviceID: owner.DeviceID}} {
		r := build(device)
		press(r)
		if got := r.highlightDraft.value; got == noteRange {
			t.Fatalf("%s herdou o trecho da nota alheia: %+v", name, got)
		}
		if got := selectionText(volume, r.highlightDraft.value); got != "Café" {
			t.Fatalf("%s: seleção = %q", name, got)
		}
	}
}

func TestSelecaoApareceAntesDaSolturaEArrasteCapturadoNaoGrifaNemViraPagina(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const text = "Café na mesa, livro aberto e tempo para ler."
	section := chapter{href: "cap.xhtml", paragraphs: []string{text}}
	volume := &book{key: "amostra", length: len(text), chapters: []chapter{section}}
	panel := &quickTestDisplay{}
	r := reader{data: t.TempDir(), style: style, labels: translations["pt"], reading: true, panel: panel}
	r.useBookPages(filepath.Join(r.data, "amostra.epub"), volume, paginate(volume, style))
	ctx := context.Background()
	row := r.pages[0].lines[0]
	left, spacing, stretch, gaps := readingLineLayout(style.book, row, defaultReadingOptions, 0)
	pointAt := func(word string) image.Point {
		x := highlightLineX(style.book, row.text, strings.Index(row.text, word), left, spacing, stretch, gaps)
		return image.Pt(x+5, row.y-5)
	}
	start, end := pointAt("Café"), pointAt("mesa")
	now := time.Now()
	var gesture highlightGesture
	gesture.begin(&r, start, now)
	if handled, err := gesture.update(ctx, &r, start.Add(image.Pt(16, 0)), now.Add(120*time.Millisecond), false); handled || err != nil || gesture.timer == nil {
		t.Fatalf("um movimento pequeno cancelou a seleção agendada: %v", err)
	}
	if handled, err := gesture.update(ctx, &r, start, gesture.deadline, false); !handled || err != nil || r.settings != settingsHighlight || len(panel.regions) != 1 || len(panel.renders) != 0 {
		t.Fatalf("a palavra precisa aparecer antes de soltar, com um refresco parcial: %v", err)
	}
	if handled, err := gesture.update(ctx, &r, end, now.Add(time.Second), false); !handled || err != nil || len(panel.regions) != 2 {
		t.Fatalf("o arraste precisa atualizar o realce antes de soltar: %v", err)
	}
	if got := selectionText(volume, r.highlightDraft.value); got != "Café na mesa" {
		t.Fatalf("arraste selecionou %q", got)
	}
	if handled, err := gesture.update(ctx, &r, highlightSave.Min.Add(image.Pt(15, 15)), now.Add(2*time.Second), true); !handled || err != nil || r.settings != settingsHighlight || r.current != 0 || len(r.highlights) != 0 {
		t.Fatalf("a soltura acionou o rodapé ou virou a página: %v", err)
	}
	gesture.begin(&r, start, now)
	if !gesture.captured {
		t.Fatal("a alça inicial deve capturar toques próximos")
	}
	if handled, err := gesture.update(ctx, &r, start.Add(image.Pt(16, 0)), now.Add(50*time.Millisecond), false); !handled || err != nil || !gesture.dragging {
		t.Fatalf("a alça deve reagir com tolerância menor que a virada de página: %v", err)
	}
	r.settings = settingsClosed
	gesture.begin(&r, start, now)
	if handled, err := gesture.update(ctx, &r, end, now.Add(70*time.Millisecond), false); handled || err != nil || gesture.timer != nil {
		t.Fatalf("um deslize deliberado antes de segurar deve continuar disponível para navegar: %v", err)
	}
}

func TestFraseMantemAbreviacaoEPontuacaoEExpansaoRespeita280(t *testing.T) {
	const first = "«O Sr. André trouxe 2.5 litros.»"
	const second = "Segunda frase."
	long := strings.Repeat("á", 260) + "."
	section := chapter{href: "cap.xhtml", paragraphs: []string{first, second + " " + long}}
	at := anchor{section.href, 0, strings.Index(first, "André")}
	h := sentenceAt(section, at)
	if h.Start.Byte != 0 || h.End.Byte != len(first) {
		t.Fatalf("abreviação ou pontuação terminou a frase cedo: %v", h)
	}
	extended, ok := extendHighlight(section, h)
	if !ok || extended.End.Paragraph != 1 || extended.End.Byte != len(second) {
		t.Fatalf("a seleção deve avançar para a próxima frase do EPUB: %v", extended)
	}
	if utf8.RuneCountInString(first+" "+second+" "+long) <= highlightMaxChars {
		t.Fatal("o exemplo deveria exceder o limite")
	}
	if _, ok := extendHighlight(section, extended); ok {
		t.Fatal("não deve ampliar a seleção para mais de 280 caracteres")
	}
}

func TestGrifoDeOutraContaNaoPodeSerSelecionadoNemRemovido(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Café na mesa, livro aberto e tempo para ler."
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	volume := &book{key: "amostra-dono", length: len(paragraph), chapters: []chapter{section}}
	data := t.TempDir()
	state := filepath.Join(data, "estado.json")
	owner := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_a", BookSecret: strings.Repeat("ab", 32), Account: "c_1234567890abcdef"}
	stranger := pairedDevice{DeviceID: owner.DeviceID, Token: "fkd_b", BookSecret: strings.Repeat("cd", 32), Account: "c_234567890abcdef1"}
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
		r.useBookPages(filepath.Join(data, "amostra.epub"), volume, paginate(volume, style))
		return r
	}

	rA := open(owner)
	start, end := strings.Index(paragraph, "Café"), strings.Index(paragraph, "mesa")+len("mesa")
	fullRange := readingHighlight{Start: anchor{section.href, 0, start}, End: anchor{section.href, 0, end}}
	if err := rA.setHighlight(fullRange, true); err != nil {
		t.Fatal(err)
	}

	pressCafe := func(r *reader) {
		t.Helper()
		row := r.pages[0].lines[0]
		left, spacing, stretch, gaps := readingLineLayout(style.book, row, defaultReadingOptions, 0)
		x := highlightLineX(style.book, row.text, strings.Index(row.text, "Café"), left, spacing, stretch, gaps)
		point := image.Pt(x+4, row.y-5)
		if handled, err := releaseReading(ctx, r, point, point, time.Second); !handled || err != nil || r.settings != settingsHighlight {
			t.Fatalf("toque longo não abriu seleção: %t %v", handled, err)
		}
	}

	// Sem conta e na conta B: toque longo seleciona apenas a palavra "Café" (existing=false) e não apaga o grifo de A.
	for name, dev := range map[string]pairedDevice{
		"sem conta": {DeviceID: owner.DeviceID},
		"conta B":   stranger,
	} {
		r := open(dev)
		pressCafe(r)
		if r.highlightDraft.existing || selectionText(volume, r.highlightDraft.value) == selectionText(volume, fullRange) {
			t.Fatalf("%s enxergou o grifo existente de A na seleção: %+v", name, r.highlightDraft)
		}
		if err := r.setHighlight(fullRange, false); err != nil {
			t.Fatal(err)
		}
		rawSaved, err := os.ReadFile(highlightsPath(data, volume))
		if err != nil || !strings.Contains(string(rawSaved), `"conta":"`+owner.Account+`"`) {
			t.Fatalf("%s conseguiu remover o grifo de A: %s (%v)", name, rawSaved, err)
		}
	}

	// Na conta A: toque longo seleciona o grifo completo com existing=true.
	rA = open(owner)
	pressCafe(rA)
	if !rA.highlightDraft.existing || selectionText(volume, rA.highlightDraft.value) != selectionText(volume, fullRange) {
		t.Fatalf("a conta A não encontrou o próprio grifo: %+v", rA.highlightDraft)
	}
}
