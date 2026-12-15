package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"time"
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
	settingsRestart         = image.Rect(margin, 347, right, 469)
	settingsRestartWithSync = image.Rect(margin, 476, right, 598)
	settingsSync            = image.Rect(margin, 276, right, 398)
	settingsCancelButton    = image.Rect(margin, 646, 510, 768)
	settingsConfirmButton   = image.Rect(542, 646, right, 768)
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
		write(canvas, style.shelfHeading, margin, 555, labels.restartQuestion, ink)
		centeredButton(canvas, style.action, settingsCancelButton, labels.cancel, 724, pressed == settingsCancelButton)
		centeredButton(canvas, style.action, settingsConfirmButton, labels.restartConfirm, 724, pressed == settingsConfirmButton)
		noticeBaseline = 831
	case settingsRestarting:
		write(canvas, style.shelfHeading, margin, 284, labels.restarting, ink)
		return canvas
	case settingsSyncing:
		write(canvas, style.shelfHeading, margin, 284, labels.syncing, ink)
		return canvas
	default:
		restart := r.restartArea()
		shade := plainAction(canvas, restart, pressed == restart)
		write(canvas, style.detail, restart.Min.X+28, restart.Min.Y+77, labels.restart, shade)
		arrow(canvas, restart.Max.X-56, restart.Min.Y+56, false, shade, 3)
		if r.syncAvailable() {
			shade := lightButtons.paint(canvas, settingsSync, buttonPressState(pressed == settingsSync))
			write(canvas, style.action, settingsSync.Min.X+28, settingsSync.Min.Y+77, labels.sync, shade)
			arrow(canvas, settingsSync.Max.X-56, settingsSync.Min.Y+56, false, shade, 3)
			rect(canvas, image.Rect(margin, 434, right, 437), rule)
			noticeBaseline = 675
		}
		footer(canvas, style, labels.library, pressed == footerArea)
	}
	for i, line := range clippedLines(style.detail, r.settingsNotice, right-margin) {
		write(canvas, style.detail, margin, noticeBaseline+i*48, line, ink)
	}
	return canvas
}

func (r *reader) syncAvailable() bool {
	return r.testSync != nil || r.integrationSync != nil
}

func (r *reader) restartArea() image.Rectangle {
	if r.syncAvailable() {
		return settingsRestartWithSync
	}
	return settingsRestart
}

func (r *reader) touchSettings(ctx context.Context, point image.Point) error {
	if r.settings == settingsRestarting || r.settings == settingsSyncing {
		return nil
	}
	action, back := r.restartArea(), footerArea
	if r.settings == settingsConfirm {
		action, back = settingsConfirmButton, settingsCancelButton
	}
	switch {
	case r.settings == settingsReady && r.syncAvailable() && point.In(settingsSync):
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
	var result syncResult
	var err error
	if r.integrationSync != nil {
		result, err = r.integrationSync.send(ctx, r.shelf)
	} else {
		result, err = r.testSync.send(ctx)
	}
	r.settings = settingsReady
	var quota *deviceQuotaError
	switch {
	case errors.As(err, &quota):
		r.settingsNotice = r.labels.syncQuotaFull
		if quota.Delay > 0 {
			minutes := int((quota.Delay + time.Minute - 1) / time.Minute)
			r.settingsNotice = fmt.Sprintf(r.labels.syncQuotaRetry, minutes)
		}
	case err != nil:
		if r.integrationSync == nil {
			log.Printf("sincronizar com servidor de teste: %v", err)
		} else {
			log.Printf("sincronizar com a API do aparelho: %v", err)
		}
		r.settingsNotice = r.labels.syncFailed
	case result.quotaNear:
		r.settingsNotice = r.labels.syncQuotaNear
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
