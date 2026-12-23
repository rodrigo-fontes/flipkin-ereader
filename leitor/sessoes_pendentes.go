package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type readingSessionLink struct {
	pairing, bookKey, ref string
}

// A fila privada guarda o vínculo original e a identidade do envio.
type pendingReadingSession struct {
	ID, BookKey, LinkRef       string
	Started, Ended             time.Time
	StartProgress, EndProgress readingProgress
	ClockUncertain             bool
	ReadingActivity            bool
	BootID, WireID             string
	FromBoot, ToBoot           time.Duration
}

func readingSessionsPath(statePath string, device pairedDevice) string {
	return accountEventQueuePath(statePath, device, "sessoes")
}

func (r *reader) currentSessionLink() readingSessionLink {
	if !r.sessionBookLinked() {
		return readingSessionLink{}
	}
	client := r.integrationSync
	key, err := integrationBookKey(r.book.partialKey, client.device.BookSecret)
	if err != nil || client.links.refs[key] == "" {
		return readingSessionLink{}
	}
	return readingSessionLink{pairingCachePath(client.statePath, client.device, "sessoes"), key, client.links.refs[key]}
}

func loadPendingReadingSessions(path string) ([]pendingReadingSession, error) {
	raw, err := readIntegrationFile(path, offlineQueueBytes)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []pendingReadingSession
	if json.Unmarshal(raw, &entries) != nil || len(entries) > offlineQueueCount {
		return nil, errors.New("fila local de sessões inválida")
	}
	return entries, nil
}

func storePendingReadingSessions(path string, entries []pendingReadingSession) error {
	return writeAtomic(filepath.Dir(path), path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(entries)
	})
}

func (client *integrationSync) queueReadingSession(link readingSessionLink, start, end time.Time, before, after readingProgress) error {
	dir := filepath.Dir(client.statePath)
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return err
	}
	defer unlock()
	current, err := loadPairedDevice(client.statePath)
	if err != nil || current.Token == "" || !current.samePairing(client.device) || pairingCachePath(client.statePath, current, "sessoes") != link.pairing {
		return errDeviceStateChanged
	}
	latest := loadEditionLinks(client.statePath, current)
	if link.ref == "" || !latest.books[link.bookKey] || latest.refs[link.bookKey] != link.ref {
		return nil
	}
	path := readingSessionsPath(client.statePath, current)
	pending, err := loadPendingReadingSessions(path)
	if err != nil {
		return err
	}
	if len(pending) >= offlineQueueCount {
		return errors.New("fila local de sessões cheia")
	}
	id, err := newReadingEventID()
	if err != nil {
		return err
	}
	boot := currentBootID()
	from, unsureStart := current.deviceClock.stamp(start.UTC().Truncate(time.Millisecond), boot)
	to, unsureEnd := current.deviceClock.stamp(end.UTC().Truncate(time.Millisecond), boot)
	entry := pendingReadingSession{
		ID: id, BookKey: link.bookKey, LinkRef: link.ref, Started: from, Ended: to,
		StartProgress: before, EndProgress: after, ClockUncertain: unsureStart || unsureEnd, ReadingActivity: true,
	}
	if entry.ClockUncertain && boot != "" {
		if uptime, ok := deviceUptime(); ok {
			now := time.Now()
			entry.BootID = boot
			entry.FromBoot, entry.ToBoot = uptime-now.Sub(start), uptime-now.Sub(end)
		}
	}
	return storePendingReadingSessions(path, append(pending, entry))
}

// A consulta completa é aplicada com a trava da partição privada ativa.
func discardSessionsWithChangedLinks(path string, books map[string]bool, refs map[string]string) error {
	pending, err := loadPendingReadingSessions(path)
	if err != nil {
		return err
	}
	count := len(pending)
	pending = slices.DeleteFunc(pending, func(entry pendingReadingSession) bool {
		ref := refs[entry.BookKey]
		return books[entry.BookKey] && ref != "" && ref != entry.LinkRef
	})
	if len(pending) == count {
		return nil
	}
	return storePendingReadingSessions(path, pending)
}
