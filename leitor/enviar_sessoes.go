package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type readingSessionRecord struct {
	ClockUncertain bool            `json:"relogio_incerto,omitempty"`
	ID             string          `json:"id"`
	Type           string          `json:"tipo"`
	Key            string          `json:"chave_livro"`
	Created        time.Time       `json:"criado_em"`
	Start          time.Time       `json:"inicio"`
	End            time.Time       `json:"fim"`
	StartProgress  readingProgress `json:"pos_ini_bp"`
	EndProgress    readingProgress `json:"pos_fim_bp"`
}

func (entry *pendingReadingSession) resolveClock(clock deviceClock) bool {
	if !entry.ClockUncertain {
		return true
	}
	if entry.BootID == "" || entry.BootID != clock.BootID || clock.ServerBoot.IsZero() ||
		entry.FromBoot < 0 || entry.ToBoot-entry.FromBoot < time.Minute {
		return false
	}
	entry.Started = clock.ServerBoot.Add(entry.FromBoot).UTC().Truncate(time.Millisecond)
	entry.Ended = clock.ServerBoot.Add(entry.ToBoot).UTC().Truncate(time.Millisecond)
	entry.ClockUncertain = false
	return true
}

func (entry *pendingReadingSession) timesForSend() (time.Time, time.Time, time.Duration) {
	start, end := entry.Started, entry.Ended
	if entry.ClockUncertain && entry.FromBoot >= 0 && entry.ToBoot > entry.FromBoot {
		duration := entry.ToBoot - entry.FromBoot
		return end.Add(-duration), end, duration
	}
	return start, end, end.Sub(start)
}

func (entry *pendingReadingSession) readyToSend(links editionLinks, device pairedDevice) bool {
	clockResolvedOrMarked := entry.resolveClock(device.deviceClock) || entry.ClockUncertain
	_, _, duration := entry.timesForSend()
	return (entry.ReadingActivity || entry.StartProgress != entry.EndProgress) &&
		entry.LinkRef != "" && links.books[entry.BookKey] && links.refs[entry.BookKey] == entry.LinkRef &&
		(entry.WireID == "" || strings.HasPrefix(entry.WireID, device.DeviceID+"-")) &&
		clockResolvedOrMarked && duration >= time.Minute
}

// Called after a successful progress consultation in the same sync. Only the
// original confirmed link is eligible. A later link never inherits the session.
func (sync *integrationSync) sendReadingSessions(ctx context.Context, result *syncResult) error {
	if delay := sync.quotaWaitAt(time.Now()); delay > 0 {
		return &deviceQuotaError{Delay: delay}
	}
	batch, err := sync.prepareReadingSessionBatch()
	if err != nil || len(batch.Records) == 0 {
		return err
	}
	var response struct {
		Results    []recordReview `json:"resultados"`
		Quota      deviceQuota    `json:"cota"`
		ServerTime time.Time      `json:"hora_servidor"`
	}
	if err := sync.confirmPairing(); err != nil {
		return err
	}
	if err := sync.api.post(ctx, "lote", sync.device.Token, batch, &response); err != nil {
		var quota *deviceQuotaError
		if errors.As(err, &quota) && quota.Delay > 0 {
			sync.setQuotaDelay(quota.Delay)
		}
		return err
	}
	if response.Results == nil {
		return errors.New("resposta da API sem resultados de sessões")
	}
	review, err := reviewBatchResults(batch, true, response.Results)
	if err != nil {
		return err
	}
	if err := sync.ackReadingSessions(review); err != nil {
		return err
	}
	result.quotaNear = result.quotaNear || response.Quota.Warning == "cota_proxima"
	var full bool
	for _, item := range review.Records {
		switch item.Action {
		case "confirmar":
			result.confirmed++
		case "descartar_rejeitado":
			result.rejected++
		default:
			result.pending++
		}
		if item.Status == "retido" && (item.Reason == "cota_cheia" || item.Reason == "cota_diaria") {
			full = true
		}
	}
	if full {
		delay := quotaDelay(0, response.Quota, response.ServerTime)
		sync.setQuotaDelay(delay)
		return &deviceQuotaError{Delay: delay}
	}
	return nil
}

func (sync *integrationSync) prepareReadingSessionBatch() (batchPayload, error) {
	dir := filepath.Dir(sync.statePath)
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return batchPayload{}, err
	}
	defer unlock()
	device, err := loadPairedDevice(sync.statePath)
	if err != nil || !device.samePairing(sync.device) || device.Token == "" {
		return batchPayload{}, errDeviceStateChanged
	}
	path := readingSessionsPath(sync.statePath, device)
	entries, err := loadPendingReadingSessions(path)
	if err != nil || len(entries) == 0 {
		return batchPayload{}, err
	}
	links := loadEditionLinks(sync.statePath, device)
	count := len(entries)
	entries = limitDeferredReadingSessions(entries, links, device, currentBootID())
	var batch batchPayload
	prefix := device.DeviceID + "-"
	queue, err := sync.queue.queueForDevice(device)
	if err != nil {
		return batch, err
	}
	sequence := queue.LastSequence
	for i := range entries {
		entry := &entries[i]
		if len(batch.Records) == batchCount {
			break
		}
		if !entry.readyToSend(links, device) {
			continue
		}
		if entry.WireID == "" {
			if sequence == math.MaxUint64 {
				return batchPayload{}, errors.New("fila de leitura esgotou a sequência de registros")
			}
			sequence++
			entry.WireID = fmt.Sprintf("%s%06d", prefix, sequence)
		}
		if batch.ID == "" {
			batch.ID = device.DeviceID + "-b-" + strings.TrimPrefix(entry.WireID, prefix)
		}
		start, end, _ := entry.timesForSend()
		record, err := json.Marshal(readingSessionRecord{
			ClockUncertain: entry.ClockUncertain, ID: entry.WireID, Type: "sessao", Key: entry.BookKey,
			Created: end.UTC(), Start: start.UTC(), End: end.UTC(),
			StartProgress: entry.StartProgress, EndProgress: entry.EndProgress,
		})
		if err != nil {
			return batchPayload{}, err
		}
		batch.Records = append(batch.Records, record)
	}
	if len(batch.Records) == 0 {
		if len(entries) != count {
			return batch, storePendingReadingSessions(path, entries)
		}
		return batch, nil
	}
	// Reserve IDs before persisting any session that uses them. If the second
	// write fails, the unused identifiers are skipped on the next attempt.
	if sequence != queue.LastSequence {
		queue.Device, queue.LastSequence = device.DeviceID, sequence
		if err := storeOfflineQueue(sync.queue.filename, queue); err != nil {
			return batchPayload{}, err
		}
	}
	if err := storePendingReadingSessions(path, entries); err != nil {
		return batchPayload{}, err
	}
	return batch, nil
}

func (sync *integrationSync) ackReadingSessions(review batchReview) error {
	unlock, err := lockOfflineQueue(filepath.Dir(sync.statePath))
	if err != nil {
		return err
	}
	defer unlock()
	device, err := loadPairedDevice(sync.statePath)
	if err != nil || !device.samePairing(sync.device) {
		return errDeviceStateChanged
	}
	path := readingSessionsPath(sync.statePath, device)
	entries, err := loadPendingReadingSessions(path)
	if err != nil {
		return err
	}
	done := make(map[string]bool)
	for _, item := range review.Records {
		if item.Action == "confirmar" || item.Action == "descartar_rejeitado" {
			done[item.ID] = true
		}
	}
	return storePendingReadingSessions(path, slices.DeleteFunc(entries, func(entry pendingReadingSession) bool {
		return done[entry.WireID]
	}))
}
