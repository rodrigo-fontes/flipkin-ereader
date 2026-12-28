package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"time"
)

type progressCapture struct {
	filename  string
	account   string
	device    string
	statePath string
}

func hashEPUB(file io.Reader) (string, error) {
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func persistedCaptureKey(filename, expectedContent string, partial bool) (string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return "", err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return "", err
	}
	archive, err := zip.NewReader(file, stat.Size())
	if err != nil {
		return "", err
	}
	volume, err := readBook(archive)
	if err != nil {
		return "", err
	}
	if volume.key != expectedContent {
		return "", fmt.Errorf("o conteúdo do EPUB mudou durante a leitura")
	}
	if partial {
		return legacyBookKey(file, stat.Size())
	}
	hash, err := hashEPUB(file)
	if err != nil {
		return "", err
	}
	return "sha256:" + hash, nil
}

func (r *reader) currentCaptureKey() (string, error) {
	if r.progressCapture.statePath != "" && r.book.source != nil {
		file, err := os.Open(r.bookPath)
		if err != nil {
			return "", err
		}
		stat, err := file.Stat()
		if err == nil && sameEPUBFile(r.book.source, stat) {
			if r.book.partialKey != "" {
				file.Close()
				return r.book.partialKey, nil
			}
			key, err := legacyBookKey(file, stat.Size())
			file.Close()
			return key, err
		}
		file.Close()
	}
	return persistedCaptureKey(r.bookPath, r.book.key, r.progressCapture.statePath != "")
}

func (r *reader) captureReading() {
	if r.progressCapture == nil || !r.reading {
		return
	}
	r.flushReading()
	if r.readingPending || r.saved < 0 {
		return
	}
	if err := r.captureSavedProgress(); err != nil {
		log.Printf("capturar progresso: %v", err)
	}
}

func (r *reader) captureSavedProgress() error {
	position, err := loadAnchor(r.position)
	if err != nil {
		return err
	}
	progress, valid := r.book.progressForAnchor(position)
	if !valid {
		return fmt.Errorf("a posição salva não corresponde ao texto do EPUB")
	}
	if r.captureKey == "" {
		key, err := r.currentCaptureKey()
		if err != nil {
			return err
		}
		r.captureKey = key
	}
	usage, err := r.progressCapture.storeProgress(r.captureKey, progress, time.Now())
	if err == nil || usage == queueFull {
		r.showQueueUsage(usage)
	}
	return err
}

func (r *reader) showQueueUsage(usage queueUsage) {
	near := r.pairingText("Fila quase cheia. Sincronize.", "Queue almost full. Sync now.", "Cola casi llena. Sincroniza.")
	full := r.pairingText("Fila cheia. Sincronize.", "Queue full. Sync now.", "Cola llena. Sincroniza.")
	var message string
	switch usage {
	case queueNear:
		message = near
	case queueFull:
		message = full
	}
	for _, dest := range []*string{&r.notice, &r.readingWarning} {
		if *dest == "" || *dest == near || *dest == full {
			*dest = message
		}
	}
}

func (capture *progressCapture) store(key string, progress readingProgress, created time.Time) error {
	_, err := capture.storeProgress(key, progress, created)
	return err
}

func (capture *progressCapture) storeProgress(key string, progress readingProgress, created time.Time) (queueUsage, error) {
	return capture.recordPosition(key, progress, created, "")
}

