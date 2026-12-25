package main

import (
	"bytes"
	"compress/gzip"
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
	abertura := quadro(pasta+"/carregamento.png", true)
	reinicio := quadro(pasta+"/reinicio.png", true)
	if !bytes.Equal(abertura.Pix, quadro(base+"/abertura.png", false).Pix) ||
		!bytes.Equal(reinicio.Pix, quadro(pasta+"/reinicio-reserva.png", false).Pix) {
		t.Fatal("a arte de reserva difere da arte principal")
	}
	temMarca := false
	for y := 420; y < 500; y++ {
		i := primeiro.PixOffset(311, y)
		logo := primeiro.Pix[i : i+642]
		temMarca = temMarca || bytes.Contains(logo, []byte{17})
		if !bytes.Equal(logo, abertura.Pix[i:i+642]) || !bytes.Equal(logo, reinicio.Pix[i:i+642]) {
			t.Fatalf("assinatura desalinhada na linha %d", y)
		}
	}
	if !temMarca {
		t.Fatal("assinatura ausente no primeiro quadro")
	}
	for _, tc := range []struct {
		nome  string
		tela  *image.Gray
		girar bool
	}{
		{"intermediaria-esquerda", primeiro, false},
		{"intermediaria-direita", primeiro, true},
		{"reinicio", reinicio, false},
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
