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
	filename string
	account  string
	device   string
	secret   string // segredo_chave da conta (hexadecimal), recebido no pareamento
}

func hashEPUB(file io.Reader) (string, error) {
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func captureBookKey(filename, expectedContent, secret string) (string, error) {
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
	fingerprint, err := partialFingerprint(file, stat.Size())
	if err != nil {
		return "", err
	}
	return bookKey(fingerprint, secret)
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
		key, err := captureBookKey(r.bookPath, r.book.key, r.progressCapture.secret)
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
	queue, _, err := loadOfflineQueue(capture.filename, capture.account)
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
	record, err := json.Marshal(newProgressRecord(queue.Device, queue.LastSequence, key, progress, created))
	if err != nil {
		return err
	}
	queue.Records = append(queue.Records, record)
	if queue.LastCapture == nil {
		queue.LastCapture = make(map[string]readingProgress)
	}
	queue.LastCapture[key] = progress
	return storeOfflineQueue(capture.filename, queue)
}
