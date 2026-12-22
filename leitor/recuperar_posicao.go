package main

import (
	"context"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
)

var (
	retryPosition = image.Rect(margin, 545, right, 665)
	startPosition = image.Rect(margin, 700, right, 820)
)

func (r *reader) positionRecoveryCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style := blank(), r.style
	paintSettingsHeader(canvas, style, r.pairingText("Posição de leitura", "Reading position", "Posición de lectura"))
	paintSettingsText(canvas, style, r.pairingText("Não foi possível recuperar onde você parou. Tente novamente ou comece do início.", "We couldn’t recover where you stopped. Try again or start from the beginning.", "No se pudo recuperar dónde quedaste. Vuelve a intentarlo o empieza desde el principio."), margin, 346, right-margin)
	primaryButton(canvas, style.action, retryPosition, r.pairingText("Tentar de novo", "Try again", "Volver a intentar"), pressed == retryPosition)
	centeredButton(canvas, style.action, startPosition, r.pairingText("Abrir do início", "Start from the beginning", "Abrir desde el inicio"), pressed == startPosition)
	paintSettingsText(canvas, style, r.settingsNotice, margin, 914, right-margin)
	footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
	return canvas
}

func (r *reader) touchPositionRecovery(ctx context.Context, point image.Point) error {
	r.settingsNotice = ""
	switch {
	case point.In(footerArea):
		r.settings = settingsClosed
		return r.show(ctx, false)
	case point.In(retryPosition):
		r.loadReadingPosition()
		if r.positionRecovery {
			r.settingsNotice = r.pairingText("A posição continua indisponível.", "The reading position is still unavailable.", "La posición sigue sin estar disponible.")
			return r.show(ctx, false)
		}
	case point.In(startPosition):
		if err := preserveReadingPosition(r.position); err != nil {
			r.settingsNotice = r.pairingText("Não foi possível guardar uma cópia da posição anterior.", "Couldn’t make a copy of the previous position.", "No se pudo guardar una copia de la posición anterior.")
			return r.show(ctx, false)
		}
		r.positionRecovery, r.saved, r.viewAnchor = false, -1, anchor{}
	default:
		return nil
	}
	r.settings, r.notice = settingsClosed, ""
	return r.activate(ctx, false)
}

func preserveReadingPosition(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("posição anterior não é um arquivo regular")
	}
	source, err := os.Open(path)
	if err != nil {
		return err
	}
	defer source.Close()
	backup, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".recuperacao-*")
	if err != nil {
		return err
	}
	_, err = io.Copy(backup, source)
	if err == nil {
		err = backup.Sync()
	}
	err = errors.Join(err, backup.Close())
	if err != nil {
		_ = os.Remove(backup.Name())
	}
	return err
}
