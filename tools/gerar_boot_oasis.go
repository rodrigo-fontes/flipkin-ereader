// Uso na raiz do repositório: go run tools/gerar_boot_oasis.go /caminho/desenho/png
// As referências 24–26 já incluem a assinatura Editorial rasterizada a 642 × 80.
// O firmware 5.16.2.1.1 exige PNG indexado de 4 bits no Blanket e linhas RAW de 1280 bytes.
package main

import (
	"bytes"
	"compress/gzip"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
)

const destino = "kindle/extensions/flipkin-tela"

func conferir(err error) {
	if err != nil {
		panic(err)
	}
}
func carregar(nome string) *image.Gray {
	f, err := os.Open(filepath.Join(os.Args[1], nome+".png"))
	conferir(err)
	defer f.Close()
	src, err := png.Decode(f)
	conferir(err)
	if src.Bounds() != image.Rect(0, 0, 1264, 1680) {
		panic("resolução inesperada")
	}
	g := image.NewGray(src.Bounds())
	draw.Draw(g, g.Bounds(), src, image.Point{}, draw.Src)
	// Arredondar ao nível de cinza mais próximo sem difusão de erro.
	for i, v := range g.Pix {
		g.Pix[i] = byte((int(v) + 8) / 17 * 17)
	}
	return g
}

func salvarPNG(nome string, g *image.Gray, indexado bool) {
	var quadro image.Image = g
	if indexado {
		p := make(color.Palette, 16)
		for i := range p {
			p[i] = color.Gray{Y: byte(17 * i)}
		}
		indexed := image.NewPaletted(g.Bounds(), p)
		for i, v := range g.Pix {
			indexed.Pix[i] = v / 17
		}
		quadro = indexed
	}
	var out bytes.Buffer
	conferir(png.Encode(&out, quadro))
	conferir(os.WriteFile(filepath.Join(destino, nome+".png"), out.Bytes(), 0644))
}

func salvarRAW(nome string, g *image.Gray, girar bool) {
	// O retrato U gira só a área visível. As 16 colunas de preenchimento ficam à direita.
	raw := make([]byte, 1280*1680)
	for i := range g.Pix {
		j := i
		if girar {
			j = len(g.Pix) - 1 - i
		}
		raw[(i/1264)*1280+i%1264] = g.Pix[j]
	}
	var out bytes.Buffer
	z := gzip.NewWriter(&out)
	_, err := z.Write(raw)
	conferir(err)
	conferir(z.Close())
	conferir(os.WriteFile(filepath.Join(destino, "reader", nome+".raw.gz"), out.Bytes(), 0644))
}

func main() {
	primeiro := carregar("24-primeiro-quadro")
	abertura := carregar("25-carregamento")
	reinicio := carregar("26-reiniciando")
	for y := 420; y < 500; y++ {
		i := primeiro.PixOffset(311, y)
		for _, g := range []*image.Gray{abertura, reinicio} {
			if !bytes.Equal(primeiro.Pix[i:i+642], g.Pix[i:i+642]) {
				panic("assinatura divergente")
			}
		}
	}
	salvarPNG("marca-firmware", primeiro, false)
	salvarPNG("abertura", abertura, false)
	salvarPNG("reader/carregamento", abertura, true)
	salvarPNG("reader/reinicio", reinicio, true)
	salvarPNG("reader/reinicio-reserva", reinicio, false)
	salvarRAW("intermediaria-esquerda", primeiro, false)
	salvarRAW("intermediaria-direita", primeiro, true)
	salvarRAW("reinicio", reinicio, false)
}
