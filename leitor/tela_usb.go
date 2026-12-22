package main

import (
	"image"
	"image/draw"
)

func paintSystemMark(canvas *image.Gray, style *typography) {
	paintMarkAt(canvas, style, image.Pt(width/2, 460), 642)
}

func (r *reader) usbCanvas() *image.Gray {
	canvas := blank()
	style := r.style
	draw.Draw(canvas, canvas.Bounds(), style.usbArt, style.usbArt.Bounds().Min, draw.Src)
	// Preserva a marca, a ilustração e a linha divisória da arte original.
	text := r.pairingText
	background := canvas.GrayAt(0, 0)
	rect(canvas, image.Rect(0, 950, width, 1260), background)
	centeredText(canvas, style.detail, canvas.Bounds(), text("Copie EPUB, PDF e TXT para", "Copy EPUB, PDF and TXT files to", "Copia EPUB, PDF y TXT en"), 1000, ink)
	centeredText(canvas, style.action, canvas.Bounds(), "extensions/flipkin-reader/livros/", 1060, ink)
	centeredText(canvas, style.detail, canvas.Bounds(), text("Copie MP3 e WAV PCM de 16 bits para", "Copy MP3 and 16-bit PCM WAV files to", "Copia MP3 y WAV PCM de 16 bits en"), 1155, ink)
	centeredText(canvas, style.action, canvas.Bounds(), "extensions/flipkin-reader/audiolivros/", 1215, ink)
	if r.labels.resumeTitle == translations["pt"].resumeTitle {
		return canvas
	}

	rect(canvas, image.Rect(0, 806, width, 950), background)
	rect(canvas, image.Rect(0, 1330, width, 1510), background)
	centeredText(canvas, style.chapter, canvas.Bounds(), text("", "USB drive mode", "Modo de unidad USB"), 909, ink)
	centeredText(canvas, style.detail, canvas.Bounds(), text("", "Eject the drive on the computer", "Expulsa la unidad en el ordenador"), 1398, muted)
	centeredText(canvas, style.detail, canvas.Bounds(), text("", "before disconnecting the cable.", "antes de desconectar el cable."), 1454, muted)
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
