package main

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadingFooterCyclesWithoutMovingTheBook(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	paragraph := strings.Repeat("Um trecho para conferir a posição no capítulo. ", 32)
	volume := &book{
		key: "livro", length: 20 * (len(paragraph) + 1),
		chapters: []chapter{{href: "capitulo.xhtml"}},
	}
	for range 20 {
		volume.chapters[0].paragraphs = append(volume.chapters[0].paragraphs, paragraph)
	}

	panel := &quickTestDisplay{}
	r := reader{style: style, labels: translations["pt"], data: t.TempDir(), panel: panel, reading: true}
	r.loadBook("livro.epub", volume)
	if len(r.pages) < 3 {
		t.Fatalf("a prova exige pelo menos três páginas, tem %d", len(r.pages))
	}
	if r.readingFooterView != footerBookProgress || r.readingFooter() != "" {
		t.Fatal("a leitura deve abrir com páginas e porcentagem do livro")
	}
	r.readingFooterView = footerChapterTime
	if status := r.readingFooter(); status != "Medindo ritmo…" {
		t.Fatal(status)
	}
	now := time.Now().Add(-2 * time.Minute)
	r.trackReadingSession(now)
	r.recordReadingPace(now.Add(2 * time.Second))
	r.recordReadingPace(now.Add(r.deviceOptions.sessionIdleLimit()))
	if r.session.timedPages != 0 {
		t.Fatal("troca imediata ou inatividade não pode calibrar o ritmo")
	}
	r.recordReadingPace(now.Add(time.Minute))
	r.trackReadingSession(now.Add(time.Minute))
	r.recordReadingPace(now.Add(2 * time.Minute))
	if status := r.readingFooter(); !strings.HasPrefix(status, "~") {
		t.Fatal(status)
	}

	point := readingFooterArea.Min.Add(image.Pt(2, 2))
	for _, expected := range []readingFooterView{footerBookTime, footerBookProgress, footerChapterPages, footerChapterTime} {
		exit, err := r.touch(context.Background(), point)
		if expected == footerBookTime && !strings.Contains(r.readingFooter(), "no livro") {
			t.Fatal(r.readingFooter())
		}
		if err != nil || exit || r.readingFooterView != expected || r.current != 0 || !r.reading || r.settings != settingsClosed {
			t.Fatalf("toque no rodapé: vista=%d, página=%d, saída=%t, erro=%v", r.readingFooterView, r.current, exit, err)
		}
	}
	// A faixa liberada pelo rodapé volta a aceitar a virada de página.
	exit, err := r.touch(context.Background(), image.Pt(right-10, footerTop+12))
	if err != nil || exit || r.current != 1 || !r.reading {
		t.Fatalf("a faixa liberada deve virar a página: página=%d, saída=%t, erro=%v", r.current, exit, err)
	}
	r.current = len(r.pages) - 1
	if status := r.readingFooter(); status != "Fim do capítulo" {
		t.Fatal(status)
	}
	r.finishReadingSession(time.Now())
	r.current = 0
	if r.session.timedPages != 0 || r.session.pageReadingTime != 0 || r.readingFooter() != "Medindo ritmo…" {
		t.Fatal("encerrar a sessão precisa reiniciar a estimativa do rodapé")
	}
	if !readSessionSummary(r.data).Ended.IsZero() {
		t.Fatal("a estimativa do rodapé não deve persistir tempo de um livro sem vínculo")
	}
}

