package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// As artes são consumidas por três componentes do firmware. Verifique os
// arquivos reais, inclusive a rotação e o preenchimento fora da área visível.
func TestQuadrosBootOasis(t *testing.T) {
	const base = "../kindle/extensions/flipkin-tela"
	const largura, altura, passo = 1264, 1680, 1280
	const pasta = base + "/reader"
	quadro := func(nome string, indexado bool) *image.Gray {
		t.Helper()
		b, err := os.ReadFile(nome)
		if err != nil {
			t.Fatal(err)
		}
		src, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		if src.Bounds() != image.Rect(0, 0, largura, altura) {
			t.Fatalf("%s fora do tamanho nativo: %v", nome, src.Bounds())
		}
		// O Blanket exige PNG de paleta de 4 bits, as reservas usam cinza de 8 bits.
		bits, tipo := byte(8), byte(0)
		if indexado {
			bits, tipo = 4, 3
		}
		if b[24] != bits || b[25] != tipo {
			t.Fatalf("%s com profundidade ou tipo PNG incompatível", nome)
		}
		g := image.NewGray(src.Bounds())
		draw.Draw(g, g.Bounds(), src, image.Point{}, draw.Src)
		for i, v := range g.Pix {
			if v%17 != 0 {
				t.Fatalf("%s com tom fora da escala no pixel %d", nome, i)
			}
		}
		return g
	}
	primeiro := quadro(base+"/marca-firmware.png", false)
	ave := quadro(pasta+"/carregamento.png", true)
	abertura := quadro(pasta+"/barra.png", true)
	reinicio := quadro(pasta+"/reinicio.png", true)
	ingles := quadro(pasta+"/reinicio-en.png", true)
	if !bytes.Equal(ave.Pix, primeiro.Pix) ||
		!bytes.Equal(abertura.Pix, quadro(base+"/abertura.png", false).Pix) ||
		!bytes.Equal(ingles.Pix, quadro(pasta+"/reinicio-en-reserva.png", false).Pix) ||
		!bytes.Equal(reinicio.Pix, quadro(pasta+"/reinicio-reserva.png", false).Pix) {
		t.Fatal("a arte de reserva difere da arte principal")
	}
	// Pixels decodificados das referências da #1940. A ave precede a barra.
	// As legendas pt/es da #1995 são idênticas. O logo maior começa em y=641.
	for _, ref := range []struct {
		nome   string
		imagem *image.Gray
		soma   string
	}{
		{"pássaro", ave, "4e08c5ef91a413de991e74c07c83fc1464c201076bf981f4a5dcefa0f91e2cde"},
		{"barra", abertura, "1be3966dd01bec42f47f4204f3212605495652c8a81144721037e985788aba78"},
		{"reinicio_pt/es", reinicio, "da8a117212a7f3b24919f8cefe0f34da34d69aca2a77182af200f13f1dcecda4"},
		{"reinicio_en", ingles, "bcea1f3f7a9c8c66508b30e6bb1b0d54250df503db23be3e6f6a0d35578ba4c1"},
	} {
		if fmt.Sprintf("%x", sha256.Sum256(ref.imagem.Pix)) != ref.soma {
			t.Fatalf("%s diverge da arte aprovada", ref.nome)
		}
	}
	for _, tc := range []struct {
		nome  string
		tela  *image.Gray
		girar bool
	}{
		{"intermediaria-esquerda", primeiro, false},
		{"intermediaria-direita", primeiro, true},
		{"reinicio", reinicio, false},
		{"reinicio-en", ingles, false},
	} {
		t.Run(tc.nome, func(t *testing.T) {
			f, err := os.Open(filepath.Join(pasta, tc.nome+".raw.gz"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			r, err := gzip.NewReader(f)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			raw, err := io.ReadAll(io.LimitReader(r, passo*altura+1))
			if err != nil || len(raw) != passo*altura {
				t.Fatalf("quadro inválido: %d bytes, %v", len(raw), err)
			}
			for i, v := range raw {
				x, y := i%passo, i/passo
				if x >= largura {
					if v != 0 {
						t.Fatalf("preenchimento incorreto em %d,%d", x, y)
					}
					continue
				}
				if tc.girar {
					x, y = largura-1-x, altura-1-y
				}
				if v != tc.tela.GrayAt(x, y).Y {
					t.Fatalf("pixel divergente em %d,%d", x, y)
				}
			}
		})
	}
}
