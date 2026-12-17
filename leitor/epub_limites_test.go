package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestEPUBRecusaTextoAcumuladoAcimaDoTeto(t *testing.T) {
	var encoded bytes.Buffer
	writer := zip.NewWriter(&encoded)
	// Repetir a entrada no spine economiza espaço no teste. Cada capítulo
	// carregado ocupa memória mesmo quando referencia a mesma entrada do ZIP.
	for _, entry := range []struct{ name, content string }{
		{"META-INF/container.xml", `<container><rootfiles><rootfile full-path="livro.opf"/></rootfiles></container>`},
		{"livro.opf", `<package><metadata><title>Teto</title></metadata><manifest><item id="cap" href="cap.xhtml" media-type="application/xhtml+xml"/></manifest><spine>` +
			strings.Repeat(`<itemref idref="cap"/>`, 13) + `</spine></package>`},
		{"cap.xhtml", `<html><body><p>` + strings.Repeat("a", (4<<20)-64) + `</p></body></html>`},
	} {
		part, err := writer.Create(entry.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, entry.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(encoded.Bytes()), int64(encoded.Len()))
	if err != nil {
		t.Fatal(err)
	}
	volume, err := readBook(archive)
	if volume != nil || !errors.Is(err, errBookTextTooLarge) {
		t.Fatalf("esperava recusa pelo teto agregado, erro = %v", err)
	}
}
