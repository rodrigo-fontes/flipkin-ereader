package main

import (
	"image"
	"image/color"
)

func paintSystemMark(canvas *image.Gray, style *typography) {
	paintMarkAt(canvas, style, image.Pt(width/2, 460), 642)
}

func (r *reader) usbCanvas() *image.Gray {
	canvas := blank()
	style := r.style
	text := r.pairingText
	paintSystemMark(canvas, style)

	// A ilustração aprovada usa módulos de 16 pixels sem antialiasing.
	usbParts := []struct {
		shade color.Gray
		cells [][4]int
	}{
		{color.Gray{Y: 153}, [][4]int{{0, 6, 2, 2}, {2, 5, 2, 4}, {4, 6, 6, 2}, {13, 6, 5, 1}, {13, 8, 3, 1}}},
		{ink, [][4]int{{10, 3, 12, 1}, {10, 10, 12, 1}, {10, 3, 1, 8}, {21, 3, 1, 8},
			{22, 4, 7, 1}, {22, 9, 7, 1}, {28, 4, 1, 6}, {24, 6, 2, 1}, {24, 8, 2, 1}}},
	}
	for _, part := range usbParts {
		for _, cell := range part.cells {
			x, y := 400+cell[0]*16, 610+cell[1]*16
			rect(canvas, image.Rect(x, y, x+cell[2]*16, y+cell[3]*16), part.shade)
		}
	}

	centeredText(canvas, style.chapter, canvas.Bounds(), text("USB conectado", "USB connected", "USB conectado"), 933, ink)
	centeredText(canvas, style.detail, canvas.Bounds(), text("Copie arquivos EPUB para a pasta", "Copy EPUB files to the folder", "Copia archivos EPUB en la carpeta"), 1038, ink)
	folder := image.Rect(164, 1064, 1100, 1170)
	rect(canvas, folder, color.Gray{Y: 153})
	rect(canvas, folder.Inset(2), white)
	centeredText(canvas, style.ui, folder, "extensions/flipkin-reader/livros/", centeredBaseline(style.ui, folder), ink)
	rect(canvas, image.Rect(332, 1250, 932, 1252), color.Gray{Y: 153})
	eject := text("Ejete no computador para voltar à leitura.", "Eject on the computer to return to reading.", "Expulsa el dispositivo en el ordenador para volver a la lectura.")
	for i, line := range wrap(style.detail, eject, 1000) {
		centeredText(canvas, style.detail, canvas.Bounds(), line.text, 1328+i*48, ink)
	}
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
