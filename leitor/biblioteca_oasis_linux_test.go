package main

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// #2078: o driver precisa mandar -f ao eips no primeiro quadro de leitura,
// mesmo após atualizar só uma região da Biblioteca e antes do limite de parciais.
func TestOasisPrimeiraPaginaAposCapaParcial(t *testing.T) {
	for _, modo := range []string{"imediata", "segundo plano"} {
		t.Run(modo, func(t *testing.T) {
			dir := t.TempDir()
			writeContratoEPUB(t, filepath.Join(dir, "livro.epub"), "Livro de teste")
			style, err := newTypography()
			if err != nil {
				t.Fatal(err)
			}
			panel := &oasisPanel{dir: dir, eips: filepath.Join(dir, "eips"), nativeRotation: -1}
			if err := os.WriteFile(panel.eips, []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$0.log\"\n"), 0700); err != nil {
				t.Fatal(err)
			}
			r := reader{data: dir, shelf: &shelf{dir: dir, data: dir}, panel: panel, style: style,
				labels: translations["pt"], deferManualResume: modo == "segundo plano"}
			if err := r.shelf.refresh(); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			area := r.shelf.coverArea(0).Inset(-3)
			if err := r.redrawArea(ctx, area); err != nil {
				t.Fatal(err)
			}
			if err := r.openShelfBook(ctx, 0); err != nil {
				t.Fatal(err)
			}
			if r.deferManualResume {
				select {
				case result := <-r.bookOpen:
					if err := r.finishBookOpen(ctx, result, true); err != nil {
						t.Fatal(err)
					}
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			if !r.reading || r.current != 0 {
				t.Fatal("a primeira página não abriu")
			}
			frame := filepath.Join(dir, "quadro.png")
			data, err := os.ReadFile(frame)
			if err != nil {
				t.Fatal(err)
			}
			size, err := png.DecodeConfig(bytes.NewReader(data))
			if err != nil || size.Width != width || size.Height != height {
				t.Fatalf("quadro de leitura incompleto: %dx%d, erro %v", size.Width, size.Height, err)
			}
			log, err := os.ReadFile(panel.eips + ".log")
			if err != nil {
				t.Fatal(err)
			}
			// Capa localizada, indicação de abertura, página inteira sem deslocamento.
			want := fmt.Sprintf("-g %s -x %d -y %d\n-g %s\n-f -g %s\n", frame, area.Min.X, area.Min.Y, frame, frame)
			if string(log) != want {
				t.Fatalf("comandos do eips: %q, esperados %q", log, want)
			}
		})
	}
}
