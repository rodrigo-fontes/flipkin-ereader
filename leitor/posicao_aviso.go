package main

import (
	"context"
	"image"
)

// A faixa fica depois dos comandos do rodapé, sem roubar linhas do livro.
var readingSaveStatusArea = image.Rect(88, 1640, 1176, height)

func readingSaveStatus(labels words) string {
	return shelfText(labels,
		"Progresso não confirmado. Confira o espaço livre.",
		"Progress not confirmed. Check free space.",
		"Progreso no confirmado. Revisa el espacio libre.",
	)
}

func (r *reader) paintReadingSaveStatus(canvas *image.Gray) {
	if !r.readingSaveFailed {
		return
	}
	text := readingSaveStatus(r.labels)
	centeredText(canvas, r.style.settingsDetail, readingSaveStatusArea, text, 1668, ink)
}

func (r *reader) redrawReadingSaveStatus(ctx context.Context) error {
	panel, native := r.panel.(regionDisplay)
	if !native {
		return r.show(ctx, false)
	}
	frame := image.NewGray(readingSaveStatusArea)
	rect(frame, frame.Bounds(), white)
	r.paintReadingSaveStatus(frame)
	if err := panel.showRegion(ctx, r.displayFrame(frame), frame.Bounds()); err != nil {
		return err
	}
	r.refreshes++
	return nil
}
