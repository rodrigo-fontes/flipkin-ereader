package main

import (
	"context"
	"fmt"
	"image"
	"time"
)

type syncStage int

const (
	syncPreparing syncStage = iota + 1
	syncSending
	syncConsulting
	syncFinalizing
)

type syncProgress struct {
	stage        syncStage
	books, total int
}

type syncReporter func(syncProgress)

func (report syncReporter) stage(stage syncStage) {
	if report != nil {
		report(syncProgress{stage: stage})
	}
}

func (r *reader) syncProgressText() string {
	if r.manualSyncCancelled {
		return r.pairingText("Cancelando…", "Cancelling…", "Cancelando…")
	}
	switch p := r.manualSyncProgress; p.stage {
	case syncSending:
		return r.pairingText("Enviando biblioteca e leitura…", "Uploading library and reading…", "Enviando biblioteca y lectura…")
	case syncConsulting:
		if p.total > 0 {
			return fmt.Sprintf(r.pairingText("Consultando o app · %d de %d livros", "Checking the app · %d of %d books", "Consultando la app · %d de %d libros"), p.books, p.total)
		}
		return r.pairingText("Consultando progresso no app…", "Checking progress in the app…", "Consultando el progreso en la app…")
	case syncFinalizing:
		return r.pairingText("Salvando o resultado…", "Saving the result…", "Guardando el resultado…")
	default:
		return r.pairingText("Preparando sincronização…", "Preparing to sync…", "Preparando la sincronización…")
	}
}

func (r *reader) paintSyncProgress(canvas *image.Gray, area image.Rectangle) {
	p := r.manualSyncProgress
	done := area.Dx() * int(max(syncPreparing, p.stage)-1) / int(syncFinalizing)
	if p.stage == syncConsulting && p.total > 0 {
		done += area.Dx() * p.books / p.total / int(syncFinalizing)
	}
	roundedAction(canvas, area, 5, rule)
	fill := area
	fill.Max.X = fill.Min.X + done
	roundedAction(canvas, fill, min(5, done/2), ink)
}

func (r *reader) syncBadgeArea() image.Rectangle {
	return r.screenGeometry().topRight(image.Rect(688, 14, 1114, 53))
}

func (r *reader) paintSyncBadge(canvas *image.Gray) {
	text := r.manualSyncOutcome
	if r.manualSync != nil {
		stage := max(syncPreparing, r.manualSyncProgress.stage)
		text = fmt.Sprintf(r.pairingText("Sincronizando · %d/%d", "Syncing · %d/%d", "Sincronizando · %d/%d"), stage, syncFinalizing)
		if r.manualSyncCancelled {
			text = r.syncProgressText()
		}
	}
	if text == "" || r.settings != settingsClosed {
		return
	}
	area := r.syncBadgeArea()
	face := r.style.settingsDetail
	text = ellipsis(face, text, area.Dx())
	write(canvas, face, area.Max.X-measure(face, text), centeredBaseline(face, area), text, muted)
}

func (r *reader) redrawManualSync(ctx context.Context) error {
	switch r.settings {
	case settingsClosed:
		return r.redrawArea(ctx, r.syncBadgeArea())
	case settingsAutoSync:
		return r.redrawArea(ctx, accountResultCard)
	case settingsQuick:
		return r.show(ctx, false)
	default:
		return nil
	}
}

func (r *reader) expireSyncBadge(ctx context.Context, now time.Time, visible bool) error {
	if r.manualSyncOutcome == "" || now.Before(r.manualSyncBadgeUntil) {
		return nil
	}
	r.manualSyncOutcome = ""
	if visible && r.settings == settingsClosed {
		return r.redrawManualSync(ctx)
	}
	return nil
}
