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

func TestRotacaoParcialRespeitaStride(t *testing.T) {
	frame := image.NewGray(image.Rect(0, 0, width, height))
	for i := range frame.Pix {
		frame.Pix[i] = byte(i % 251)
	}
	area := image.Rect(42, 50, 120, 127)
	src := frame.SubImage(area).(*image.Gray)
	dst := image.NewGray(image.Rect(width-area.Max.X, height-area.Max.Y, width-area.Min.X, height-area.Min.Y))
	rotateGray180(dst, src)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			if dst.GrayAt(width-1-x, height-1-y) != frame.GrayAt(x, y) {
				t.Fatalf("pixel incorreto em %d,%d", x, y)
			}
		}
	}
}

func TestFramebufferGiraAposSensor(t *testing.T) {
	if !needsRotation("D", "U", 0, 0) || needsRotation("D", "U", 0, 2) {
		t.Fatal("o giro tardio do sistema deve cancelar a inversão do Reader")
	}
}
