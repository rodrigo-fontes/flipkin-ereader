package main

import (
	"context"
	"image"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

type performanceTestDisplay struct{ testDisplay }

func (*performanceTestDisplay) showRegion(context.Context, *image.Gray, image.Rectangle) error {
	return nil
}

func TestSelecaoParcialConservaComposicaoDaPagina(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	paragraph := "Café, páginas e palavras compõem a leitura. O trecho selecionado ocupa mais de uma linha."
	section := chapter{href: "cap.xhtml", paragraphs: []string{paragraph}}
	volume := &book{key: "amostra", length: len(paragraph), chapters: []chapter{section}}
	r := reader{data: t.TempDir(), style: style, labels: translations["pt"], reading: true, panel: &performanceTestDisplay{}}
	r.useBookPages(filepath.Join(r.data, "amostra.epub"), volume, paginate(volume, style))
	r.settings = settingsHighlight
	r.highlightDraft.value = readingHighlight{Start: anchor{section.href, 0, 0}, End: anchor{section.href, 0, len(paragraph)}}
	row := r.pages[0].lines[0]
	area := image.Rect(margin, row.y-30, right, row.y+42)
	full, partial := r.readingCanvas(false), r.readingSelectionRegion(area)
	if partial.Bounds() != area {
		t.Fatalf("o quadro parcial deve manter as coordenadas da tela: %v", partial.Bounds())
	}
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if full.GrayAt(x, y) != partial.GrayAt(x, y) {
				t.Fatalf("o redesenho parcial alterou o pixel em (%d, %d)", x, y)
			}
		}
	}
}

func TestAberturaNativaPreparaLivroForaDoLaco(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "livro.epub")
	if output, err := exec.Command("python3", "teste/gerar_epub.py", filename).CombinedOutput(); err != nil {
		t.Fatalf("EPUB: %v: %s", err, output)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &performanceTestDisplay{}
	library := &shelf{dir: dir, data: dir}
	if err := library.refresh(); err != nil {
		t.Fatal(err)
	}
	r := reader{shelf: library, style: style, labels: translations["pt"], panel: panel, deferManualResume: true, data: dir}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := r.openShelfBook(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if r.reading || r.book != nil || r.bookOpen == nil || len(panel.renders) != 1 {
		t.Fatal("a interface deve mostrar primeiro o quadro de abertura")
	}
	select {
	case result := <-r.bookOpen:
		if err := r.finishBookOpen(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if !r.reading || r.bookPath != filename || r.saved != 0 || len(r.pages) == 0 {
		t.Fatal("livro e primeira página devem estar disponíveis")
	}
	if !slices.Equal(panel.renders, []bool{false, true}) {
		t.Fatalf("a leitura deve substituir o quadro de abertura com um refresco completo: %v", panel.renders)
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	reopenedPanel := &performanceTestDisplay{}
	reopened := reader{
		shelf: &shelf{dir: dir, data: dir}, style: style, labels: translations["pt"],
		panel: reopenedPanel, deferManualResume: true, data: dir,
	}
	reopened.restoreLibrary()
	if err := reopened.resumePendingBook(ctx); err != nil {
		t.Fatal(err)
	}
	if !reopened.reading || reopened.current != 1 || reopened.bookPath != filename || len(reopenedPanel.renders) != 0 {
		t.Fatal("o EPUB salvo deve estar pronto para o primeiro quadro, sem desenhar a estante")
	}
	reopened.reading = false
	if err := reopened.openShelfBook(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(reopenedPanel.renders, []bool{false, true}) {
		t.Fatalf("o livro já preparado também deve abrir com refresco completo: %v", reopenedPanel.renders)
	}
}

func TestIluminacaoAgrupaValoresConsecutivos(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	var writes []int
	values := map[lightProperty]int{frontlightLevel: 4, frontlightAuto: 0}
	lighting := &deviceLighting{
		level: 4,
		read:  func(_ context.Context, p lightProperty) (int, error) { return values[p], nil },
		write: func(_ context.Context, p lightProperty, n int) error {
			writes = append(writes, n)
			values[p] = n
			return nil
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r := reader{style: style, labels: translations["pt"], panel: &performanceTestDisplay{}, settings: settingsLighting, lighting: lighting}
	for _, level := range []int{5, 6, 7} {
		if err := r.changeLighting(ctx, lightIncrease, frontlightLevel, level); err != nil {
			t.Fatal(err)
		}
	}
	if r.lighting.level != 7 {
		t.Fatal("o painel precisa mostrar o último valor pedido")
	}
	select {
	case <-r.lightWrites.delay:
		r.startLightUpdate(ctx)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case result := <-r.lightWrites.running:
		if err := r.endLightUpdate(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if !slices.Equal(writes, []int{7}) || r.lighting.level != 7 {
		t.Fatalf("escritas no firmware: %v", writes)
	}
}

func TestSincronizacaoNativaPermiteFecharAjustesECancelar(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 1)
	r := reader{style: style, labels: translations["pt"], panel: &performanceTestDisplay{}, settings: settingsQuick, shelf: &shelf{},
		integrationSync: &integrationSync{device: pairedDevice{Token: "teste"}},
		network: &deviceNetwork{state: [2]int{1, 1}, connected: 1, read: func(ctx context.Context, _ networkRadio) (int, error) {
			select {
			case started <- struct{}{}:
			default:
			}
			<-ctx.Done()
			return -1, ctx.Err()
		}},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := r.syncFromSettings(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if r.settings != settingsQuick || r.manualSync == nil {
		t.Fatal("a sincronização deve deixar os ajustes disponíveis")
	}
	if err := r.collapseQuick(ctx); err != nil {
		t.Fatal(err)
	}
	if r.manualSync == nil || r.manualSyncCancelled || r.manualSyncProgress.stage != syncPreparing {
		t.Fatal("fechar o painel deve manter a sincronização e o progresso disponíveis em segundo plano")
	}
	r.cancelManualSync()
	select {
	case result := <-r.manualSync:
		if err := r.finishManualSync(ctx, result, true); err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if r.settings != settingsClosed || r.manualSync != nil || r.settingsNotice != "" {
		t.Fatal("cancelar não deve reabrir os ajustes nem exibir erro de rede")
	}
}

func TestResultadoDaSincronizacaoNativaLimpaQuadro(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	panel := &performanceTestDisplay{}
	r := reader{
		style: style, labels: translations["pt"], panel: panel, shelf: &shelf{},
		settings: settingsQuick, manualSyncBack: settingsQuick,
	}
	result := manualSyncResult{result: syncResult{confirmed: 1}}
	if err := r.finishManualSync(context.Background(), result, true); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(panel.renders, []bool{true}) || r.settingsNotice == "" || r.settings != settingsQuick {
		t.Fatalf("o resultado deve substituir o quadro inteiro sem sair do painel: refrescos=%v", panel.renders)
	}
}
