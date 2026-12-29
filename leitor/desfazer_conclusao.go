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
	owner := completionReceiptOwner(sync.statePath, current)
	legacy := filepath.Base(pairingCachePath(sync.statePath, current, "conclusoes"))
	reopened := make(map[string]bool)
	for _, reversal := range reversals {
		path := filepath.Join(data, reversal.book+".terminado")
		receipt := readCompletionReceipt(path)
		// A consulta já filtra a conclusão pelo vínculo confirmado vigente.
		// Recibos da fila anterior podem não ter a referência, mas só são
		// removidos com o mesmo ID nessa resposta vinculada à conta.
		if receipt.Pairing != owner && receipt.Pairing != legacy {
			continue
		}
		if receipt.CompletionID != reversal.id || reversal.linkRef == "" ||
			receipt.LinkRef != "" && receipt.LinkRef != reversal.linkRef {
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
