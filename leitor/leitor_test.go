package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type testDisplay struct {
	renders []bool
	err     error
	inspect func(*image.Gray)
}

func (d *testDisplay) show(_ context.Context, canvas *image.Gray, full bool) error {
	d.renders = append(d.renders, full)
	if d.inspect != nil {
		d.inspect(canvas)
	}
	return d.err
}

func TestAutomaticMarkerStatus(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "automatico")
	check := func(wantAvailable, wantEnabled bool) {
		t.Helper()
		if available, enabled := automaticMarkerStatus(marker); available != wantAvailable || enabled != wantEnabled {
			t.Fatalf("estado do volume e do marcador = %t, %t. Esperado %t, %t", available, enabled, wantAvailable, wantEnabled)
		}
	}
	check(false, false)
	if err := os.WriteFile(filepath.Join(dir, "iniciar.sh"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	check(true, false)
	if err := os.WriteFile(marker, nil, 0600); err != nil {
		t.Fatal(err)
	}
	check(true, true)
}

func TestProvaOffline(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	epub := filepath.Join(dir, "livro.epub")
	if output, err := exec.Command("python3", "teste/gerar_epub.py", epub).CombinedOutput(); err != nil {
		t.Fatalf("gerar EPUB: %v: %s", err, output)
	}
	book, err := openBook(epub)
	if err != nil {
		t.Fatal(err)
	}
	if len(book.chapters) != 2 || book.chapters[1].title != "A passagem" {
		t.Fatalf("ordem de capítulos inválida: %+v", book.chapters)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	pages := paginate(book, style)
	second := -1
	for i, page := range pages {
		for _, line := range page.lines {
			if line.y > bodyArea.Max.Y || measure(style.book, line.text) > bodyArea.Dx() {
				t.Fatalf("linha fora da área de leitura: %+v", line)
			}
		}
		if second < 0 && page.chapter == 1 {
			second = i
		}
	}
	if second < 2 || len(pages)-second < 2 {
		t.Fatalf("prova precisa de pelo menos duas páginas por capítulo: %+v", pages)
	}
	if !strings.HasPrefix(pages[second].lines[0].text, "Quando chegou à praia") {
		t.Fatalf("primeiro trecho do segundo capítulo: %q", pages[second].lines[0].text)
	}
	ctx := context.Background()
	display := &testDisplay{}
	path := filepath.Join(dir, "posicoes", book.key+".json")
	r := reader{book: book, pages: pages, style: style, labels: translations["pt"], position: path, saved: -1, panel: display}
	if err := r.show(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("o início criou uma posição: %v", err)
	}
	if err := r.activate(ctx, true); err != nil {
		t.Fatal(err)
	}
	for r.current < second {
		if err := r.turn(ctx, 1); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.turn(ctx, -1); err != nil {
		t.Fatal(err)
	}
	if r.current != second-1 || r.pages[r.current].chapter != 0 {
		t.Fatalf("retorno do capítulo 2 ficou na página %d", r.current)
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	display.err = os.ErrPermission
	if err := r.turn(ctx, 1); err != os.ErrPermission {
		t.Fatalf("falha de desenho: %v", err)
	}
	saved, err := loadAnchor(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := findPage(pages, book.chapters, saved); got != second {
		t.Fatalf("retomada = %d, esperado %d após falha de desenho", got, second)
	}
}

func TestRoteirosDoLivro(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "livros.json")
	data := []byte(`{"v":1,"livro":{"roteiros":["Clássicos Brasileiros"," ","outro1","outro2"]},"antigo":{"roteiro_nome":"Literatura brasileira"}}`)
	if err := os.WriteFile(filename, data, 0600); err != nil {
		t.Fatal(err)
	}
	s := &shelf{dir: dir, data: dir}
	if err := s.refresh(); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"livro":  "Clássicos Brasileiros, outro1, outro2",
		"antigo": "Literatura brasileira",
		"outro":  "",
	} {
		if got := s.routeNames(shelfBook{key: key}); got != want {
			t.Errorf("roteiros de %q = %q, esperado %q", key, got, want)
		}
	}
}

func TestPrimeiraAberturaDaBibliotecaAposRetomada(t *testing.T) {
	dir := t.TempDir()
	sample := filepath.Join(dir, "amostra.epub")
	if output, err := exec.Command("python3", "teste/gerar_epub.py", sample).CombinedOutput(); err != nil {
		t.Fatalf("gerar EPUB: %v: %s", err, output)
	}
	epub, err := os.ReadFile(sample)
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "vizinho.epub")
	if err := os.WriteFile(other, epub, 0600); err != nil {
		t.Fatal(err)
	}
	volume, err := openBook(sample)
	if err != nil {
		t.Fatal(err)
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	pages := paginate(volume, style)
	position := filepath.Join(dir, volume.key+".json")
	saved := pages[1].start
	saved.Byte++
	if findPage(pages, volume.chapters, saved) != 1 {
		t.Fatal("a prova precisa de uma âncora dentro da segunda página")
	}
	if err := storeAnchor(position, saved); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(position)
	if err != nil {
		t.Fatal(err)
	}
	library := &shelf{dir: dir, sample: sample, data: dir}
	r := reader{style: style, labels: translations["pt"], data: dir, shelf: library, panel: &testDisplay{}, automatic: true}
	r.restoreLibrary()
	selected := library.selected
	neighbor := 1 - selected
	if book := library.books[selected]; !r.reading || !book.counted || book.pages != len(pages) || book.savedPage != 1 {
		t.Fatalf("progresso disponível ao retomar: leitura=%t, livro=%+v", r.reading, book)
	}
	ctx := context.Background()
	if err := r.home(ctx); err != nil {
		t.Fatal(err)
	}
	if book := library.books[neighbor]; book.counted || !book.coverLoaded {
		t.Fatalf("a primeira abertura deve preparar a capa do vizinho e adiar a paginação: %+v", book)
	}
	if err := r.navigateShelf(ctx, neighbor-selected); err != nil {
		t.Fatal(err)
	}
	if book := library.books[neighbor]; !book.counted || book.pages != len(pages) || book.savedPage != 1 {
		t.Fatalf("progresso do vizinho após a seleção: %+v", book)
	}
	if _, err := r.touch(ctx, shelfRead.Min); err != nil {
		t.Fatal(err)
	}
	if !r.reading || r.current != 1 || r.bookPath != other || r.readingPending {
		t.Fatalf("retomada pela Biblioteca: leitura=%t, página=%d, livro=%q, gravação pendente=%t", r.reading, r.current, r.bookPath, r.readingPending)
	}
	afterRestart := reader{style: style, labels: translations["pt"], data: dir, automatic: true,
		shelf: &shelf{dir: dir, sample: sample, data: dir}, panel: &testDisplay{}}
	afterRestart.restoreLibrary()
	if !afterRestart.reading || afterRestart.current != 1 || afterRestart.bookPath != other {
		t.Fatalf("retomada após reinício: leitura=%t, página=%d, livro=%q", afterRestart.reading, afterRestart.current, afterRestart.bookPath)
	}
	if got, err := os.ReadFile(position); err != nil || !bytes.Equal(got, original) {
		t.Fatalf("a retomada alterou a âncora %s para %s, erro %v", original, got, err)
	}
}

func TestBibliotecaConfirmaComandosSemAlterarPosicoes(t *testing.T) {
	dir := t.TempDir()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	type feedbackFrame struct {
		back, next, action color.Gray
	}
	var frames []feedbackFrame
	panel := &testDisplay{inspect: func(canvas *image.Gray) {
		frames = append(frames, feedbackFrame{
			back:   canvas.GrayAt(shelfBack.Min.X+8, shelfBack.Min.Y+8),
			next:   canvas.GrayAt(shelfNext.Min.X+8, shelfNext.Min.Y+8),
			action: canvas.GrayAt(shelfRead.Min.X+10, shelfRead.Min.Y+10),
		})
	}}
	library := &shelf{books: []shelfBook{
		{title: "Primeiro", path: filepath.Join(dir, "primeiro.epub"), counted: true, coverLoaded: true, savedPage: -1},
		{title: "Último", path: filepath.Join(dir, "ultimo.epub"), counted: true, coverLoaded: true, savedPage: -1},
	}}
	r := reader{shelf: library, data: dir, style: style, labels: translations["pt"], panel: panel, automatic: true}
	ctx := context.Background()
	if err := r.turn(ctx, -1); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 || frames[0].back != ink || library.selected != 0 {
		t.Fatalf("botão físico no início: seleção %d, telas %v", library.selected, frames)
	}
	if _, err := r.touch(ctx, shelfNext.Min); err != nil {
		t.Fatal(err)
	}
	if err := r.turn(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 3 || frames[1].next != ink || frames[2].next != ink || library.selected != 1 {
		t.Fatalf("toque e botão físico no fim: seleção %d, telas %v", library.selected, frames)
	}
	if _, err := r.touch(ctx, shelfRead.Min); err != nil {
		t.Fatal(err)
	}
	if len(frames) != 5 || frames[3].action != ink || frames[4].action != white || r.notice != r.labels.bookFailed || r.reading {
		t.Fatalf("abertura inválida: telas %v, mensagem %q", frames, r.notice)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("comandos escreveram dados sem abrir um EPUB: %v, %v", files, err)
	}
}

func TestBotaoBibliotecaConfirmaToqueAntesDaTrocaDeTela(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	var fills []color.Gray
	inside := footerArea.Min.Add(image.Pt(14, 14))
	panel := &testDisplay{inspect: func(canvas *image.Gray) {
		fills = append(fills, canvas.GrayAt(inside.X, inside.Y))
	}}
	dir := t.TempDir()
	r := reader{
		book: &book{}, pages: []page{{}}, reading: true, automatic: true,
		style: style, labels: translations["pt"], panel: panel, shelf: &shelf{dir: dir, data: dir},
	}
	r.labels.home = r.labels.library
	ctx := context.Background()
	if err := r.show(ctx, true); err != nil {
		t.Fatal(err)
	}
	if exit, err := r.touch(ctx, inside); err != nil || exit {
		t.Fatalf("toque em Biblioteca: saída %t, erro %v", exit, err)
	}
	if len(fills) != 3 || fills[0] != white || fills[1] != ink || fills[2] != white ||
		panel.renders[1] || panel.renders[2] || r.reading {
		t.Fatalf("transição para a Biblioteca: preenchimentos %v, refrescos %v, leitura %t", fills, panel.renders, r.reading)
	}
}

func TestBotaoPressionadoUsaContrasteDaPaleta(t *testing.T) {
	area := image.Rect(0, 0, 16, 16)
	for _, palette := range []buttonPalette{lightButtons, {foreground: white, background: ink}} {
		canvas := image.NewGray(area)
		if text := palette.paint(canvas, area, buttonReady); text != palette.foreground || canvas.GrayAt(8, 8) != palette.background {
			t.Fatalf("estado de repouso com paleta %+v", palette)
		}
		if text := palette.paint(canvas, area, buttonPressed); text != palette.background || canvas.GrayAt(8, 8) != palette.foreground {
			t.Fatalf("estado pressionado com paleta %+v", palette)
		}
	}
}
