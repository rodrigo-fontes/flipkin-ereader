package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	offlineQueueFormat = "flipkin-wing-fila-1"
	offlineQueueBytes  = 4 * 1024 * 1024
	offlineQueueCount  = 5000
	offlineRecordBytes = 4096
	batchBytes         = 256 * 1024
	batchCount         = 100
)

type offlineQueue struct {
	Format       string                     `json:"formato"`
	Account      string                     `json:"conta_ref"`
	Device       string                     `json:"aparelho_id"`
	LastSequence uint64                     `json:"seq_max"`
	Records      []json.RawMessage          `json:"registros"`
	LastCapture  map[string]readingProgress `json:"ultima_captura,omitempty"`
	Notes        map[string]queuedNoteState `json:"notas_enfileiradas,omitempty"`
	// A origem é local e por sequência. Nunca inferir a origem de um registro
	// antigo a partir de uma captura nova com a mesma chave parcial.
	EPUB map[uint64]bool `json:"origem_epub,omitempty"`
}

func (queue *offlineQueue) markEPUB(sequence uint64) {
	if queue.EPUB == nil {
		queue.EPUB = make(map[uint64]bool)
	}
	queue.EPUB[sequence] = true
}

type offlineItem struct {
	device, sequenceText string
	bookKey              string
	sequence             uint64
	raw                  json.RawMessage
}

func runOfflineQueue(output io.Writer, filename, account, add, sent, response string) error {
	if filename == "" || strings.TrimSpace(account) == "" {
		return fmt.Errorf("use -fila-offline e -conta-fila juntos")
	}
	if add != "" && (sent != "" || response != "") {
		return fmt.Errorf("adicione um lote ou aplique uma resposta por chamada")
	}
	if (sent == "") != (response == "") {
		return fmt.Errorf("use -conferir-lote e -resposta-lote juntos")
	}
	if add != "" {
		request, err := readBatch(add)
		if err != nil {
			return err
		}
		if err := updateOfflineQueue(filename, account, request, nil); err != nil {
			return err
		}
	}
	if sent != "" {
		request, err := readBatch(sent)
		if err != nil {
			return err
		}
		review, err := reviewBatch(request, response)
		if err != nil {
			return err
		}
		if err := updateOfflineQueue(filename, account, request, &review); err != nil {
			return err
		}
	}
	return writeOfflineBatch(output, filename, account)
}

func offlineItems(records []json.RawMessage) ([]offlineItem, error) {
	items := make([]offlineItem, 0, len(records))
	var previous uint64
	for _, raw := range records {
		var record struct {
			ID       string           `json:"id"`
			Type     string           `json:"tipo"`
			BookKey  string           `json:"chave_livro"`
			Created  time.Time        `json:"criado_em"`
			Progress *readingProgress `json:"pos_bp"`
		}
		if err := json.Unmarshal(raw, &record); err != nil {
			return nil, err
		}
		if record.BookKey == "" || record.Created.IsZero() {
			return nil, fmt.Errorf("registro offline inválido")
		}
		device, seqText, _ := strings.Cut(record.ID, "-")
		if record.Type == "progresso" {
			if record.Progress == nil || *record.Progress < 0 || *record.Progress > fullReadingProgress {
				return nil, fmt.Errorf("registro de progresso inválido")
			}
		} else {
			var note noteRecord
			if err := json.Unmarshal(raw, &note); err != nil || !note.valid(device) {
				return nil, fmt.Errorf("registro de nota inválido")
			}
		}
		sequence, err := strconv.ParseUint(seqText, 10, 64)
		if device == "" || err != nil || sequence <= previous || len(items) > 0 && device != items[0].device {
			return nil, fmt.Errorf("os registros precisam pertencer ao mesmo aparelho e estar em ordem de sequência")
		}
		normalized, err := json.Marshal(raw)
		if err != nil {
			return nil, err
		}
		if len(normalized) > offlineRecordBytes {
			return nil, fmt.Errorf("registro da fila offline excede %d bytes", offlineRecordBytes)
		}
		items = append(items, offlineItem{device: device, sequenceText: seqText, sequence: sequence, bookKey: record.BookKey, raw: normalized})
		previous = sequence
	}
	return items, nil
}

func loadOfflineQueue(filename, account string) (offlineQueue, []offlineItem, error) {
	queue, items, err := readOfflineQueue(filename, account)
	if err == nil && queue.Account != account {
		return queue, nil, fmt.Errorf("a fila offline pertence a outra conta")
	}
	return queue, items, err
}

