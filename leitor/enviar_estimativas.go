package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Keep the work bounded on an e-ink device, including unreadable files and
// failures. A retry is permitted later if the server still reports no total.
const maxPageEstimatesPerSync = 3
const pageEstimateRetryDelay = 24 * time.Hour

func (sync *integrationSync) sendMissingPageEstimates(ctx context.Context, estimates []consultedBook, byKey map[string][]shelfBook) error {
	if len(estimates) == 0 || sync.statePath == "" || sync.device.Token == "" {
		return nil
	}
	path := pairingCachePath(sync.statePath, sync.device, "estimativas")
	now := time.Now()
	retry := make(map[string]time.Time)
	if raw, err := readIntegrationFile(path, 256<<10); err == nil {
		var prior map[string]time.Time
		if json.Unmarshal(raw, &prior) == nil {
			for key, until := range prior {
				if until.After(now) && !until.After(now.Add(pageEstimateRetryDelay)) {
					retry[key] = until
				}
			}
		}
	}
	attempted := 0
	for _, remote := range estimates {
		if attempted == maxPageEstimatesPerSync || ctx.Err() != nil {
			break
		}
		if _, recent := retry[remote.Key]; recent {
			continue
		}
		attempted++
		retry[remote.Key] = now.Add(pageEstimateRetryDelay)
		// Persist before transmitting, since losing power can hide the reply.
		if err := sync.storePageEstimateAttempts(path, retry); err != nil {
			break
		}
		for _, entry := range byKey[remote.Key] {
			key, metadata, err := sync.bookMetadata(entry, nil)
			if err != nil || key != remote.Key || !sameEPUBFile(entry.info, sync.bookCache[entry.path].source) {
				continue
			}
			sent, err := sync.sendBookCard(ctx, entry, key, metadata, remote.Card)
			if errors.Is(err, errDeviceToken) || errors.Is(err, errUpdateReader) || errors.Is(err, errDevicePaused) {
				return err
			}
			if err != nil {
				// Preserve the progress already downloaded. Retry after cooldown.
				return nil
			}
			if sent {
				break
			}
		}
	}
	return nil
}

func (sync *integrationSync) storePageEstimateAttempts(path string, retry map[string]time.Time) error {
	dir := filepath.Dir(path)
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return err
	}
	defer unlock()
	device, err := loadPairedDevice(sync.statePath)
	if err != nil || !device.samePairing(sync.device) {
		return errDeviceStateChanged
	}
	return writeAtomic(dir, path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(retry)
	})
}
