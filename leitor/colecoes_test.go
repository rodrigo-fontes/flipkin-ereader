package main

import (
	"context"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestColecaoLocalPelosControlesDaBiblioteca(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	catalogo := &shelf{data: data, selected: -1, books: []shelfBook{
		{title: "Livro novo", collectionKey: "a"},
		{title: "Livro em leitura", collectionKey: "b", readAt: time.Now()},
		{title: "Livro lido", collectionKey: "c", completed: true},
	}}
	r := reader{style: style, labels: translations["pt"], shelf: catalogo, data: data, panel: &testDisplay{}}
	ctx := context.Background()
	tap := func(point image.Point) {
		t.Helper()
		if _, err := r.touch(ctx, point); err != nil {
			t.Fatal(err)
		}
	}
	tap(shelfOrganize.Min)
	if r.settings != settingsShelfOrganization {
		t.Fatal("a Biblioteca deve abrir o organizador")
	}
	tap(statusButtons[shelfInProgress].Min)
	if r.settings != settingsClosed || !slices.Equal(catalogo.visibleBooks(), []int{1}) {
		t.Fatalf("a Biblioteca deve mostrar apenas o livro em leitura: %v", catalogo.visibleBooks())
	}
	tap(shelfOrganize.Min)
	tap(newCollection.Min)
	if r.settings != settingsCollectionName {
		t.Fatal("o organizador deve abrir o teclado para o nome")
	}
	for _, character := range "romances" {
		var key image.Rectangle
		r.shelfOrganization.keyboard.keys(func(label string, area image.Rectangle) {
			if label == string(character) {
				key = area
			}
		})
		if key.Empty() {
			t.Fatalf("tecla %q não encontrada", character)
		}
		tap(key.Min)
	}
	tap(keyboardSubmit.Min)
	if r.settings != settingsCollectionMembers || catalogo.collectionFilter != "romances" || len(catalogo.visibleBooks()) != 0 {
		t.Fatal("a coleção criada deve abrir vazia para selecionar livros")
	}
	tap(r.chapterListRow(0).Min)
	tap(r.chapterListRow(2).Min)
	tap(footerArea.Min)
	tap(footerArea.Min)
	if got := catalogo.visibleBooks(); !slices.Equal(got, []int{0, 2}) {
		t.Fatalf("a coleção mostra livros diferentes dos marcados: %v", got)
	}
	reopened := &shelf{data: data, books: catalogo.books}
	reopened.loadCollections()
	reopened.setShelfFilter(shelfAll, "romances")
	if got := reopened.visibleBooks(); !slices.Equal(got, []int{0, 2}) {
		t.Fatalf("a coleção não sobreviveu à reabertura: %v", got)
	}
	if err := reopened.toggleCollectionBook(0, reopened.books[0]); err != nil {
		t.Fatal(err)
	}
	if got := reopened.visibleBooks(); !slices.Equal(got, []int{2}) {
		t.Fatalf("remover um livro da coleção deixou o filtro incorreto: %v", got)
	}
	if len(reopened.books) != 3 {
		t.Fatal("remover da coleção não pode apagar um livro da Biblioteca")
	}
}

func TestColecaoMantemLivroAoRenomearEPUB(t *testing.T) {
	dir := t.TempDir()
	data := t.TempDir()
	path := filepath.Join(dir, "original.epub")
	if out, err := exec.Command("python3", "teste/gerar_epub.py", path).CombinedOutput(); err != nil {
		t.Fatalf("criar EPUB: %v, %s", err, out)
	}
	s := &shelf{dir: dir, data: data}
	if err := s.refresh(); err != nil {
		t.Fatal(err)
	}
	if err := s.saveCollections([]localCollection{{Name: "Coleção", Books: []string{s.books[0].collectionKey}}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, filepath.Join(dir, "renomeado.epub")); err != nil {
		t.Fatal(err)
	}
	if err := s.refresh(); err != nil {
		t.Fatal(err)
	}
	s.setShelfFilter(shelfAll, "Coleção")
	if got := s.visibleBooks(); !slices.Equal(got, []int{0}) || filepath.Base(s.books[0].path) != "renomeado.epub" {
		t.Fatal("renomear o EPUB não deveria tirá-lo da coleção")
	}
}

func TestConclusaoLocalAlimentaFiltroDaBiblioteca(t *testing.T) {
	s := shelf{data: t.TempDir()}
	key := strings.Repeat("a", 64)
	if err := ensureLocalCompletion(filepath.Join(s.data, key+".terminado")); err != nil {
		t.Fatal(err)
	}
	if !s.completionOnDisk(key) || s.completionOnDisk("../a") {
		t.Fatal("o marcador deve vir somente das conclusões locais do livro")
	}
	if got := (shelfBook{completed: s.completionOnDisk(key)}).readingState(); got != shelfCompleted {
		t.Fatal("uma conclusão explícita é Lido mesmo antes de a última posição chegar a 100%")
	}
}
