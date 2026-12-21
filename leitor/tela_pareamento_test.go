package main

import (
	"bytes"
	"context"
	"image"
	"testing"
	"time"
)

func TestPareamentoExpiraSemToqueERetiraCodigo(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	display := &testDisplay{}
	expiry := time.Now().Add(time.Minute)
	r := &reader{
		style: style, labels: translations["pt"], settings: settingsPairing, panel: display,
		pairing: pairingForm{request: pairingRequest{Code: "ABCD1234", WaitSecret: "temporario"}, expires: expiry, name: "Reader de exemplo"},
	}
	valid := r.pairCanvas(image.Rectangle{})
	if err := r.expirePairing(context.Background(), expiry.Add(-time.Millisecond), true); err != nil || r.pairing.expired {
		t.Fatalf("o código sumiu antes do prazo: %v", err)
	}
	if err := r.expirePairing(context.Background(), expiry, true); err != nil {
		t.Fatal(err)
	}
	expired := r.pairCanvas(image.Rectangle{})
	cell := image.Rect(116, 484, 228, 636)
	if !r.pairing.expired || r.pairing.request.Code != "" || r.pairing.request.WaitSecret != "" ||
		len(display.renders) != 1 || bytes.Equal(valid.SubImage(cell).(*image.Gray).Pix, expired.SubImage(cell).(*image.Gray).Pix) {
		t.Fatal("o prazo deve redesenhar a tela e remover o código e o segredo expirados")
	}
	if pairingDeviceName(pairedDevice{Name: "Reader da Família"}) != "Reader da Família" ||
		pairingDeviceName(pairedDevice{Name: "FlipKin Wing"}) != readerProductName {
		t.Fatal("o nome personalizado ou o nome padrão aprovado foi perdido")
	}
}
