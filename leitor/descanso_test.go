package main

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestDescansoSemPet(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, language: "pt", labels: translations["pt"]}
	shelf := r.sleepCanvas()
	r.reading = true
	r.book = &book{title: "Dom Casmurro", author: "Machado de Assis"}
	r.pages = make([]page, 472)
	r.current = 13
	reading := r.sleepCanvas()
	if bytes.Equal(shelf.Pix, reading.Pix) {
		t.Fatal("leitura não mostrou o livro")
	}
	r.current++
	if bytes.Equal(reading.Pix, r.sleepCanvas().Pix) {
		t.Fatal("página não atualizada")
	}
	r.settings = settingsQuick
	if bytes.Equal(shelf.Pix, r.sleepCanvas().Pix) {
		t.Fatal("ajustes abertos sobre o livro ocultaram a leitura atual")
	}
	r.settings = settingsClosed
	r.pages = nil
	if !bytes.Equal(shelf.Pix, r.sleepCanvas().Pix) {
		t.Fatal("posição indisponível mostrou detalhes de leitura")
	}
}

func TestDescansoNaBibliotecaUsaUltimaPosicaoConfirmada(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{
		style: style, language: "pt", labels: translations["pt"],
		book: &book{title: "Dom Casmurro", key: "casmurro"}, bookPath: "casmurro.epub",
		pages: []page{{}, {progress: 2000}, {progress: 3000}}, current: 1, reading: true,
	}
	want := r.sleepCanvas()
	r.reading, r.current = false, 2
	r.shelf = &shelf{
		last:  lastBook{Path: r.bookPath, Key: r.book.key},
		books: []shelfBook{{path: r.bookPath, key: r.book.key, pages: 3, savedPage: 1}},
	}
	if !bytes.Equal(r.sleepCanvas().Pix, want.Pix) {
		t.Fatal("navegar pela biblioteca não deve ocultar a última posição confirmada")
	}
	r.shelf.last.Key = "outro-livro"
	fallback := r.sleepCanvas()
	art := style.sleepArt
	origin := image.Pt((width-art.Bounds().Dx())/2, 430)
	for y := 0; y < art.Bounds().Dy(); y++ {
		for x := 0; x < art.Bounds().Dx(); x++ {
			if fallback.GrayAt(origin.X+x, origin.Y+y) != color.GrayModel.Convert(art.At(x, y)) {
				t.Fatal("sem posição correspondente deve aparecer a arte de descanso sem livro")
			}
		}
	}
}

func TestDescansoComPet(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	r := reader{style: style, language: "pt", labels: translations["pt"], book: &book{title: "Dom Casmurro"}, pages: []page{{progress: 4300}}}
	art := blank()
	rect(art, image.Rect(367, 370, 897, 930), color.Gray{Y: 140})
	minutes, days, progress := 45, 2, 2300
	data := petPresentation{
		Name: "Pipo", Date: "2026-12-16", Health: "bem", Progress: &progress, BookKey: "livro-atual",
		Total: petReadingStats{Minutes: &minutes, Days: &days},
		Book:  petReadingStats{Minutes: &minutes, Days: &days},
	}
	shelf := r.paintPetRest(art, &data, "", false)
	reading := r.paintPetRest(art, &data, data.BookKey, true)
	otherBook := r.paintPetRest(art, &data, "outro-livro", true)
	if bytes.Equal(shelf.Pix, reading.Pix) || bytes.Equal(reading.Pix, otherBook.Pix) {
		t.Fatal("os estados do pet ou as estatísticas por livro não foram diferenciados")
	}
	noStats := data
	noStats.Book = petReadingStats{}
	if want := r.paintPetRest(art, &noStats, data.BookKey, true); !bytes.Equal(want.Pix, otherBook.Pix) {
		t.Fatal("dados de outro livro devem aparecer como indisponíveis")
	}
}

func TestCartoesDeDescansoSomenteComDadosDisponiveis(t *testing.T) {
	zero, invalid := 0, -1
	for lang, labels := range petRestTranslations {
		if cards := petRestCards(labels, petReadingStats{Days: &invalid}, "", lang); len(cards) != 0 {
			t.Fatal(cards)
		}
		if cards := petRestCards(labels, petReadingStats{Days: &zero}, "bem", lang); len(cards) != 2 || cards[0].value != "0" || cards[1].value != labels.states["bem"] {
			t.Fatal(cards)
		}
	}
}
