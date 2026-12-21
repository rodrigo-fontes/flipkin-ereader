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
	due      time.Time
	alarm    bool
	cancel   context.CancelFunc
	finished <-chan manualSyncResult
}

func (s *restSync) stop() {
	s.due = time.Time{}
	s.alarm = false
	s.finished = nil
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}

func (s *restSync) start(ctx context.Context, app *reader, now time.Time) {
	s.stop()
	client := app.integrationSync
	if !app.autoSync || client == nil || app.shelf == nil || app.shelf.dir == "" || !client.pendingAutoProgress() {
		return
	}
	radio := oasisNetwork()
	if mode, err := radio.read(ctx, wirelessRadio); err != nil || mode != 1 {
		return
	}
	if wifi, err := radio.read(ctx, wifiRadio); err != nil || wifi != 1 {
		return
	}
	// Compare wall time because the monotonic clock may stop during suspension.
	s.due = now.Round(0).Add(autoSyncDelay)
}

func (s *restSync) arm(ctx context.Context, now time.Time) {
	if s.due.IsZero() || !now.Before(s.due) {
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
	if !app.autoSync || !app.lastSyncAt.IsZero() && now.Sub(app.lastSyncAt) < minSyncInterval {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	s.cancel = cancel
	client := *app.integrationSync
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
		if !client.pendingAutoProgress() {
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
	if current.Token == "" {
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
