package main

import (
	"bytes"
	"image"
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
			if language == "pt" {
				if !bytes.Equal(frame.Pix, original.Pix) {
					t.Fatal("a tela em português deve reproduzir a arte original inteira")
				}
				return
			}
			endOfIllustration := 800 * original.Stride
			if !bytes.Equal(frame.Pix[:endOfIllustration], original.Pix[:endOfIllustration]) ||
				bytes.Equal(frame.Pix[endOfIllustration:], original.Pix[endOfIllustration:]) {
				t.Fatal("a tradução deve manter a arte e trocar apenas as instruções")
			}
		})
	}
}
