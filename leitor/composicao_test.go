package main

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"golang.org/x/image/font/basicfont"
)

func TestJustificacaoAlinhaLinhaComSobraGrande(t *testing.T) {
	options := defaultReadingOptions
	options.Align = alignJustified
	face := basicfont.Face7x13
	shade := color.Gray{Y: 255}
	const baseline = 20
	end := width - options.margin()

	for _, last := range []bool{false, true} {
		canvas := image.NewGray(image.Rect(0, 0, width, 30))
		expected := image.NewGray(canvas.Bounds())
		row := line{text: "Uma frase curta", y: baseline, lastInParagraph: last}
		writeReadingLine(canvas, face, row, options, 0, shade)
		if last {
			optionsLeft := options
			optionsLeft.Align = alignLeft
			writeReadingLine(expected, face, row, optionsLeft, 0, shade)
			if !slices.Equal(canvas.Pix, expected.Pix) {
				t.Fatal("a última linha deve manter o alinhamento à esquerda")
			}
			continue
		}
		word := "curta"
		writeReadingRun(expected, face, end-len(word)*face.Advance, baseline, word, 0, shade)
		wordRegion := image.Rect(end-len(word)*face.Advance, 0, end, canvas.Bounds().Max.Y)
		for y := wordRegion.Min.Y; y < wordRegion.Max.Y; y++ {
			for x := wordRegion.Min.X; x < wordRegion.Max.X; x++ {
				if canvas.GrayAt(x, y) != expected.GrayAt(x, y) {
					t.Fatal("a linha justificada deve encostar na margem direita")
				}
			}
		}
	}
}

func TestAlinhamentoDireitoEncostaNaMargemMesmoComRecuo(t *testing.T) {
	options := defaultReadingOptions
	options.Align = alignRight
	options.ParagraphIndent = 1
	face := basicfont.Face7x13
	shade := color.Gray{Y: 255}
	row := line{text: "Uma frase curta", y: 20, indent: options.firstLineIndent(), lastInParagraph: true}
	canvas := image.NewGray(image.Rect(0, 0, width, 30))
	expected := image.NewGray(canvas.Bounds())

	writeReadingLine(canvas, face, row, options, 0, shade)
	writeReadingRun(expected, face, width-options.margin()-len(row.text)*face.Advance, row.y, row.text, 0, shade)
	if !slices.Equal(canvas.Pix, expected.Pix) {
		t.Fatal("a primeira linha deve encostar na margem direita mesmo com recuo de parágrafo")
	}
}

func TestComposicaoPreservaQuebrasEAncora(t *testing.T) {
	section, err := readChapter("versos.xhtml", []byte(`<html xml:lang="pt-BR"><body><p>Lua clara<br/>No céu há 10&nbsp;estrelas hoje.</p></body></html>`), false)
	if err != nil {
		t.Fatal(err)
	}
	paragraph := section.paragraphs[0]
	if paragraph != "Lua clara No céu há 10 estrelas hoje." {
		t.Fatalf("texto da âncora alterado: %q", paragraph)
	}
	format := paragraphFormat{breaks: section.layout[0]}
	rows := wrapParagraph(basicfont.Face7x13, paragraph, 112, 0, 0, format)
	if len(rows) != 4 || rows[0].text != "Lua clara" || !rows[0].lastInParagraph || rows[1].text != "No céu há" || !strings.HasPrefix(rows[2].text, "10 estrelas") {
		t.Fatalf("quebras do EPUB não preservadas: %+v", rows)
	}
	for _, row := range rows {
		if !strings.HasPrefix(paragraph[row.at.Byte:], row.text) {
			t.Fatalf("âncora não corresponde à linha: %+v", row)
		}
	}
}