// Com uma referência explícita só interessa a primeira posição daquele vínculo.
// Revalidar sob a trava evita registrar uma consulta atrasada em outra edição.
func (capture *progressCapture) recordPosition(key string, progress readingProgress, created time.Time, baseRef string) (queueUsage, error) {
	dir := filepath.Dir(capture.filename)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return queueNormal, err
	}
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return queueNormal, err
	}
	defer unlock()
	var queue offlineQueue
	var clock deviceClock
	var device pairedDevice
	if capture.statePath == "" {
		queue, _, err = loadOfflineQueue(capture.filename, capture.account)
	} else {
		device, err = loadPairedDevice(capture.statePath)
		if err != nil {
			return queueNormal, err
		}
		clock = device.deviceClock
		queue, err = capture.queueForDevice(device)
		if err == nil && device.Account == "" {
			if _, owned, slotErr := slotOwnedBy(dir, device.DeviceID); slotErr != nil {
				return queueNormal, slotErr
			} else if owned {
				return queueNormal, fmt.Errorf("a vaga offline pertence a outra conta")
			}
		}
	}
	if err != nil {
		return queueNormal, err
	}
	if queue.Device != "" && queue.Device != capture.device {
		return queueNormal, fmt.Errorf("a fila offline pertence a outro aparelho")
	}
	var links editionLinks
	var wireKey string
	if device.Token != "" {
		wireKey, _ = integrationBookKey(key, device.BookSecret)
		links = loadEditionLinks(capture.statePath, device)
	}
	ref := links.refs[wireKey]
	if baseRef != "" {
		if ref != baseRef || !links.books[wireKey] {
			return queueNormal, errDeviceStateChanged
		}
		if _, paused := links.outside[wireKey]; paused || queue.CaptureRefs[key] == ref {
			return queueNormal, nil
		}
	}
	stamp, uncertain := created.UTC(), false
	if capture.statePath != "" {
		stamp, uncertain = clock.stamp(stamp.Truncate(time.Millisecond), currentBootID())
	}
	pos := localPosition{Key: key, Progress: progress, Created: stamp, Uncertain: uncertain}
	if uncertain {
		pos.Boot = captureBoot()
	}
	if previous, paused := links.outside[wireKey]; paused {
		// A posição local já está salva. Guarde só a última amostra, sem
		// reservar ID nem consumir espaço da fila de envio.
		if previous == nil || previous.Progress != progress {
			links.outside[wireKey] = &pos
			if err := links.save(); err != nil {
				return queueNormal, err
			}
		}
		return queueNormal, nil
	}
	if previous, exists := queue.LastCapture[key]; exists && previous == progress && baseRef == "" {
		info, err := os.Stat(capture.filename)
		if err != nil {
			return queueNormal, err
		}
		return offlineUsage(len(queue.Records), int(info.Size())), nil
	}
	if err := queue.addPosition(capture.device, wireKey, links, pos); err != nil {
		return queueNormal, err
	}
	return writeOfflineQueue(capture.filename, queue)
}

type localPosition struct {
	Boot      *progressBoot   `json:"boot,omitempty"`
	Key       string          `json:"chave"`
	Progress  readingProgress `json:"pos_bp"`
	Created   time.Time       `json:"criado_em"`
	Uncertain bool            `json:"relogio_incerto,omitempty"`
}

func (queue *offlineQueue) addPosition(device, wireKey string, links editionLinks, pos localPosition) error {
	if queue.LastSequence == math.MaxUint64 {
		return fmt.Errorf("a fila offline esgotou a sequência de registros")
	}
	item := newProgressRecord(device, queue.LastSequence+1, pos.Key, pos.Progress, pos.Created)
	item.ClockUncertain = pos.Uncertain
	record, err := json.Marshal(item)
	if err != nil {
		return err
	}
	if pos.Boot != nil && pos.Uncertain {
		if queue.ProgressBoots == nil {
			queue.ProgressBoots = make(map[string]progressBoot)
		}
		queue.ProgressBoots[item.ID] = *pos.Boot
	}
	queue.Device = device
	queue.LastSequence++
	queue.Records = append(queue.Records, record)
	if wireKey != "" {
		ref := links.refs[wireKey]
		if ref != "" || !links.books[wireKey] {
			if queue.ProgressLinks == nil {
				queue.ProgressLinks = make(map[uint64]string)
			}
			queue.ProgressLinks[queue.LastSequence] = ref
		}
	}
	if queue.LastCapture == nil {
		queue.LastCapture = make(map[string]readingProgress)
	}
	if ref := links.refs[wireKey]; ref != "" && links.books[wireKey] {
		if queue.CaptureRefs == nil {
			queue.CaptureRefs = make(map[string]string)
		}
		queue.CaptureRefs[pos.Key] = ref
	} else {
		delete(queue.CaptureRefs, pos.Key)
	}
	delete(queue.Rejected, pos.Key)
	queue.LastCapture[pos.Key] = pos.Progress
	return nil
}

// loadDeviceQueue só é chamada com o diretório da fila bloqueado.
func (capture *progressCapture) loadDeviceQueue() (offlineQueue, error) {
	device, err := loadPairedDevice(capture.statePath)
	if err != nil {
		return offlineQueue{}, err
	}
	return capture.queueForDevice(device)
}

