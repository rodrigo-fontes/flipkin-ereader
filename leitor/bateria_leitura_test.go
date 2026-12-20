package main

import (
	"context"
	"image"
	"testing"
)

func TestBateriaMantemPosicaoNasTelasPrincipais(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, language := range []string{"pt", "en", "es"} {
		t.Run(language, func(t *testing.T) {
			r := reader{
				style: style, labels: translations[language], language: language,
				book: &book{title: "Livro de teste"}, pages: []page{{}}, saved: -1,
				batteryLevel: func(context.Context) int { return 12 }, deviceBattery: 12,
			}
			expected := blank()
			r.paintReaderBattery(expected)
			check := func(name string, frame *image.Gray) {
				t.Helper()
				for y := readerBatteryArea.Min.Y; y < readerBatteryArea.Max.Y; y++ {
					for x := readerBatteryArea.Min.X; x < readerBatteryArea.Max.X; x++ {
						if frame.GrayAt(x, y) != expected.GrayAt(x, y) {
							t.Fatalf("%s: indicador ou área de fundo diferente em (%d, %d)", name, x, y)
						}
					}
				}
			}
			check("Início sem Biblioteca", r.homeCanvas(homeReady))
			check("leitura", r.readingCanvas(false))
			r.shelf = &shelf{books: []shelfBook{{title: "Livro de teste", savedPage: 0, pages: 1}}}
			check("grade", r.shelfCanvas(shelfReady))
			r.shelf.largeRows = true
			check("Interface maior", r.shelfCanvas(shelfReady))
			r.shelf.continueView = true
			check("Início da Biblioteca", r.shelfCanvas(shelfReady))
			query := "Livro"
			r.shelfSearch = &query
			check("busca da Biblioteca", r.shelfCanvas(shelfReady))
		})
	}
}
