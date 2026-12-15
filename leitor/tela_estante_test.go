package main

import (
	"image"
	"image/color"
	"testing"
)

func TestCapaDaBibliotecaPreservaProporcao(t *testing.T) {
	sizes := []image.Point{image.Pt(563, 931), image.Pt(450, 726), image.Pt(700, 500), image.Pt(640, 640)}
	for _, source := range sizes {
		art := image.NewGray(image.Rectangle{Max: source})
		for _, limits := range []image.Point{shelfPanelCover.Size(), image.Pt(shelfSlotCoverWidth, shelfSlotCoverHeight)} {
			fitted := fitShelfCover(art, limits).Bounds().Size()
			if fitted.X > limits.X || fitted.Y > limits.Y {
				t.Fatalf("capa %v excedeu a área %v: %v", source, limits, fitted)
			}
			// The fitted size rounds at most one dimension down by one pixel.
			if delta := absSetting(fitted.X*source.Y - fitted.Y*source.X); delta >= max(source.X, source.Y) {
				t.Fatalf("capa %v foi deformada para %v com limite %v", source, fitted, limits)
			}
		}
	}
}

func TestCapaGeradaDaBibliotecaNaoAlongaAMoldura(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	for _, bounds := range []image.Rectangle{shelfPanelCover, image.Rect(94, 830, 284, 1090)} {
		canvas := blank()
		paintShelfCover(canvas, style, "Um livro sem capa", nil, bounds)
		center := (bounds.Min.X + bounds.Max.X) / 2
		top := bounds.Max.Y - min(bounds.Dx(), bounds.Dy()*2/3)*3/2
		if canvas.GrayAt(center, top-2) != ink || canvas.GrayAt(center, top-3) != white {
			t.Fatalf("moldura alterna fora da proporção 2:3 na área %v", bounds)
		}
	}
}

func TestEngrenagemNativaPreservaContornoESelecao(t *testing.T) {
	center := image.Pt(settingsGearSize/2, settingsGearSize/2)
	if settingsGearMask.Bounds().Size() != image.Pt(51, 51) || settingsGearMask.AlphaAt(center.X, center.Y).A != 0 {
		t.Fatal("a engrenagem precisa caber no desenho original e ter centro vazado")
	}
	smoothed := false
	for _, opacity := range settingsGearMask.Pix {
		if opacity > 0 && opacity < 255 {
			smoothed = true
			break
		}
	}
	if !smoothed {
		t.Fatal("o contorno da engrenagem não foi suavizado")
	}
	for _, sample := range []struct{ surface, glyph color.Gray }{
		{white, ink}, {ink, white},
	} {
		canvas := image.NewGray(image.Rect(0, 0, 60, 60))
		rect(canvas, canvas.Bounds(), sample.surface)
		origin := image.Pt(4, 4)
		paintSettingsGear(canvas, origin, sample.glyph)
		if canvas.GrayAt(origin.X+center.X, origin.Y+center.Y) != sample.surface ||
			canvas.GrayAt(origin.X+center.X, origin.Y+10) != sample.glyph {
			t.Fatal("o centro vazado e o contraste precisam funcionar nos dois estados")
		}
	}
}

func TestEngrenagemAlinhadaAoCabecalho(t *testing.T) {
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	screen := paintShelf(style, translations["pt"], &shelf{}, "", true, shelfReady)
	button := shelfSettings
	top, bottom := button.Max.Y, button.Min.Y
	for y := button.Min.Y; y < button.Max.Y; y++ {
		for x := button.Min.X; x < button.Max.X; x++ {
			if screen.GrayAt(x, y).Y < muted.Y {
				top, bottom = min(top, y), max(bottom, y)
			}
		}
	}
	if top > bottom || absSetting(top+bottom+1-2*deviceHeaderCenterY) > 2 {
		t.Fatalf("a engrenagem entre %d e %d não está alinhada ao centro %d", top, bottom, deviceHeaderCenterY)
	}
	if button.Min.Y+button.Max.Y != 2*deviceHeaderCenterY {
		t.Fatal("a área pressionável precisa compartilhar o centro do cabeçalho")
	}
}
