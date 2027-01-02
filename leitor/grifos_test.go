package main

import (
	"bytes"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestGrifoLocalSobreviveARetomadaEMudancaDaFonte(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Primeira frase. Café, ação e açúcar. Última frase."
	b := &book{key: "livro-1", length: len(paragraph), chapters: []chapter{{href: "cap.xhtml", paragraphs: []string{paragraph}}}}
	data := t.TempDir()
	r := &reader{data: data, style: style, labels: translations["pt"], reading: true}
	r.useBookPages("livro.epub", b, paginate(b, style))
	h := readingHighlight{Start: anchor{"cap.xhtml", 0, strings.Index(paragraph, "Café")}, End: anchor{"cap.xhtml", 0, strings.Index(paragraph, " Última")}}
	if err := storeAnchor(r.position, r.pages[0].start); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := r.setHighlight(h, true); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(r.highlights, []readingHighlight{h}) {
		t.Fatalf("grifo local duplicado: %v", r.highlights)
	}
	before := r.readingCanvas(false)
	if err := r.setHighlight(h, false); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(before.Pix, r.readingCanvas(false).Pix) {
		t.Fatal("remover o grifo deve retirar a marca da página")
	}
	if err := r.setHighlight(h, true); err != nil {
		t.Fatal(err)
	}

	reopened := &reader{data: data, style: style, labels: translations["pt"], reading: true}
	options := readingOptions{Size: 74, Align: alignRight}
	if err := reopened.applyReadingOptions(options); err != nil {
		t.Fatal(err)
	}
	reopened.useBookPages("renomeado.epub", b, paginateWithOptions(b, style, reopened.layoutFace(), options))
	if !slices.Equal(reopened.highlights, []readingHighlight{h}) || reopened.saved != 0 {
		t.Fatalf("novo layout perdeu grifo ou posição: grifos=%v posição=%d", reopened.highlights, reopened.saved)
	}
	page := reopened.readingCanvas(false)
	if err := reopened.setHighlight(h, false); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(page.Pix, reopened.readingCanvas(false).Pix) {
		t.Fatal("a marca também deve aparecer depois da repaginação")
	}
	other := *b
	other.key = "livro-2"
	reopened.useBookPages("outro.epub", &other, paginate(&other, style))
	if len(reopened.highlights) != 0 {
		t.Fatal("o outro livro recebeu grifos que não lhe pertencem")
	}
}

func TestGrifoUsaCoordenadasDoEPUBSemAlterarTexto(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Antes ca\u00adfé depois"
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	row := line{text: "Antes café depois", at: anchor{"cap.xhtml", 0, 0}, sourceEnd: len(paragraph), y: 275}
	start, end := strings.Index(paragraph, "ca"), strings.Index(paragraph, " depois")
	b := &book{chapters: []chapter{section}}
	h := readingHighlight{Start: anchor{section.href, 0, start}, End: anchor{section.href, 0, end}}
	invalid := h
	invalid.End.Byte--
	if !h.validFor(b) || invalid.validFor(b) {
		t.Fatal("o intervalo deve respeitar os limites dos caracteres UTF-8")
	}
	if tail := (readingHighlight{Start: h.Start, End: anchor{section.href, 0, len(paragraph)}}); !tail.validFor(b) {
		t.Fatal("o intervalo pode incluir a última letra do parágrafo")
	}

	for _, align := range []int{alignLeft, alignRight, alignJustified} {
		options := defaultReadingOptions
		options.Align = align
		canvas := blank()
		paintLineHighlights(canvas, style.book, options, 0, row, section, readingMarks{highlights: []readingHighlight{h}})
		left, spacing, stretch, gaps := readingLineLayout(style.book, row, options, 0)
		x1 := highlightLineX(style.book, row.text, strings.Index(row.text, "café"), left, spacing, stretch, gaps)
		x2 := highlightLineX(style.book, row.text, strings.Index(row.text, " depois"), left, spacing, stretch, gaps)
		if canvas.GrayAt(x1-1, row.y).Y != 255 || canvas.GrayAt(x1, row.y).Y != 204 ||
			canvas.GrayAt(x2-1, row.y).Y != 204 || canvas.GrayAt(x2, row.y).Y != 255 {
			t.Fatalf("limites imprecisos no alinhamento %d: (%d,%d)", align, x1, x2)
		}
	}
}

func TestSublinhadoDeNotaSoPintaNaContaDona(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Antes café depois"
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	row := line{text: paragraph, at: anchor{"cap.xhtml", 0, 0}, sourceEnd: len(paragraph), y: 275}
	start, end := strings.Index(paragraph, "café"), strings.Index(paragraph, " depois")
	note := readingNote{ID: "da-conta-a", Text: "só dela",
		Range: readingHighlight{Start: anchor{section.href, 0, start}, End: anchor{section.href, 0, end}},
		Sync:  &readingNoteSync{Account: "c_1234567890abcdef"}}
	paint := func(marks readingMarks) *image.Gray {
		canvas := blank()
		paintLineHighlights(canvas, style.book, defaultReadingOptions, 0, row, section, marks)
		return canvas
	}
	empty := paint(readingMarks{})
	owner := paint(readingMarks{notes: []readingNote{note}, account: "c_1234567890abcdef"})
	if string(owner.Pix) == string(empty.Pix) {
		t.Fatal("o sublinhado da nota não pintou para a conta dona")
	}
	for name, account := range map[string]string{"outra conta": "c_234567890abcdef1", "sem conta": ""} {
		stranger := paint(readingMarks{notes: []readingNote{note}, account: account})
		if string(stranger.Pix) != string(empty.Pix) {
			t.Fatalf("o sublinhado da nota pintou para %s", name)
		}
	}
	local := readingNote{ID: "so-no-reader", Text: "sem conta", Range: note.Range}
	if shared := paint(readingMarks{notes: []readingNote{local}, account: ""}); string(shared.Pix) == string(empty.Pix) {
		t.Fatal("a nota sem conta não pintou quando não há conta conectada")
	}
	if hidden := paint(readingMarks{notes: []readingNote{local}, account: "c_234567890abcdef1"}); string(hidden.Pix) != string(empty.Pix) {
		t.Fatal("a nota sem dono pintou aberta para uma conta pareada")
	}
}

func TestGrifoComArquivoCorrompidoNaoSobrescreve(t *testing.T) {
	b := &book{key: "livro", chapters: []chapter{{href: "cap.xhtml", paragraphs: []string{"Texto."}}}}
	r := &reader{book: b, data: t.TempDir()}
	h := readingHighlight{Start: anchor{"cap.xhtml", 0, 0}, End: anchor{"cap.xhtml", 0, 6}}
	if err := r.setHighlight(h, true); err != nil {
		t.Fatal(err)
	}
	path := highlightsPath(r.data, b)
	invalid := []byte("{")
	if err := os.WriteFile(path, invalid, 0600); err != nil {
		t.Fatal(err)
	}
	if err := r.setHighlight(h, false); err == nil {
		t.Fatal("um erro de leitura não pode virar um arquivo vazio")
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, invalid) {
		t.Fatalf("arquivo anterior sobrescrito: %q, %v", got, err)
	}
}

func TestGrifoComContaGravaDonoLocalESoPintaParaMesmaConta(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	const paragraph = "Deixei-me estar alguns instantes encostado ao parapeito, olhando as laranjeiras."
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	b := &book{key: "livro-dono", length: len(paragraph), chapters: []chapter{section}}
	data := t.TempDir()
	state := data + "/estado.json"
	contaA := pairedDevice{DeviceID: "ACDEFGHJK7", Token: "fkd_a", BookSecret: strings.Repeat("ab", 32), Account: "c_1111111111111111"}
	contaB := pairedDevice{DeviceID: contaA.DeviceID, Token: "fkd_b", BookSecret: strings.Repeat("cd", 32), Account: "c_2222222222222222"}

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
		r.useBookPages("livro.epub", b, paginate(b, style))
		return r
	}

	r := open(contaA)
	cleanPage := r.readingCanvas(false)
	h := readingHighlight{Start: anchor{section.href, 0, strings.Index(paragraph, "olhando")}, End: anchor{section.href, 0, len(paragraph)}}
	if err := r.setHighlight(h, true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(highlightsPath(data, b))
	if err != nil || !strings.Contains(string(raw), `"conta":"`+contaA.Account+`"`) {
		t.Fatalf("grifo não gravou conta_ref local: %s (%v)", raw, err)
	}
	if queue, err := r.integrationSync.queue.loadDeviceQueue(); err != nil || len(queue.Records) != 0 {
		t.Fatalf("grifo entrou na fila de envio: %+v (%v)", queue.Records, err)
	}
	markedPage := r.readingCanvas(false)
	if bytes.Equal(cleanPage.Pix, markedPage.Pix) {
		t.Fatal("grifo não pintou para a própria conta A")
	}

	// Sem conta e na conta B: página fica idêntica à página limpa.
	for name, dev := range map[string]pairedDevice{
		"sem conta": {DeviceID: contaA.DeviceID},
		"conta B":   contaB,
	} {
		other := open(dev)
		if !bytes.Equal(other.readingCanvas(false).Pix, cleanPage.Pix) {
			t.Fatalf("grifo de A vazou na página para %s", name)
		}
	}

	// Ao reconectar a conta A, o grifo reaparece intacto.
	back := open(contaA)
	if !bytes.Equal(back.readingCanvas(false).Pix, markedPage.Pix) {
		t.Fatal("grifo de A não reapareceu ao reconectar a conta A")
	}
}

func TestGrifoLegadoSemContaCarregaRetrocompativelComUTF8(t *testing.T) {
	const paragraph = "Café com pão e açúcar na varanda."
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	b := &book{key: "legado", length: len(paragraph), chapters: []chapter{section}}
	data := t.TempDir()
	path := highlightsPath(data, b)
	if err := os.MkdirAll(data+"/grifos", 0700); err != nil {
		t.Fatal(err)
	}
	start, end := strings.Index(paragraph, "açúcar"), strings.Index(paragraph, " na varanda")
	if start != 17 || end != 25 {
		t.Fatalf("offsets UTF-8 inesperados: start=%d end=%d", start, end)
	}
	rawLegacy := `[{"inicio":{"chapter":"cap.xhtml","paragraph":0,"byte":17},"fim":{"chapter":"cap.xhtml","paragraph":0,"byte":25}}]`
	if err := os.WriteFile(path, []byte(rawLegacy), 0600); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadHighlights(data, b)
	if err != nil || len(loaded) != 1 || selectionText(b, loaded[0]) != "açúcar" {
		t.Fatalf("leitura retrocompatível falhou: %+v (%v)", loaded, err)
	}
}