func TestHifenizacaoConformeIdioma(t *testing.T) {
	text := "Uma composição cuidadosa."
	section := chapter{language: "pt-BR"}
	volume := book{language: "en"}
	format := paragraphFormat{hyphenation: volume.hyphenation(section, defaultReadingOptions)}
	rows := wrapParagraph(basicfont.Face7x13, text, 70, 0, 0, format)
	if rows[0].text != "Uma compo-" || text[rows[1].at.Byte:] != "sição cuidadosa." {
		t.Fatalf("hifenização ou offset inesperado: %+v", rows)
	}
	if english := wrapStyled(basicfont.Face7x13, text, 70, 0, 0); english[0].text != "Uma" {
		t.Fatalf("a quebra automática vazou para o layout genérico: %+v", english)
	}
	if got := hyphenDictionaries["pt"]().breaks("transparência"); !slices.Equal(got, []int{5, 7, 11}) {
		t.Fatalf("padrões para palavra acentuada: %v", got)
	}
}

func TestPaginacaoComposicaoMantemParagrafoNaVirada(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	single := "Uma linha."
	// Leave one baseline on the first page and begin a paragraph of two lines.
	options := defaultReadingOptions
	available := 1 + (bodyArea.Max.Y-275)/options.lineSpacing()
	text := strings.TrimSpace(strings.Repeat(single+" ", available-1))
	lastParagraph := "Primeira linha Segunda linha"
	var baselines paragraphBreaks
	for i := len(single); i < len(text); i += len(single) + 1 {
		baselines.forced = append(baselines.forced, i)
	}
	section := chapter{
		href: "livro.xhtml", paragraphs: []string{text, lastParagraph},
		layout: map[int]paragraphBreaks{
			0: baselines,
			1: {forced: []int{len("Primeira linha")}},
		},
	}
	volume := &book{length: len(text) + len(lastParagraph) + 2, chapters: []chapter{section}}
	full := buildPageMap(volume, style, style.book, options, true)
	light := buildPageMap(volume, style, style.book, options, false)
	if len(full) != 2 || len(full[1].lines) != 2 || full[1].start.Paragraph != 1 || full[1].start.Byte != 0 {
		t.Fatalf("parágrafo dividido antes de uma linha isolada: %+v", full)
	}
	lastOnFirstPage := full[0].lines[len(full[0].lines)-1].y
	if gap := readingFooterTop - lastOnFirstPage - style.book.Metrics().Descent.Ceil(); gap > options.lineSpacing() {
		t.Fatalf("página cheia deixou %d px entre o texto e o rodapé", gap)
	}
	if firstLine, lastLine := full[1].lines[0], full[1].lines[1]; lastLine.y-firstLine.y != options.lineSpacing() {
		t.Fatal("o fim curto de capítulo deve preservar a entrelinha escolhida")
	}
	options.Align = alignRight
	rightAligned := buildPageMap(volume, style, style.book, options, true)
	if len(rightAligned) != len(full) {
		t.Fatalf("alinhamento à direita alterou o total de páginas de %d para %d", len(full), len(rightAligned))
	}
	for i := range full {
		if full[i].start != rightAligned[i].start || full[i].progress != rightAligned[i].progress {
			t.Fatalf("alinhamento à direita alterou a âncora ou o progresso na página %d", i+1)
		}
		if full[i].start != light[i].start || full[i].progress != light[i].progress {
			t.Fatalf("mapas divergentes na página %d", i+1)
		}
	}
}

func TestAberturaNaoInventaNumeroDeCapitulo(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	sections := []chapter{
		{href: "sumario.html", paragraphs: []string{"Sumário"}},
		{href: "parte.html", paragraphs: []string{"I"}},
		{href: "texto.html", title: "Primeira parte", paragraphs: []string{"Começa aqui a narrativa."}},
	}
	volume := &book{chapters: sections, length: 45}
	pages := paginate(volume, style)
	labels := translations["pt"]
	for i, page := range pages {
		frame := paintPage(style, labels, volume, pages, i, false, style.book, defaultReadingOptions, 0, page.start, 0, false, "", nil)
		if !whiteMarkBackground(frame, image.Rect(margin, 98, right, 160)) {
			t.Fatalf("a seção %d ganhou um rótulo que não veio do EPUB", i)
		}
		if page.chapter == 2 && whiteMarkBackground(frame, image.Rect(margin, 165, right, 257)) {
			t.Fatal("o título editorial da seção precisa continuar visível")
		}
	}
}
