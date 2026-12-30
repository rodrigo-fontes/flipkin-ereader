package main

import "image"

// A página tem coordenadas próprias. Menus e transições continuam no
// retrato do Oasis, inclusive quando o livro está composto em paisagem.
type pageGeometry struct {
	w, h int
}

func (p readingOptions) geometry() pageGeometry {
	if readerFeatureLandscape && p.Landscape {
		return pageGeometry{height, width}
	}
	return pageGeometry{width, height}
}

func (r *reader) onLandscapePage() bool {
	if !readerFeatureLandscape || !r.reading || !r.readingOptions.Landscape || r.retomada.ativa || r.bookLink != nil {
		return false
	}
	switch r.settings {
	case settingsClosed, settingsQuickPending, settingsHighlight:
		return true
	case settingsDictionary:
		return !r.dictionary.card.Empty()
	}
	return false
}

func (r *reader) screenGeometry() pageGeometry {
	if r.onLandscapePage() {
		return r.readingOptions.geometry()
	}
	return pageGeometry{width, height}
}

func (g pageGeometry) bounds() image.Rectangle { return image.Rect(0, 0, g.w, g.h) }
func (g pageGeometry) footerTop() int          { return g.h - actionHeight }
func (g pageGeometry) body() image.Rectangle {
	return image.Rect(margin, bodyArea.Min.Y, g.w-margin, g.footerTop()-8)
}
func (g pageGeometry) strip() image.Rectangle  { return image.Rect(0, 0, g.w, bodyArea.Min.Y) }
func (g pageGeometry) footer() image.Rectangle { return image.Rect(0, g.footerTop(), g.w, g.h) }
func (g pageGeometry) home() image.Rectangle   { return readingHomeArea.Add(image.Pt(0, g.h-height)) }
func (g pageGeometry) status() image.Rectangle {
	a := readingFooterArea.Add(image.Pt(0, g.h-height))
	a.Max.X += g.w - width
	return a
}
func (g pageGeometry) jump() image.Rectangle {
	return readingJumpButton.Add(image.Pt(g.w-width, g.h-height))
}
func (g pageGeometry) topRight(a image.Rectangle) image.Rectangle {
	return a.Add(image.Pt(g.w-width, 0))
}
func (g pageGeometry) topCenter(a image.Rectangle) image.Rectangle {
	return a.Add(image.Pt((g.w-width)/2, 0))
}
func (g pageGeometry) bottomCenter(a image.Rectangle) image.Rectangle {
	return g.topCenter(a).Add(image.Pt(0, g.h-height))
}

// O leitor é girado no sentido horário, com os botões embaixo a partir
// de U. O painel ainda aplica a meia-volta U/D e a correção do firmware.
func landscapeFrame(src *image.Gray) *image.Gray {
	b := src.Bounds()
	dst := image.NewGray(image.Rect(b.Min.Y, height-b.Max.X, b.Max.Y, height-b.Min.X))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		start := src.PixOffset(b.Min.X, y)
		i := dst.PixOffset(y, height-1-b.Min.X)
		for _, pixel := range src.Pix[start : start+b.Dx()] {
			dst.Pix[i] = pixel
			i -= dst.Stride
		}
	}
	return dst
}

func (r *reader) screenTouch(p image.Point) image.Point {
	if r.onLandscapePage() {
		return image.Pt(height-1-p.Y, p.X)
	}
	return p
}
