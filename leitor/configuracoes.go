package main

import (
	"context"
	"fmt"
	"image"
	"log"
)

type settingsState uint8

const (
	settingsClosed settingsState = iota
	settingsReady
	settingsConfirm
	settingsRestarting
	settingsSyncing
)

var (
	settingsRestart       = image.Rect(margin, 347, right, 469)
	settingsSync          = image.Rect(margin, 490, right, 612)
	settingsCancelButton  = image.Rect(margin, 490, 510, 612)
	settingsConfirmButton = image.Rect(542, 490, right, 612)
)

func (r *reader) settingsCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	style, labels := r.style, r.labels
	paintMark(canvas, style)
	write(canvas, style.ui, right-measure(style.ui, labels.settingsTitle), 138, labels.settingsTitle, ink)
	rect(canvas, image.Rect(margin, 177, right, 180), rule)

	noticeBaseline := 538
	switch r.settings {
	case settingsConfirm:
		write(canvas, style.shelfHeading, margin, 284, labels.restartQuestion, ink)
		centeredButton(canvas, style.action, settingsCancelButton, labels.cancel, 568, pressed == settingsCancelButton)
		centeredButton(canvas, style.action, settingsConfirmButton, labels.restartConfirm, 568, pressed == settingsConfirmButton)
		noticeBaseline = 675
	case settingsRestarting:
		write(canvas, style.shelfHeading, margin, 284, labels.restarting, ink)
		return canvas
	case settingsSyncing:
		write(canvas, style.shelfHeading, margin, 284, labels.syncing, ink)
		return canvas
	default:
		centeredButton(canvas, style.action, settingsRestart, labels.restart, 424, pressed == settingsRestart)
		if r.testSync != nil {
			centeredButton(canvas, style.action, settingsSync, labels.sync, 567, pressed == settingsSync)
			noticeBaseline = 675
		}
		footer(canvas, style, labels.library, pressed == footerArea)
	}
	for i, line := range clippedLines(style.detail, r.settingsNotice, right-margin) {
		write(canvas, style.detail, margin, noticeBaseline+i*48, line, ink)
	}
	return canvas
}

func (r *reader) touchSettings(ctx context.Context, point image.Point) error {
	if r.settings == settingsRestarting || r.settings == settingsSyncing {
		return nil
	}
	action, back := settingsRestart, footerArea
	if r.settings == settingsConfirm {
		action, back = settingsConfirmButton, settingsCancelButton
	}
	switch {
	case r.settings == settingsReady && r.testSync != nil && point.In(settingsSync):
		if err := r.confirmButton(ctx, r.settingsCanvas(settingsSync)); err != nil {
			return err
		}
		return r.syncFromSettings(ctx)
	case point.In(back):
		if err := r.confirmButton(ctx, r.settingsCanvas(back)); err != nil {
			return err
		}
		if r.settings == settingsConfirm {
			r.settings = settingsReady
		} else {
			r.settings = settingsClosed
		}
		r.settingsNotice = ""
		return r.show(ctx, false)
	case point.In(action):
		if err := r.confirmButton(ctx, r.settingsCanvas(action)); err != nil {
			return err
		}
		if r.settings == settingsReady {
			r.settings = settingsConfirm
			r.settingsNotice = ""
			return r.show(ctx, false)
		}
		return r.restartFromSettings(ctx)
	}
	return nil
}

func (r *reader) syncFromSettings(ctx context.Context) error {
	r.settings = settingsSyncing
	if err := r.show(ctx, false); err != nil {
		return err
	}
	result, err := r.testSync.send(ctx)
	r.settings = settingsReady
	switch {
	case err != nil:
		log.Printf("sincronizar com servidor de teste: %v", err)
		r.settingsNotice = r.labels.syncFailed
	case result == (syncResult{}):
		r.settingsNotice = r.labels.syncEmpty
	default:
		r.settingsNotice = fmt.Sprintf(r.labels.syncResult, result.confirmed, result.pending, result.rejected)
	}
	return r.show(ctx, false)
}

func (r *reader) restartFromSettings(ctx context.Context) error {
	if err := r.saveReading(); err != nil {
		log.Printf("salvar posição antes de reiniciar: %v", err)
		r.settingsNotice = r.labels.saveFailed
		return r.show(ctx, false)
	}
	if r.restartDevice == nil {
		r.settingsNotice = r.labels.restartUnavailable
		return r.show(ctx, false)
	}
	r.settings = settingsRestarting
	if err := r.show(ctx, false); err != nil {
		return err
	}
	if err := r.restartDevice(ctx); err != nil {
		log.Printf("reiniciar aparelho: %v", err)
		r.settings = settingsConfirm
		r.settingsNotice = r.labels.restartFailed
		return r.show(ctx, false)
	}
	return nil
}
