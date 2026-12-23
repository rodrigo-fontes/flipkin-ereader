package main

import (
	"errors"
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
// If a rollback left two versions, keep both rather than overwriting either.
func migratePairingEventQueues(statePath string, device pairedDevice) error {
	if device.Token == "" || !deviceAccount.MatchString(device.Account) {
		return nil
	}
	for _, kind := range []string{"sessoes", "conclusoes"} {
		old := pairingCachePath(statePath, device, kind)
		if _, err := os.Lstat(old); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		if _, err := readIntegrationFile(old, offlineQueueBytes); err != nil {
			return err
		}
		owner := accountEventQueuePath(statePath, device, kind)
		if _, err := os.Lstat(owner); err == nil {
			return errors.New("há duas versões da fila de eventos locais")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.Rename(old, owner); err != nil {
			return err
		}
	}
	return nil
}
