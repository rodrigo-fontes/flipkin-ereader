// Uso na raiz: go run tools/gerar_boot_oasis.go ../flipkin/docs/arte_aparelho/1995_1996
// O primeiro quadro é o pássaro já distribuído. Barra e reinício vêm da #1995.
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
	f, err := os.Open(nome)
	conferir(err)
	defer f.Close()
	src, err := png.Decode(f)
	conferir(err)
	if src.Bounds() != image.Rect(0, 0, 1264, 1680) {
		panic("resolução inesperada")
	}
	g := image.NewGray(src.Bounds())
	draw.Draw(g, g.Bounds(), src, image.Point{}, draw.Src)
	for _, v := range g.Pix {
		if v%17 != 0 {
			panic("referência fora dos 16 tons: " + nome)
		}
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
	if len(os.Args) != 2 {
		panic("informe a pasta das artes 1995_1996")
	}
	primeiro := carregar(filepath.Join(destino, "reader/carregamento.png"))
	arte := func(nome string) *image.Gray {
		return carregar(filepath.Join(os.Args[1], nome+"_16tons.png"))
	}
	abertura := arte("abertura")
	pt, es, en := arte("reinicio_pt"), arte("reinicio_es"), arte("reinicio_en")
	if !bytes.Equal(pt.Pix, es.Pix) {
		panic("as legendas PT e ES deixaram de ser idênticas")
	}
	salvarPNG("marca-firmware", primeiro, false)
	salvarPNG("abertura", abertura, false)
	salvarPNG("reader/barra", abertura, true)
	salvarRAW("intermediaria-esquerda", primeiro, false)
	salvarRAW("intermediaria-direita", primeiro, true)
	for nome, reinicio := range map[string]*image.Gray{"reinicio": pt, "reinicio-en": en} {
		salvarPNG("reader/"+nome, reinicio, true)
		salvarPNG("reader/"+nome+"-reserva", reinicio, false)
		salvarRAW(nome, reinicio, false)
	}
}