func (capture *progressCapture) queueForDevice(device pairedDevice) (offlineQueue, error) {
	if device.DeviceID != capture.device {
		return offlineQueue{}, fmt.Errorf("a fila offline pertence a outro aparelho")
	}
	dir := filepath.Dir(capture.filename)
	if err := adoptProgressQueue(dir, device.Account, device.DeviceID); err != nil {
		return offlineQueue{}, err
	}
	pending := adoptionPending(dir, device.Account, device.DeviceID)
	capture.filename = progressQueuePath(dir, device.Account, device.DeviceID)
	capture.account = device.Account
	if device.Account == "" {
		if _, owned, err := slotOwnedBy(dir, device.DeviceID); err != nil {
			return offlineQueue{}, err
		} else if owned {
			return offlineQueue{Format: offlineQueueFormat, Records: []json.RawMessage{}}, nil
		}
	}
	queue, _, err := loadOfflineQueue(capture.filename, device.Account)
	if err != nil {
		return queue, err
	}
	if pending {
		return queue, nil
	}
	queues, counter, err := sequenceState(dir, device.DeviceID)
	if err != nil {
		return queue, err
	}
	if sequence := max(queues, counter.Last); sequence > queue.LastSequence {
		queue.LastSequence = sequence
	}
	return queue, nil
}

func (r *reader) captureBookBase(volume *book, ref string) {
	client := r.integrationSync
	if client.queue.filename == "" {
		return
	}
	var usage queueUsage
	var err error
	// A última virada pode ainda aguardar a gravação assíncrona da página.
	if r.reading && volume == r.book {
		if pos, ok := volume.progressForAnchor(r.activeAnchor()); ok {
			usage, err = client.queue.recordPosition(volume.partialKey, pos, time.Now(), ref)
		} else {
			return
		}
	} else {
		usage, err = client.queue.captureLinkBase(volume, r.data, ref)
	}
	if err != nil {
		log.Printf("capturar base do vínculo: %v", err)
	}
	if usage != queueNormal {
		r.showQueueUsage(usage)
	}
}

var (
	errInvalidBasePosition = errors.New("posição local indisponível ou inválida")
	errMissingCaptureBase  = errors.New("falta a base do vínculo atual")
)

// A base é sempre a posição do arquivo local, antes de aplicar avanços da
// conta. Um livro que ainda não foi aberto começa em zero.
func (capture *progressCapture) captureLinkBase(volume *book, data, ref string) (queueUsage, error) {
	if ref == "" || volume.partialKey == "" {
		return queueNormal, nil
	}
	saved, err := loadAnchor(filepath.Join(data, volume.key+".json"))
	var progress readingProgress
	if err == nil {
		var valid bool
		progress, valid = volume.progressForAnchor(saved)
		if !valid {
			return queueNormal, errInvalidBasePosition
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return queueNormal, errInvalidBasePosition
	}
	return capture.recordPosition(volume.partialKey, progress, time.Now(), ref)
}

// A adoção não é leitura. Mude apenas a comparação local, sem reservar um
// novo ID nem substituir a base que ainda aguarda envio.
func (capture *progressCapture) adoptPosition(key, ref string, progress readingProgress, save func() error) error {
	unlock, err := lockOfflineQueue(filepath.Dir(capture.filename))
	if err != nil {
		return err
	}
	defer unlock()
	device, err := loadPairedDevice(capture.statePath)
	if err != nil {
		return err
	}
	q, err := capture.queueForDevice(device)
	if err != nil {
		return err
	}
	wire, err := integrationBookKey(key, device.BookSecret)
	if err != nil {
		return err
	}
	links := loadEditionLinks(capture.statePath, device)
	if ref == "" || links.refs[wire] != ref || !links.books[wire] {
		return errDeviceStateChanged
	}
	previous, ok := q.LastCapture[key]
	if !ok || q.CaptureRefs[key] != ref {
		return errMissingCaptureBase
	}
	q.LastCapture[key] = progress
	if err := storeOfflineQueue(capture.filename, q); err != nil {
		return err
	}
	if err := save(); err != nil {
		q.LastCapture[key] = previous
		return errors.Join(err, storeOfflineQueue(capture.filename, q))
	}
	return nil
}
