package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const completionBatchLimit = 20

type localCompletionReceipt struct {
	IntentID     string `json:"id"`
	CompletionID string `json:"conclusao_id"`
	Pairing      string `json:"pareamento"`
	LinkRef      string `json:"vinculo_ref,omitempty"`
}

type completionResponse struct {
	ID           string `json:"id"`
	Status       string `json:"situacao"`
	CompletionID string `json:"conclusao_id"`
	State        string `json:"estado"`
}

func newReadingEventID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	value[6] = value[6]&0x0f | 0x40
	value[8] = value[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", value[:4], value[4:6], value[6:8], value[8:10], value[10:]), nil
}

func storeCompletions(path string, entries map[string]pendingCompletion) error {
	return writeAtomic(filepath.Dir(path), path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(entries)
	})
}

func ensureLocalCompletion(path string) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = file.WriteString("1\n")
	return errors.Join(err, file.Sync(), file.Close())
}

func readCompletionReceipt(path string) localCompletionReceipt {
	raw, err := readIntegrationFile(path, 4096)
	var receipt localCompletionReceipt
	if err != nil || json.Unmarshal(raw, &receipt) != nil {
		return localCompletionReceipt{}
	}
	return receipt
}

func (sync *integrationSync) completionBatchSnapshot(path string) (map[string]pendingCompletion, error) {
	unlock, err := lockOfflineQueue(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer unlock()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil || !current.samePairing(sync.device) || current.Token == "" {
		return nil, errDeviceStateChanged
	}
	entries, err := loadPendingCompletions(path)
	if err != nil {
		return nil, err
	}
	modified := false
	for key, entry := range entries {
		if key == "" || strings.ContainsAny(key, "/\\") {
			return nil, errors.New("chave local da conclusão inválida")
		}
		if entry.ID != "" {
			continue
		}
		entry.ID, err = newReadingEventID()
		if err != nil {
			return nil, err
		}
		entries[key], modified = entry, true
	}
	if modified {
		err = storeCompletions(path, entries)
	}
	return entries, err
}

func (sync *integrationSync) sendCompletions(ctx context.Context, data string) error {
	if data == "" {
		return nil
	}
	if err := sync.confirmPairing(); err != nil {
		return err
	}
	path := completionQueuePath(sync.statePath, sync.device)
	entries, err := sync.completionBatchSnapshot(path)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(entries))
	for key := range entries {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if order := entries[a].CompletedAt.Compare(entries[b].CompletedAt); order != 0 {
			return order
		}
		return strings.Compare(a, b)
	})
	for group := range slices.Chunk(keys, completionBatchLimit) {
		records := make([]pendingCompletion, 0, len(group))
		for _, key := range group {
			records = append(records, entries[key])
		}
		request := struct {
			Records []pendingCompletion `json:"registros"`
		}{records}
		var response struct {
			Results []completionResponse `json:"resultados"`
		}
		if err := sync.confirmPairing(); err != nil {
			return err
		}
		err := sync.api.post(ctx, "livros/fim", sync.device.Token, request, &response)
		if errors.Is(err, deviceHTTPError(http.StatusNotFound)) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := validateCompletionResponse(records, response.Results); err != nil {
			return err
		}
		if err := sync.applyCompletionResponse(path, data, group, records, response.Results); err != nil {
			return err
		}
	}
	return nil
}

func validateCompletionResponse(records []pendingCompletion, results []completionResponse) error {
	invalid := errors.New("resposta inválida ao envio de conclusões")
	if len(records) != len(results) {
		return invalid
	}
	for index, result := range results {
		if result.ID != records[index].ID {
			return invalid
		}
		switch result.Status {
		case "retido", "rejeitado":
		case "aplicado", "ja_aplicado":
			if result.CompletionID == "" || len(result.CompletionID) > 128 ||
				result.State != "concluido" && result.State != "desfeito" {
				return invalid
			}
		default:
			return invalid
		}
	}
	return nil
}

// O recibo fica no volume do livro. Não grave a conta em claro nem
// dependa do token renovado ao parear de novo.
func completionReceiptOwner(statePath string, device pairedDevice) string {
	if !deviceAccount.MatchString(device.Account) {
		return filepath.Base(pairingCachePath(statePath, device, "conclusoes"))
	}
	return fmt.Sprintf("conta-%x", sha256.Sum256([]byte("conclusoes\x00"+device.Account)))
}

func (sync *integrationSync) applyCompletionResponse(path, data string, keys []string, records []pendingCompletion, results []completionResponse) error {
	unlock, err := lockOfflineQueue(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer unlock()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil || !current.samePairing(sync.device) {
		return errDeviceStateChanged
	}
	entries, err := loadPendingCompletions(path)
	if err != nil {
		return err
	}
	pairing := completionReceiptOwner(sync.statePath, current)
	modified := false
	var localErr error
	for i, result := range results {
		key, sent := keys[i], records[i]
		if entries[key].ID != sent.ID || result.Status == "retido" {
			continue
		}
		marker := filepath.Join(data, key+".terminado")
		err := applyCompletionReceipt(marker, pairing, sent, result)
		if err != nil {
			localErr = errors.New("não foi possível atualizar a conclusão local")
			continue
		}
		delete(entries, key)
		modified = true
	}
	if modified {
		return errors.Join(localErr, storeCompletions(path, entries))
	}
	return localErr
}

func applyCompletionReceipt(marker, pairing string, sent pendingCompletion, result completionResponse) error {
	if result.Status == "rejeitado" {
		return ensureLocalCompletion(marker)
	}
	// A fila já confirmou a intenção vigente. Uma reconclusão substitui
	// o recibo antigo, mas Desfazer nunca apaga outra intenção.
	if result.State == "desfeito" {
		receipt := readCompletionReceipt(marker)
		if receipt.IntentID != "" && receipt.IntentID != sent.ID {
			return nil
		}
		err := os.Remove(marker)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	value := localCompletionReceipt{
		IntentID: sent.ID, CompletionID: result.CompletionID, Pairing: pairing, LinkRef: sent.LinkRef,
	}
	return writeAtomic(filepath.Dir(marker), marker, func(file *os.File) error {
		return json.NewEncoder(file).Encode(value)
	})
}