func readOfflineQueue(filename, account string) (offlineQueue, []offlineItem, error) {
	queue := offlineQueue{Format: offlineQueueFormat, Account: account, Records: []json.RawMessage{}}
	file, err := os.Open(filename)
	if errors.Is(err, os.ErrNotExist) {
		return queue, nil, nil
	}
	if err != nil {
		return queue, nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, offlineQueueBytes+1))
	if err != nil {
		return queue, nil, err
	}
	// Um arquivo existente precisa declarar seu próprio formato e conta.
	queue = offlineQueue{}
	if len(data) > offlineQueueBytes || json.Unmarshal(data, &queue) != nil ||
		queue.Format != offlineQueueFormat || queue.Records == nil || len(queue.Records) > offlineQueueCount {
		return queue, nil, fmt.Errorf("arquivo da fila offline inválido")
	}
	items, err := offlineItems(queue.Records)
	if err != nil {
		return queue, nil, err
	}
	if queue.Device == "" || queue.LastSequence == 0 ||
		len(items) > 0 && (items[0].device != queue.Device || items[len(items)-1].sequence > queue.LastSequence) {
		return queue, nil, fmt.Errorf("identidade ou sequência da fila offline inválida")
	}
	return queue, items, nil
}

func writeOfflineBatch(output io.Writer, filename, account string) error {
	batch, err := nextOfflineBatch(filename, account)
	if err != nil {
		return err
	}
	return json.NewEncoder(output).Encode(batch)
}

func nextOfflineBatch(filename, account string) (batchPayload, error) {
	_, items, err := loadOfflineQueue(filename, account)
	if err != nil {
		return batchPayload{}, err
	}
	return offlineBatch(items)
}

func offlineBatch(items []offlineItem) (batchPayload, error) {
	batch := batchPayload{Records: make([]json.RawMessage, 0, min(len(items), batchCount))}
	size := len("{\"registros\":[]}") + 1
	if len(items) != 0 {
		batch.ID = items[0].device + "-b-" + items[0].sequenceText
		encodedID, err := json.Marshal(batch.ID)
		if err != nil {
			return batchPayload{}, err
		}
		size += len("\"lote_id\":,") + len(encodedID)
	}
	for _, item := range items {
		recordSize := len(item.raw)
		if len(batch.Records) != 0 {
			recordSize++
		}
		if len(batch.Records) == batchCount || size+recordSize > batchBytes {
			break
		}
		batch.Records = append(batch.Records, item.raw)
		size += recordSize
	}
	return batch, nil
}

func updateOfflineQueue(filename, account string, request batchPayload, review *batchReview) error {
	items, err := offlineItems(request.Records)
	if err != nil {
		return err
	}
	device := items[0].device
	if request.ID != device+"-b-"+items[0].sequenceText {
		return fmt.Errorf("o lote_id não corresponde ao primeiro registro")
	}
	dir := filepath.Dir(filename)
	if review == nil {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return err
	}
	defer unlock()
	queue, pending, err := loadOfflineQueue(filename, account)
	if err != nil {
		return err
	}
	if queue.Device != device && (queue.Device != "" || review != nil) {
		return fmt.Errorf("o lote pertence a outro aparelho")
	}
	queue.Device = device
	bySequence := make(map[uint64]json.RawMessage, len(pending))
	for _, item := range pending {
		bySequence[item.sequence] = item.raw
	}
	changed := false
	var retired map[uint64]bool
	if review != nil {
		retired = make(map[uint64]bool)
	}
	for i, item := range items {
		existing, found := bySequence[item.sequence]
		if found && !bytes.Equal(existing, item.raw) {
			return fmt.Errorf("o conteúdo do registro %d diverge da fila offline", item.sequence)
		}
		if review != nil {
			if item.sequence > queue.LastSequence {
				return fmt.Errorf("a resposta se refere a um registro que ainda não entrou na fila")
			}
			if found && review.Records[i].Action != "manter_na_fila" {
				retired[item.sequence] = true
				changed = true
			}
		} else if !found {
			if item.sequence <= queue.LastSequence {
				return fmt.Errorf("a sequência %d já foi usada pela fila offline", item.sequence)
			}
			queue.LastSequence = item.sequence
			queue.Records = append(queue.Records, item.raw)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if len(retired) != 0 {
		receipts := make(map[string]string, len(retired))
		for i, item := range items {
			if retired[item.sequence] {
				receipts[review.Records[i].ID] = review.Records[i].Action
			}
		}
		for id, note := range queue.Notes {
			if eventID := note.currentEventID(); eventID != "" {
				if receipt, found := receipts[eventID]; found {
					note.EventID, note.Receipt = eventID, receipt
					queue.Notes[id] = note
				}
			}
		}
		queue.Records = queue.Records[:0]
		for _, item := range pending {
			if !retired[item.sequence] {
				queue.Records = append(queue.Records, item.raw)
			} else {
				delete(queue.EPUB, item.sequence)
			}
		}
	}
	return storeOfflineQueue(filename, queue)
}

func storeOfflineQueue(filename string, queue offlineQueue) error {
	data, err := json.Marshal(queue)
	if err != nil {
		return err
	}
	if len(queue.Records) > offlineQueueCount || len(data)+1 > offlineQueueBytes {
		return fmt.Errorf("fila offline cheia")
	}
	return writeAtomic(filepath.Dir(filename), filename, func(file *os.File) error {
		_, err := file.Write(append(data, '\n'))
		return err
	})
}
