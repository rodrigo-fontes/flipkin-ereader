package main

import (
	"image"
	"testing"
)

func TestRotacaoDoDescansoEUSBUsaOQuadroDaTransicao(t *testing.T) {
	sleep := image.NewGray(image.Rect(0, 0, 1, 1))
	usb := image.NewGray(image.Rect(0, 0, 1, 1))
	if got := orientationTransitionFrame(true, false, false, sleep, usb); got != sleep {
		t.Fatal("o quadro do descanso deve poder ser reapresentado com outra orientação")
	}
	if got := orientationTransitionFrame(false, true, true, sleep, usb); got != usb {
		t.Fatal("a rotação USB deve redesenhar o quadro USB do FlipKin Reader")
	}
	if got := orientationTransitionFrame(true, true, false, sleep, usb); got != nil {
		t.Fatal("a tela de descanso não deve cobrir a tela USB quando o sistema assume")
	}
	if got := orientationTransitionFrame(false, false, false, sleep, usb); got != nil {
		t.Fatal("a leitura ativa deve ser redesenhada pelo leitor")
	}
}

func TestRotacaoRespeitaTravaEAceitaSomenteRetrato(t *testing.T) {
	if !portraitChanged("U", "D", false) || !portraitChanged("D", "U", false) {
		t.Fatal("a orientação deve mudar ao virar o aparelho de um retrato para o outro")
	}
	for _, reading := range []string{"", "U", "L", "R"} {
		if portraitChanged("U", reading, false) {
			t.Fatalf("mudança indevida para %q", reading)
		}
	}
	if portraitChanged("U", "D", true) {
		t.Fatal("a trava de orientação deve valer também fora da leitura")
	}
}
