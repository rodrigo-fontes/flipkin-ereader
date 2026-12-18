package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type pendingCompletion struct {
	BookKey        string    `json:"chave_livro"`
	CompletedAt    time.Time `json:"concluido_em"`
	ClockUncertain bool      `json:"relogio_incerto,omitempty"`
}

func completionQueuePath(statePath string, device pairedDevice) string {
	return pairingCachePath(statePath, device, "conclusoes")
}

func loadPendingCompletions(path string) (map[string]pendingCompletion, error) {
	raw, err := readIntegrationFile(path, offlineQueueBytes)
	if errors.Is(err, os.ErrNotExist) {
		return make(map[string]pendingCompletion), nil
	}
	if err != nil {
		return nil, err
	}
	var completions map[string]pendingCompletion
	if err := json.Unmarshal(raw, &completions); err != nil || completions == nil || len(completions) > offlineQueueCount {
		return nil, errors.New("fila de conclusões inválida")
	}
	return completions, nil
}

func (sync *integrationSync) queueCompletion(book *book, now time.Time) error {
	dir := filepath.Dir(sync.statePath)
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return err
	}
	defer unlock()

	current, err := loadPairedDevice(sync.statePath)
	if err != nil {
		return err
	}
	if !current.samePairing(sync.device) || current.Token == "" {
		return errDeviceStateChanged
	}
	key, err := integrationBookKey(book.partialKey, current.BookSecret)
	if err != nil {
		return err
	}
	path := completionQueuePath(sync.statePath, current)
	completions, err := loadPendingCompletions(path)
	if err != nil {
		return err
	}
	if _, exists := completions[book.key]; exists {
		return nil
	}
	if len(completions) >= offlineQueueCount {
		return fmt.Errorf("fila de conclusões cheia")
	}
	stamp, uncertain := current.deviceClock.stamp(now.UTC().Truncate(time.Millisecond), currentBootID())
	completions[book.key] = pendingCompletion{BookKey: key, CompletedAt: stamp, ClockUncertain: uncertain}
	// Esta fila fica na partição privada. O lote de progresso v1 continua
	// independente até a API aceitar a conclusão explícita.
	return writeAtomic(dir, path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(completions)
	})
}

func (r *reader) bookCompletionSaved() bool {
	if _, err := os.Stat(r.completionPath()); err == nil {
		return true
	}
	client := r.integrationSync
	if client == nil || client.device.Token == "" {
		return false
	}
	current, err := loadPairedDevice(client.statePath)
	if err != nil || !current.samePairing(client.device) {
		return false
	}
	completions, err := loadPendingCompletions(completionQueuePath(client.statePath, current))
	if err != nil {
		return false
	}
	_, exists := completions[r.book.key]
	if exists {
		_ = r.writeLocalCompletion()
	}
	return exists
}

func (r *reader) saveBookCompletion(now time.Time) error {
	if !r.sessionBookLinked() {
		return r.writeLocalCompletion()
	}
	if err := r.integrationSync.queueCompletion(r.book, now); err != nil {
		return err
	}
	// A partição privada já contém a conclusão. O marcador no volume
	// de livros mantém a conclusão disponível mesmo após desparear.
	_ = r.writeLocalCompletion()
	return nil
}

func (r *reader) writeLocalCompletion() error {
	return writeAtomic(r.data, r.completionPath(), func(file *os.File) error {
		_, err := file.WriteString("1\n")
		return err
	})
}
