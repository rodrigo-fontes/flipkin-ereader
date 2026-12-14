package main

import (
	"context"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type testDisplay struct {
	renders []bool
	err     error
}

func (d *testDisplay) show(_ context.Context, _ *image.Gray, full bool) error {
	d.renders = append(d.renders, full)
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
	if err := r.activate(ctx); err != nil {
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
