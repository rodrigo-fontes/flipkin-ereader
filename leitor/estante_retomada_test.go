package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func abrirLivroParaRetomada(t *testing.T, filename string) *reader {
	t.Helper()
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	data := t.TempDir()
	r := &reader{style: style, labels: translations["pt"], panel: &testDisplay{}, data: data,
		shelf: &shelf{dir: filepath.Dir(filename), data: data}}
	if err := r.shelf.refresh(); err != nil {
		t.Fatal(err)
	}
	if err := r.openShelfBook(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	if !r.reading || len(r.pages) < 2 {
		t.Fatal("a prova precisa de pelo menos duas páginas")
	}
	return r
}

func TestRetomadaTXTRenomeado(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "original.txt")
	renamed := filepath.Join(dir, "revisado.TXT")
	if err := os.WriteFile(original, []byte(strings.Repeat("O rio e o mar. ", 300)), 0600); err != nil {
		t.Fatal(err)
	}
	r := abrirLivroParaRetomada(t, original)
	if err := r.turn(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	page := &r.pages[1]
	if err := os.Rename(original, renamed); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(original, []byte("Outro texto."), 0600); err != nil {
		t.Fatal(err)
	}
	check := func(r *reader, filename, title string) {
		t.Helper()
		if !r.reading || r.current != 1 || r.bookPath != filename || r.book.title != title ||
			r.shelf.last.Title != title || r.shelf.last.Path != filename {
			t.Fatalf("retomada incorreta: leitura=%t, página=%d, caminho=%s, último=%+v", r.reading, r.current, r.bookPath, r.shelf.last)
		}
	}
	r.refreshAfterUSB()
	check(r, renamed, "revisado")
	if &r.pages[1] != page {
		t.Fatal("renomear o arquivo descartou a página em memória")
	}
	again := filepath.Join(dir, "final.txt")
	if err := os.Rename(renamed, again); err != nil {
		t.Fatal(err)
	}
	reopened := &reader{style: r.style, labels: r.labels, data: r.data, automatic: true, shelf: &shelf{dir: dir, data: r.data}}
	reopened.restoreLibrary()
	check(reopened, again, "final")
}

func TestSubstituicaoPorUSBComMesmaDataETamanho(t *testing.T) {
	for _, ext := range []string{".txt", ".epub"} {
		t.Run(ext, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "livro"+ext)
			write := func(word string) {
				t.Helper()
				contents := strings.Repeat(word+" ", 1200)
				if ext == ".epub" {
					var packed bytes.Buffer
					writer := zip.NewWriter(&packed)
					// ZIP sem compressão para os dois arquivos terem o mesmo tamanho.
					for name, body := range map[string]string{
						"META-INF/container.xml": `<container><rootfiles><rootfile full-path="book.opf"/></rootfiles></container>`,
						"book.opf":               `<package><metadata><title>Livro</title></metadata><manifest><item id="c" href="c.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="c"/></spine></package>`,
						"c.xhtml":                "<html><body><p>" + contents + "</p></body></html>",
					} {
						entry, err := writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
						if err != nil {
							t.Fatal(err)
						}
						if _, err := entry.Write([]byte(body)); err != nil {
							t.Fatal(err)
						}
					}
					if err := writer.Close(); err != nil {
						t.Fatal(err)
					}
					contents = packed.String()
				}
				if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write("AAA")
			r := abrirLivroParaRetomada(t, path)
			before := r.book
			r.refreshAfterUSB()
			if !r.reading || r.book != before {
				t.Fatal("o livro inalterado foi descartado")
			}
			r.deferPageSave = true
			if err := r.turn(t.Context(), 1); err != nil {
				t.Fatal(err)
			}
			write("BBB")
			modified := before.source.ModTime()
			if err := os.Chtimes(path, modified, modified); err != nil {
				t.Fatal(err)
			}
			if actual, err := os.Stat(path); err != nil || !sameEPUBFile(before.source, actual) {
				t.Fatal("a prova deve preservar inode, tamanho e data")
			}
			r.refreshAfterUSB()
			if r.reading || r.shelf.books[0].key == before.key || r.hasBookPages(0) {
				t.Fatal("o arquivo substituto herdou a leitura anterior")
			}
			if entry := r.shelf.readRecentShelf()[path]; entry.Key == before.key {
				t.Fatal("a lista de recentes ainda aponta para o livro anterior")
			}
			if at, err := loadAnchor(r.position); err != nil || at != r.pages[1].start {
				t.Fatal("a posição pendente do original não foi salva")
			}
			if err := r.openShelfBook(t.Context(), 0); err != nil {
				t.Fatal(err)
			}
			if !r.reading || r.current != 0 || r.book.key == before.key {
				t.Fatal("a Biblioteca não abriu o livro novo desde o início")
			}
		})
	}
}
