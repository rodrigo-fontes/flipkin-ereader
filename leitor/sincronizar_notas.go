package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

type readingNoteSync struct {
	EPUB     bool            `json:"origem_epub,omitempty"`
	Account  string          `json:"conta"`
	BookKey  string          `json:"livro"`
	Position readingProgress `json:"pos_bp"`
	Version  uint64          `json:"versao"`
	Changed  time.Time       `json:"alterada_em"`
}

type queuedNoteState struct {
	RemoteID string `json:"id,omitempty"`
	Version  uint64 `json:"versao"`
}

type noteRecord struct {
	ClockUncertain bool                 `json:"relogio_incerto,omitempty"`
	ID             string               `json:"id"`
	Type           string               `json:"tipo"`
	BookKey        string               `json:"chave_livro"`
	Created        time.Time            `json:"criado_em"`
	Position       *readingProgress     `json:"pos_bp,omitempty"`
	Comment        string               `json:"comentario,omitempty"`
	Text           string               `json:"texto,omitempty"`
	Target         string               `json:"alvo_id,omitempty"`
	TargetType     string               `json:"alvo_tipo,omitempty"`
	Fields         map[string]string    `json:"campos,omitempty"`
	FieldsTime     map[string]time.Time `json:"campos_em,omitempty"`
}

func (record noteRecord) valid(device string) bool {
	owner, _, found := strings.Cut(record.Target, "-")
	targetOK := found && owner == device
	validComment := func(value string) bool {
		return strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= readingNoteLimit
	}
	validPosition := record.Position != nil && *record.Position >= 0 && *record.Position <= fullReadingProgress
	switch record.Type {
	case "nota":
		return validPosition && validComment(record.Comment)
	case "citacao":
		return validPosition && strings.TrimSpace(record.Text) != "" && utf8.RuneCountInString(record.Text) <= highlightMaxChars
	case "nota_editar":
		return targetOK && validComment(record.Fields["comentario"]) && !record.FieldsTime["comentario"].IsZero()
	case "apagado":
		return targetOK && (record.TargetType == "nota" || record.TargetType == "citacao")
	default:
		return false
	}
}

func (r *reader) currentAnnotationSync(at anchor) (*readingNoteSync, error) {
	if r.integrationSync == nil || r.progressCapture == nil {
		return nil, errors.New("Reader sem integração")
	}
	device, err := loadPairedDevice(r.integrationSync.statePath)
	if err != nil || !device.samePairing(r.integrationSync.device) || device.Token == "" || !deviceAccount.MatchString(device.Account) || !deviceSecret.MatchString(device.BookSecret) {
		return nil, errors.New("Reader não pareado")
	}
	key, err := r.currentCaptureKey()
	if err != nil {
		return nil, err
	}
	wireKey, err := integrationBookKey(key, device.BookSecret)
	if err != nil {
		return nil, err
	}
	p, ok := r.book.progressForAnchor(at)
	if !ok {
		return nil, errors.New("posição do trecho indisponível")
	}
	return &readingNoteSync{EPUB: true, Account: device.Account, BookKey: wireKey, Position: p, Version: 1, Changed: time.Now().UTC()}, nil
}

func (r *reader) stageReadingAnnotations() {
	client, data := *r.integrationSync, r.data
	// The annotation is already durable. The next sync also retries staging.
	go func() { _ = client.stageReadingNotes(data) }()
}

// Notes are the durable source. The queue remembers which revision it staged
// in the same atomic write as the event, so a restarted send cannot duplicate it.
func (sync *integrationSync) stageReadingNotes(data string) error {
	if data == "" {
		return nil
	}
	dir := filepath.Join(data, "notas")
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	unlock, err := lockOfflineQueue(filepath.Dir(sync.statePath))
	if err != nil {
		return err
	}
	defer unlock()
	device, err := loadPairedDevice(sync.statePath)
	if err != nil {
		return err
	}
	if !device.samePairing(sync.device) {
		return errDeviceStateChanged
	}
	queue, err := sync.queue.loadDeviceQueue()
	if err != nil {
		return err
	}
	if queue.Notes == nil {
		queue.Notes = make(map[string]queuedNoteState)
	}
	changed := false
	var notice error
	for _, file := range files {
		if file.IsDir() || filepath.Ext(file.Name()) != ".json" || file.Type()&os.ModeSymlink != 0 {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil {
			notice = errors.New("não foi possível ler algumas notas locais")
			continue
		}
		var notes []readingNote
		if err := json.Unmarshal(raw, &notes); err != nil {
			notice = errors.New("não foi possível ler algumas notas locais")
			continue
		}
		for _, note := range notes {
			staged, err := stageReadingNote(&queue, device, note)
			if err != nil {
				notice = err
				continue
			}
			changed = changed || staged
		}
	}
	if changed {
		return errors.Join(notice, storeOfflineQueue(sync.queue.filename, queue))
	}
	return notice
}

func stageReadingNote(queue *offlineQueue, device pairedDevice, note readingNote) (bool, error) {
	dest := note.Sync
	if dest == nil || dest.Account != device.Account || dest.Version == 0 {
		return false, nil
	}
	previous := queue.Notes[note.ID]
	if previous.Version >= dest.Version {
		return false, nil
	}
	if note.Deleted && previous.RemoteID == "" {
		// Nunca houve envio a desfazer. Uma exclusão sozinha não pode
		// criar uma fila sem aparelho nem sequência.
		return false, nil
	}
	if queue.LastSequence == math.MaxUint64 || len(queue.Records) >= offlineQueueCount {
		return false, errors.New("fila offline cheia")
	}
	sequence := queue.LastSequence + 1
	id := fmt.Sprintf("%s-%06d", device.DeviceID, sequence)
	when, uncertain := device.deviceClock.stamp(dest.Changed.Truncate(time.Millisecond), currentBootID())
	record := noteRecord{ID: id, BookKey: dest.BookKey, Created: when, ClockUncertain: uncertain}
	switch {
	case note.Deleted:
		record.Type, record.Target, record.TargetType = "apagado", previous.RemoteID, "nota"
		if note.Citation {
			record.TargetType = "citacao"
		}
	case note.Citation:
		if previous.RemoteID != "" {
			return false, errors.New("citação já enviada")
		}
		record.Type, record.Text, record.Position = "citacao", note.Text, &dest.Position
		previous.RemoteID = id
	case previous.RemoteID != "":
		record.Type, record.Target = "nota_editar", previous.RemoteID
		record.Fields = map[string]string{"comentario": note.Text}
		record.FieldsTime = map[string]time.Time{"comentario": when}
	default:
		record.Type, record.Comment, record.Position = "nota", note.Text, &dest.Position
		previous.RemoteID = id
	}
	if !record.valid(device.DeviceID) {
		return false, errors.New("trecho inválido para a fila")
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return false, err
	}
	if len(raw) > offlineRecordBytes {
		return false, errors.New("trecho excede o limite de envio")
	}
	queue.Device, queue.LastSequence = device.DeviceID, sequence
	queue.Records = append(queue.Records, raw)
	if dest.EPUB {
		queue.markEPUB(sequence)
	}
	previous.Version = dest.Version
	queue.Notes[note.ID] = previous
	return true, nil
}
