package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func accountEventQueuePath(statePath string, device pairedDevice, kind string) string {
	if !deviceAccount.MatchString(device.Account) {
		return pairingCachePath(statePath, device, kind)
	}
	return filepath.Join(filepath.Dir(statePath), kind+"-"+device.Account+".json")
}

// Called under the offline queue lock while the old token is still available.
func migratePairingEventQueues(statePath string, device pairedDevice) error {
	if device.Token == "" || !deviceAccount.MatchString(device.Account) {
		return nil
	}
	for _, kind := range []string{"sessoes", "conclusoes"} {
		old := pairingCachePath(statePath, device, kind)
		legacy, err := readIntegrationFile(old, offlineQueueBytes)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		owner := accountEventQueuePath(statePath, device, kind)
		if _, err := os.Lstat(owner); errors.Is(err, os.ErrNotExist) {
			if err := os.Rename(old, owner); err != nil {
				return err
			}
			continue
		} else if err != nil {
			return err
		}
		var conflict bool
		switch kind {
		case "sessoes":
			conflict, err = mergeReadingSessionQueues(owner, old)
		case "conclusoes":
			conflict, err = mergeCompletionQueues(owner, old)
		}
		if err != nil {
			return err
		}
		if conflict {
			// The active record may already carry the identity used in a send.
			// Keep the rollback copy privately without re-enqueuing a second event.
			backup := fmt.Sprintf("%s-%s-retorno-%x.json", owner, kind, sha256.Sum256(legacy))
			if err := os.Rename(old, backup); err != nil {
				return err
			}
		} else if err := os.Remove(old); err != nil {
			return err
		}
	}
	return nil
}

func mergeReadingSessionQueues(owner, old string) (bool, error) {
	active, err := loadPendingReadingSessions(owner)
	if err != nil {
		return false, err
	}
	legacy, err := loadPendingReadingSessions(old)
	if err != nil {
		return false, err
	}
	byID := make(map[string]pendingReadingSession, len(active))
	for _, entry := range active {
		byID[entry.ID] = entry
	}
	var conflict bool
	for _, entry := range legacy {
		previous, exists := byID[entry.ID]
		if exists {
			conflict = conflict || previous != entry
			continue
		}
		active = append(active, entry)
		byID[entry.ID] = entry
	}
	return conflict, storeMergedEventQueue(owner, active, len(active))
}

func mergeCompletionQueues(owner, old string) (bool, error) {
	active, err := loadPendingCompletions(owner)
	if err != nil {
		return false, err
	}
	legacy, err := loadPendingCompletions(old)
	if err != nil {
		return false, err
	}
	var conflict bool
	for key, entry := range legacy {
		previous, exists := active[key]
		if exists {
			conflict = conflict || previous != entry
			continue
		}
		active[key] = entry
	}
	return conflict, storeMergedEventQueue(owner, active, len(active))
}

func storeMergedEventQueue(path string, entries any, count int) error {
	data, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	if count > offlineQueueCount || len(data)+1 > offlineQueueBytes {
		return errors.New("as duas filas juntas excedem o limite local")
	}
	return writeAtomic(filepath.Dir(path), path, func(file *os.File) error {
		_, err := file.Write(append(data, '\n'))
		return err
	})
}
