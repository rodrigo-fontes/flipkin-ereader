package main

import (
	"errors"
	"os"
	"path/filepath"
)

type consultedCompletion struct {
	ID    string `json:"conclusao_id"`
	State string `json:"estado"`
}

type completionReversal struct {
	book, linkRef, id string
}

func (sync *integrationSync) applyCompletionReversals(data string, reversals []completionReversal) (map[string]bool, error) {
	if data == "" {
		return nil, nil
	}
	unlock, err := lockOfflineQueue(filepath.Dir(sync.statePath))
	if err != nil {
		return nil, err
	}
	defer unlock()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil || !current.samePairing(sync.device) || current.Token == "" {
		return nil, errDeviceStateChanged
	}
	pairing := filepath.Base(completionQueuePath(sync.statePath, current))
	reopened := make(map[string]bool)
	for _, reversal := range reversals {
		path := filepath.Join(data, reversal.book+".terminado")
		receipt := readCompletionReceipt(path)
		if receipt.Pairing != pairing || receipt.CompletionID != reversal.id || receipt.LinkRef == "" || receipt.LinkRef != reversal.linkRef {
			continue
		}
		if err := os.Remove(path); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, errors.New("não foi possível desfazer a conclusão local")
		}
		reopened[reversal.book] = true
	}
	return reopened, nil
}
