package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLicencasDoPacoteCompletasENoEmpacotar(t *testing.T) {
	obrigatoriasLicencas := []string{
		"pdf-viewer.txt",
		"pdfjs-apache-2.0.txt",
		"go-mono.txt",
		"go-bsd-3-clause.txt",
		"golang-x-image-bsd-3-clause.txt",
		"golang-x-text-bsd-3-clause.txt",
	}
	for _, nome := range obrigatoriasLicencas {
		caminho := filepath.Join("licencas", nome)
		dados, err := os.ReadFile(caminho)
		if err != nil {
			t.Fatalf("falta aviso obrigatório %s: %v", caminho, err)
		}
		if len(strings.TrimSpace(string(dados))) == 0 {
			t.Fatalf("aviso vazio: %s", caminho)
		}
	}

	pdfjs, err := os.ReadFile(filepath.Join("licencas", "pdfjs-apache-2.0.txt"))
	if err != nil {
		t.Fatal(err)
	}
	textoPDFJS := string(pdfjs)
	for _, trecho := range []string{
		"Apache License",
		"Version 2.0, January 2004",
		"END OF TERMS AND CONDITIONS",
		"Mozilla Foundation",
		"Glyph & Cog, LLC",
		"tucats/pdf-viewer",
		"src/core/ccitt.js",
		"internal/jpx",
	} {
		if !strings.Contains(textoPDFJS, trecho) {
			t.Errorf("licencas/pdfjs-apache-2.0.txt deve conter %q", trecho)
		}
	}

	for _, aviso := range []string{
		filepath.Join("recursos", "OFL-inter.txt"),
		filepath.Join("recursos", "OFL-silkscreen.txt"),
	} {
		dados, err := os.ReadFile(aviso)
		if err != nil || len(strings.TrimSpace(string(dados))) == 0 {
			t.Fatalf("falta aviso OFL obrigatório %s: %v", aviso, err)
		}
	}

	fontesLeitura := []string{
		"atkinsonhyperlegiblenext.txt",
		"bitter.txt",
		"charis.txt",
		"ebgaramond.txt",
		"lexend.txt",
		"literata.txt",
		"opendyslexic.txt",
		"sourceserif4.txt",
	}
	for _, nome := range fontesLeitura {
		caminho := filepath.Join("recursos", "fontes", nome)
		dados, err := os.ReadFile(caminho)
		if err != nil || len(strings.TrimSpace(string(dados))) == 0 {
			t.Fatalf("falta aviso de fonte de leitura %s: %v", caminho, err)
		}
	}

	empacotarDados, err := os.ReadFile("empacotar.sh")
	if err != nil {
		t.Fatal(err)
	}
	empacotar := string(empacotarDados)
	for _, esperado := range []string{
		`cp recursos/fontes/*.txt recursos/OFL-inter.txt recursos/OFL-silkscreen.txt "$destino/licencas-fontes/"`,
		`cp recursos/hyph-*.tex "$destino/licencas-hifenizacao/"`,
		`cp licencas/*.txt "$destino/licencas/"`,
	} {
		if !strings.Contains(empacotar, esperado) {
			t.Errorf("empacotar.sh deve copiar os avisos com %q", esperado)
		}
	}

	invDados, err := os.ReadFile(filepath.Join("..", "docs", "licencas.md"))
	if err != nil {
		t.Fatalf("falta inventário docs/licencas.md: %v", err)
	}
	inv := string(invDados)
	for _, item := range []string{
		"github.com/tucats/pdf-viewer",
		"pdf.js",
		"golang.org/x/image",
		"golang.org/x/text",
		"go-bsd-3-clause.txt",
		"pdfjs-apache-2.0.txt",
		"go-mono.txt",
		"OFL-inter.txt",
		"OFL-silkscreen.txt",
		"Atkinson Hyperlegible Next",
		"Bitter",
		"Charis SIL",
		"EB Garamond",
		"Lexend",
		"Literata",
		"OpenDyslexic",
		"Source Serif 4",
	} {
		if !strings.Contains(inv, item) {
			t.Errorf("docs/licencas.md deve registrar %q", item)
		}
	}
}