func tintas(canvas *image.Gray, area image.Rectangle) int {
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

func TestRodapeBloqueadoPriorizaAviso(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	labels := translations["pt"]
	aviso := "Posição ainda não salva"
	comAviso := blank()
	paintReadingFooter(comAviso, style, labels, aviso, false, true, true)
	semAviso := blank()
	paintReadingFooter(semAviso, style, labels, "1 / 7 · 0%", false, true, false)

	manchete := image.Rect(margin+88, 1575, margin+700, 1615)
	if tintas(comAviso, manchete) == tintas(semAviso, manchete) {
		// A contagem igual não prova a troca do texto: compara pixel a pixel.
		igual := true
		for y := manchete.Min.Y; y < manchete.Max.Y && igual; y++ {
			for x := manchete.Min.X; x < manchete.Max.X && igual; x++ {
				igual = comAviso.GrayAt(x, y) == semAviso.GrayAt(x, y)
			}
		}
		if igual {
			t.Fatal("o aviso não muda a linha principal do rodapé bloqueado")
		}
	}
	// Sem aviso o progresso aparece à direita; com aviso a região fica vazia.
	direita := image.Rect(right-260, 1575, right, 1615)
	if tintas(semAviso, direita) == 0 {
		t.Fatal("sem aviso, o progresso devia aparecer à direita do rodapé bloqueado")
	}
	if tintas(comAviso, direita) != 0 {
		t.Fatal("com aviso, o progresso não devia disputar a linha do aviso")
	}
	// A instrução de desbloqueio continua igual nos dois quadros.
	dica := image.Rect(margin+88, 1620, right, 1662)
	for y := dica.Min.Y; y < dica.Max.Y; y++ {
		for x := dica.Min.X; x < dica.Max.X; x++ {
			if comAviso.GrayAt(x, y) != semAviso.GrayAt(x, y) {
				t.Fatalf("a instrução de desbloqueio mudou em (%d,%d)", x, y)
			}
		}
	}
	if tintas(comAviso, dica) == 0 {
		t.Fatal("a instrução de desbloqueio sumiu do rodapé bloqueado")
	}
}

func TestRedesenhoDoRodapeCobreAFaixaInteiraComToqueBloqueado(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, locked := range []bool{false, true} {
		panel := &wifiRegionDisplay{}
		r := &reader{style: style, labels: translations["pt"], data: t.TempDir(), panel: panel, reading: true, touchLocked: locked}
		section := chapter{href: "cap.xhtml", paragraphs: []string{"Um parágrafo."}}
		volume := &book{key: "amostra", length: 47, chapters: []chapter{section}}
		pages := []page{{start: anchor{section.href, 0, 0}}}
		r.useBookPages("livro.epub", volume, pages)
		r.position = filepath.Join(r.data, "posicao.json")
		if err := r.activate(context.Background(), false); err != nil {
			t.Fatal(err)
		}
		panel.regions = nil
		if err := r.redrawReadingFooter(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(panel.regions) != 1 {
			t.Fatalf("bloqueado=%t: esperava uma região parcial, vieram %d", locked, len(panel.regions))
		}
		area := panel.regions[0]
		if locked {
			if area.Min.X > margin || area.Max.X < right {
				t.Fatalf("bloqueado: a faixa parcial %v não cobre o ícone e o texto do aviso", area)
			}
		} else if area != readingFooterArea {
			t.Fatalf("desbloqueado: a área parcial mudou sem motivo: %v", area)
		}
	}
}

func TestFalhaAoSalvarComToqueBloqueadoRedesenhaAvisoInteiro(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &wifiRegionDisplay{}
	r := &reader{style: style, labels: translations["pt"], data: t.TempDir(), panel: panel, reading: true, touchLocked: true}
	section := chapter{href: "cap.xhtml", paragraphs: []string{"Um parágrafo."}}
	volume := &book{key: "amostra", length: 47, chapters: []chapter{section}}
	pages := []page{{start: anchor{section.href, 0, 0}}}
	r.useBookPages("livro.epub", volume, pages)
	if err := os.Mkdir(r.position, 0700); err != nil {
		t.Fatal(err)
	}
	if err := r.activate(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if r.notice != r.labels.saveFailed {
		t.Fatalf("a falha de gravação não virou aviso: %q", r.notice)
	}
	if len(panel.regions) != 1 {
		t.Fatalf("a falha deve redesenhar uma região parcial, vieram %d", len(panel.regions))
	}
	area := panel.regions[0]
	if area.Min.X > margin || area.Max.X < right || area.Min.Y > readingFooterTop {
		t.Fatalf("a região parcial %v não cobre o aviso inteiro", area)
	}
	quadro := panel.frames[0]
	referencia := blank()
	write(referencia, style.settingsDetail, margin+88, 1606, r.readingFooter(), ink)
	manchete := image.Rect(margin+88, 1575, margin+620, 1615)
	for y := manchete.Min.Y; y < manchete.Max.Y; y++ {
		for x := manchete.Min.X; x < manchete.Max.X; x++ {
			if quadro.GrayAt(x, y) != referencia.GrayAt(x, y) {
				t.Fatalf("o aviso redesenhado diverge em (%d,%d)", x, y)
			}
		}
	}
}

func TestPaginaComToqueBloqueadoMostraAvisoEmVezDeProgresso(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	labels := translations["pt"]
	section := chapter{href: "cap.xhtml", paragraphs: []string{"Um parágrafo para encher a página de leitura."}}
	volume := &book{key: "amostra", length: 47, chapters: []chapter{section}}
	pages := []page{{start: anchor{section.href, 0, 0}}}
	aviso := "Posição ainda não salva"

	comAviso := paintPage(style, labels, volume, pages, 0, false, style.book, defaultReadingOptions, 0, pages[0].start, 0, true, aviso, true, readingMarks{})
	progresso := paintPage(style, labels, volume, pages, 0, false, style.book, defaultReadingOptions, 0, pages[0].start, 0, true, "", false, readingMarks{})

	direita := image.Rect(right-260, 1575, right, 1615)
	if tintas(comAviso, direita) != 0 {
		t.Fatal("com o aviso, o progresso não devia aparecer no rodapé bloqueado")
	}
	if tintas(progresso, direita) == 0 {
		t.Fatal("sem aviso, o progresso devia continuar no rodapé bloqueado")
	}
	manchete := image.Rect(margin+88, 1575, margin+700, 1615)
	referencia := blank()
	write(referencia, style.settingsDetail, margin+88, 1606, aviso, ink)
	for y := manchete.Min.Y; y < manchete.Max.Y; y++ {
		for x := manchete.Min.X; x < manchete.Max.X; x++ {
			if comAviso.GrayAt(x, y) != referencia.GrayAt(x, y) {
				t.Fatalf("a linha principal não é o aviso em (%d,%d)", x, y)
			}
		}
	}
	igual := true
	for y := manchete.Min.Y; y < manchete.Max.Y && igual; y++ {
		for x := manchete.Min.X; x < manchete.Max.X && igual; x++ {
			igual = comAviso.GrayAt(x, y) == progresso.GrayAt(x, y)
		}
	}
	if igual {
		t.Fatal("o aviso não chega à linha principal do rodapé com toque bloqueado")
	}
}
