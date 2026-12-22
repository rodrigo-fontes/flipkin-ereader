package main

import (
	"bytes"
	"image"
	"image/draw"
	"testing"
)

func TestTelaUSBPreservaArteDoCabo(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	original := style.usbArt.(*image.Gray)
	for _, language := range []string{"pt", "en", "es"} {
		t.Run(language, func(t *testing.T) {
			reader := reader{style: style, labels: translations[language]}
			frame := reader.usbCanvas()
			for _, interval := range [][2]int{{0, 800}, {1260, 1330}, {1510, height}} {
				start, end := interval[0]*original.Stride, interval[1]*original.Stride
				if !bytes.Equal(frame.Pix[start:end], original.Pix[start:end]) {
					t.Fatal("a tradução deve manter a arte e trocar apenas as instruções")
				}
			}
			expected := blank()
			tr := reader.pairingText
			centeredText(expected, style.detail, expected.Bounds(), tr("Copie EPUB, PDF e TXT para", "Copy EPUB, PDF and TXT files to", "Copia EPUB, PDF y TXT en"), 1000, ink)
			centeredText(expected, style.action, expected.Bounds(), "extensions/flipkin-reader/livros/", 1060, ink)
			centeredText(expected, style.detail, expected.Bounds(), tr("Copie MP3 e WAV PCM de 16 bits para", "Copy MP3 and 16-bit PCM WAV files to", "Copia MP3 y WAV PCM de 16 bits en"), 1155, ink)
			centeredText(expected, style.action, expected.Bounds(), "extensions/flipkin-reader/audiolivros/", 1215, ink)
			from, to := 950*frame.Stride, 1260*frame.Stride
			if !bytes.Equal(frame.Pix[from:to], expected.Pix[from:to]) {
				t.Fatal("instruções incompletas ou sobrepostas")
			}
			for _, area := range []image.Rectangle{
				image.Rect(margin, 965, right, 1013), image.Rect(margin, 1020, right, 1076),
				image.Rect(margin, 1120, right, 1168), image.Rect(margin, 1175, right, 1231),
			} {
				draw.Draw(expected, area, image.White, image.Point{}, draw.Src)
			}
			if !bytes.Equal(expected.Pix, blank().Pix) {
				t.Fatal("o texto ultrapassou as margens ou invadiu outra linha")
			}
		})
	}
}
