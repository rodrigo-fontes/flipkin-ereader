package main

import (
	"image"
	"image/color"
	"image/draw"
	"strings"
)

func paintSystemMark(canvas *image.Gray, style *typography) {
	paintMarkAt(canvas, style, image.Pt(width/2, 460), 642)
}

func (r *reader) usbCanvas() *image.Gray {
	canvas := blank()
	style := r.style
	text := r.pairingText
	bounds := canvas.Bounds()
	// Reuse the illustration, logo, and divider without the Portuguese text
	// baked into the original PNG.
	background := color.GrayModel.Convert(style.usbArt.At(0, 0)).(color.Gray)
	rect(canvas, bounds, background)
	draw.Draw(canvas, image.Rect(0, 0, width, 790), style.usbArt, image.Point{}, draw.Src)
	divider := image.Rect(0, 1288, width, 1305)
	draw.Draw(canvas, divider, style.usbArt, divider.Min, draw.Src)

	folder := "flipkin-reader/livros/"
	if r.shelf != nil {
		if relative, ok := strings.CutPrefix(r.shelf.dir, "/mnt/us/extensions/"); ok {
			folder = strings.TrimSuffix(relative, "/") + "/"
		}
	}
	centeredText(canvas, style.chapter, bounds, text("Modo de unidade USB", "USB drive mode", "Modo de unidad USB"), 909, ink)
	centeredText(canvas, style.book, bounds, text("Em extensions, copie os EPUBs para", "In extensions, copy EPUBs to", "En extensions, copia los EPUB a"), 1025, ink)
	centeredText(canvas, style.action, bounds, folder, 1088, ink)
	centeredText(canvas, style.detail, bounds, text("Ejete a unidade no computador", "Eject the drive on your computer", "Expulsa la unidad en el ordenador"), 1398, muted)
	centeredText(canvas, style.detail, bounds, text("antes de desconectar o cabo.", "before disconnecting the cable.", "antes de desconectar el cable."), 1454, muted)
	return canvas
}

func (r *reader) restartingCanvas() *image.Gray {
	canvas := blank()
	paintSystemMark(canvas, r.style)
	centeredText(canvas, r.style.action, canvas.Bounds(), r.labels.restarting, 644, ink)
	message := r.pairingText("A leitura volta na mesma página.", "Reading resumes on the same page.", "La lectura se reanuda en la misma página.")
	centeredText(canvas, r.style.settingsDetail, canvas.Bounds(), message, 700, muted)
	return canvas
}
