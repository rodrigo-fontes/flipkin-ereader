package main

import (
	"bytes"
	"image"
	"testing"
)

func TestIconesEditoriaisDistintosNosTamanhosNativos(t *testing.T) {
	icons := []settingsIcon{iconSync, iconRestart, iconRestore, iconClearScreen, iconScanAgain}
	for _, size := range []int{40, 48, 56, 90} {
		for _, night := range []bool{false, true} {
			bg, fg := white, ink
			if night {
				bg, fg = ink, white
			}
			area := image.Rect(3, 3, 3+size, 3+size)
			bounds := area.Inset(-3)
			seen := make(map[string]settingsIcon)
			for _, icon := range icons {
				canvas := image.NewGray(bounds)
				rect(canvas, bounds, bg)
				paintControlIcon(canvas, area, icon, fg)
				if bytes.Count(canvas.Pix, []byte{bg.Y}) == len(canvas.Pix) {
					t.Fatalf("ícone %d ficou em branco a %d px", icon, size)
				}
				for y := 0; y < bounds.Max.Y; y++ {
					for x := 0; x < bounds.Max.X; x++ {
						if !image.Pt(x, y).In(area) && canvas.GrayAt(x, y) != bg {
							t.Fatalf("ícone %d saiu da área a %d px", icon, size)
						}
					}
				}
				if previous, exists := seen[string(canvas.Pix)]; exists {
					t.Fatalf("ícones %d e %d têm o mesmo desenho a %d px", previous, icon, size)
				}
				seen[string(canvas.Pix)] = icon
			}
		}
	}
}

func TestEstadosSelecionadoEPressionadoSaoDistintos(t *testing.T) {
	area := image.Rect(0, 0, 100, 60)
	center := image.Pt(50, 30)
	canvas := image.NewGray(area)
	selected := lightButtons.paint(canvas, area, buttonSelected)
	fill := canvas.GrayAt(center.X, center.Y)
	if selected != ink || fill == ink || fill == white {
		t.Fatalf("selecionado: texto=%v fundo=%v", selected, fill)
	}
	pressed := lightButtons.paint(canvas, area, buttonPressed)
	if pressed != white || canvas.GrayAt(center.X, center.Y) != ink {
		t.Fatal("pressionar precisa inverter o botão")
	}
}
