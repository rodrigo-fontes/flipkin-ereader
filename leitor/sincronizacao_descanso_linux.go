package main

import (
	"context"
	"errors"
	"log"
	"time"
)

const (
	autoSyncDelay   = 30 * time.Minute
	minSyncInterval = 15 * time.Minute
	autoSyncWindow  = 90 * time.Second
)

type restSync struct {
	due          time.Time
	alarm        bool
	armRequested bool
	cancel       context.CancelFunc
	probe        <-chan bool
	finished     <-chan manualSyncResult
}

func (s *restSync) stop() {
	if s.cancel != nil {
		s.cancel()
	}
	*s = restSync{}
}

func (s *restSync) start(ctx context.Context, app *reader, now time.Time) {
	s.stop()
	if app.updateRequired || !app.autoSyncAuthorized() || app.integrationSync == nil || app.shelf == nil || app.shelf.dir == "" {
		return
	}
	client := app.integrationSync.captureAuthorizedPairing()
	expected := client.device
	ctx, cancel := context.WithCancel(ctx)
	probe := make(chan bool, 1)
	s.probe, s.cancel = probe, cancel
	// Wall time continues across suspension even if the monotonic clock stops.
	s.due = now.Round(0).Add(autoSyncDelay)
	go func() {
		defer cancel()
		if !app.autoSyncPreferencesMatch(expected) || !client.pendingAutoProgress() || ctx.Err() != nil {
			probe <- false
			return
		}
		radio := oasisNetwork()
		radio.refresh(ctx)
		probe <- ctx.Err() == nil && radio.state == [2]int{1, 1} && radio.connected == 1
	}()
}

func (s *restSync) finishProbe(ctx context.Context, available bool) {
	s.probe, s.cancel = nil, nil
	if !available {
		s.stop()
		return
	}
	if s.armRequested {
		s.arm(ctx, time.Now())
	}
}

func (s *restSync) arm(ctx context.Context, now time.Time) {
	if s.due.IsZero() || !now.Before(s.due) {
		return
	}
	if s.probe != nil {
		s.armRequested = true
		return
	}
	delay := s.due.Sub(now)
	seconds := int((delay + time.Second - 1) / time.Second)
	if err := writeOasisSetting(ctx, "com.lab126.powerd", "rtcWakeup", seconds); err != nil {
		log.Printf("armar sincronização em repouso: %v", err)
		return
	}
	s.alarm = true
}

func (s *restSync) wake(ctx context.Context, app *reader, now time.Time) {
	if s.due.IsZero() || !s.alarm || now.Before(s.due) || now.Sub(s.due) > autoSyncWindow {
		return
	}
	s.due = time.Time{}
	s.alarm = false
	if app.updateRequired || !app.autoSyncAuthorized() || app.integrationSync == nil || app.shelf == nil || !app.lastSyncAt.IsZero() && now.Sub(app.lastSyncAt) < minSyncInterval {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	s.cancel = cancel
	client := app.integrationSync.captureAuthorizedPairing()
	expected := client.device
	library := *app.shelf
	library.books = append([]shelfBook(nil), library.books...)
	results := make(chan manualSyncResult, 1)
	s.finished = results
	app.lastSyncAt = now
	go func() {
		defer cancel()
		// Give the firmware time to report that the person woke the screen.
		timer := time.NewTimer(2500 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		if !awaitRestConnection(ctx) {
			return
		}
		if !app.autoSyncPreferencesMatch(expected) || !client.pendingAutoProgress() {
			return
		}
		result, moves, err := client.sendManual(ctx, &library)
		if ctx.Err() == nil {
			results <- manualSyncResult{client: &client, result: result, moves: moves, err: err}
		}
	}()
}

func (s *restSync) finish(app *reader, completed manualSyncResult) {
	s.stop()
	sync := app.integrationSync
	if sync == nil {
		return
	}
	current, err := loadPairedDevice(sync.statePath)
	if err != nil || !current.samePairing(completed.client.device) {
		return
	}
	sync.device = current
	sync.links = completed.client.links
	sync.readingTotals = completed.client.readingTotals
	sync.quotaUntil = completed.client.quotaUntil
	app.refreshAccount()
	if errors.Is(completed.err, errUpdateReader) {
		app.updateRequired = true
		return
	}
	if errors.Is(completed.err, errDeviceToken) {
		app.reloadOpenBookAnnotations()
		if err := app.clearAutoSync(); err != nil {
			log.Printf("limpar sincronização automática em repouso: %v", err)
		}
	}
	if current.Token == "" {
		return
	}
	if errors.Is(completed.err, errDevicePaused) {
		app.manualSyncNotice = app.pausedSyncNotice()
		return
	}
	advanced, pending, applyErr := app.applyRemoteMoves(completed.moves)
	if applyErr != nil {
		log.Print("sincronização em repouso: falha ao salvar posições recebidas")
	}
	if completed.err != nil {
		return
	}
	report := captureSyncReport(completed.result, advanced, pending)
	err = sync.saveAccountSync(completed.result.serverTime, completed.result.bookCount, &report)
	if err != nil && !errors.Is(err, errDeviceStateChanged) {
		log.Print("sincronização em repouso: falha ao salvar o resultado")
	}
	app.refreshAccount()
}

// Wakeup can precede the firmware reconnecting to a known network.
func awaitRestConnection(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	radio := oasisNetwork()
	for {
		radio.refresh(ctx)
		if ctx.Err() != nil || radio.state[wirelessRadio] != 1 || radio.state[wifiRadio] == 0 {
			return false
		}
		if radio.connected == 1 {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}
