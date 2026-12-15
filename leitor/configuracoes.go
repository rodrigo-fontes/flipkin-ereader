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
	settingsLighting
	settingsNetwork
)

var (
	settingsRestart         = image.Rect(margin, 347, right, 469)
	settingsRestartWithSync = image.Rect(margin, 476, right, 598)
	settingsSync            = image.Rect(margin, 276, right, 398)
	settingsCancelButton    = image.Rect(margin, 646, 510, 768)
	settingsConfirmButton   = image.Rect(542, 646, right, 768)
	settingsLight           = image.Rect(margin, 786, right, 908)
	settingsNetworkArea     = image.Rect(margin, 944, right, 1066)
)

func (r *reader) settingsCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	style, labels := r.style, r.labels
	paintMark(canvas, style)
	write(canvas, style.ui, right-measure(style.ui, labels.settingsTitle), 138, labels.settingsTitle, ink)
	rect(canvas, image.Rect(margin, 177, right, 180), rule)

	noticeBaseline := 538
	switch r.settings {
	case settingsLighting:
		r.paintLighting(canvas, pressed)
		noticeBaseline = 785
	case settingsNetwork:
		r.paintNetwork(canvas, pressed)
		noticeBaseline = 785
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
		if r.testSync != nil {
			shade := lightButtons.paint(canvas, settingsSync, buttonPressState(pressed == settingsSync))
			write(canvas, style.action, settingsSync.Min.X+28, settingsSync.Min.Y+77, labels.sync, shade)
			arrow(canvas, settingsSync.Max.X-56, settingsSync.Min.Y+56, false, shade, 3)
			rect(canvas, image.Rect(margin, 434, right, 437), rule)
			noticeBaseline = 675
		}
		if r.lighting != nil {
			shade := plainAction(canvas, settingsLight, pressed == settingsLight)
			write(canvas, style.detail, settingsLight.Min.X+28, settingsLight.Min.Y+77, labels.lighting.title, shade)
			arrow(canvas, settingsLight.Max.X-56, settingsLight.Min.Y+56, false, shade, 3)
		}
		if r.network != nil {
			shade := plainAction(canvas, settingsNetworkArea, pressed == settingsNetworkArea)
			write(canvas, style.detail, settingsNetworkArea.Min.X+28, settingsNetworkArea.Min.Y+77, labels.network.title, shade)
			arrow(canvas, settingsNetworkArea.Max.X-56, settingsNetworkArea.Min.Y+56, false, shade, 3)
		}
		footer(canvas, style, labels.library, pressed == footerArea)
	}
	for i, line := range clippedLines(style.detail, r.settingsNotice, right-margin) {
		write(canvas, style.detail, margin, noticeBaseline+i*48, line, ink)
	}
	return canvas
}

func (r *reader) restartArea() image.Rectangle {
	if r.testSync != nil {
		return settingsRestartWithSync
	}
	return settingsRestart
}

func (r *reader) touchSettings(ctx context.Context, point image.Point) error {
	if r.settings == settingsLighting {
		return r.touchLighting(ctx, point)
	}
	if r.settings == settingsNetwork {
		return r.touchNetwork(ctx, point)
	}
	if r.settings == settingsRestarting || r.settings == settingsSyncing {
		return nil
	}
	action, back := r.restartArea(), footerArea
	if r.settings == settingsConfirm {
		action, back = settingsConfirmButton, settingsCancelButton
	}
	switch {
	case r.settings == settingsReady && r.network != nil && point.In(settingsNetworkArea):
		r.settings = settingsNetwork
		r.settingsNotice = ""
		r.network.refresh(ctx)
		return r.show(ctx, false)
	case r.settings == settingsReady && r.lighting != nil && point.In(settingsLight):
		r.settings = settingsLighting
		r.settingsNotice = ""
		r.lighting.refresh(ctx)
		return r.show(ctx, false)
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
