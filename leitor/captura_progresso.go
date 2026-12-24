package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	return r.progressCapture.store(r.captureKey, progress, time.Now())
}

func (capture progressCapture) store(key string, progress readingProgress, created time.Time) error {
	dir := filepath.Dir(capture.filename)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return err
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
			return err
		}
		clock = device.deviceClock
		queue, err = capture.queueForDevice(device)
	}
	if err != nil {
		return err
	}
	if queue.Device != "" && queue.Device != capture.device {
		return fmt.Errorf("a fila offline pertence a outro aparelho")
	}
	if previous, exists := queue.LastCapture[key]; exists && previous == progress {
		return nil
	}
	if queue.LastSequence == math.MaxUint64 {
		return fmt.Errorf("a fila offline esgotou a sequência de registros")
	}
	queue.Device = capture.device
	queue.LastSequence++
	item := newProgressRecord(queue.Device, queue.LastSequence, key, progress, created)
	if capture.statePath != "" {
		item.Created, item.ClockUncertain = clock.stamp(item.Created.Truncate(time.Millisecond), currentBootID())
	}
	record, err := json.Marshal(item)
	if err != nil {
		return err
	}
	queue.Records = append(queue.Records, record)
	if device.Token != "" {
		wireKey, err := integrationBookKey(key, device.BookSecret)
		if err == nil {
			links := loadEditionLinks(capture.statePath, device)
			ref := links.refs[wireKey]
			if ref != "" || !links.books[wireKey] {
				if queue.ProgressLinks == nil {
					queue.ProgressLinks = make(map[uint64]string)
				}
				queue.ProgressLinks[queue.LastSequence] = ref
			}
		}
	}
	if queue.LastCapture == nil {
		queue.LastCapture = make(map[string]readingProgress)
	}
	queue.LastCapture[key] = progress
	return storeOfflineQueue(capture.filename, queue)
}

// loadDeviceQueue só é chamada com o diretório da fila bloqueado.
func (capture progressCapture) loadDeviceQueue() (offlineQueue, error) {
	device, err := loadPairedDevice(capture.statePath)
	if err != nil {
		return offlineQueue{}, err
	}
	return capture.queueForDevice(device)
}

func (capture progressCapture) queueForDevice(device pairedDevice) (offlineQueue, error) {
	if device.DeviceID != capture.device {
		return offlineQueue{}, fmt.Errorf("a fila offline pertence a outro aparelho")
	}
	queue, _, err := readOfflineQueue(capture.filename, "")
	if err != nil {
		return queue, err
	}
	if queue.Account != "" && device.Account != "" && queue.Account != device.Account {
		if len(queue.Records) > 0 {
			return queue, fmt.Errorf("a fila offline pertence a outra conta")
		}
		queue.LastCapture = nil
		queue.ProgressLinks = nil
	}
	if device.Account != "" {
		queue.Account = device.Account
	}
	return queue, nil
}
