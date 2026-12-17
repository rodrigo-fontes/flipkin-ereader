package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type integrationSync struct {
	api        *deviceAPI
	device     pairedDevice
	statePath  string
	queue      progressCapture
	quotaUntil time.Time
}

func newIntegrationSync(api *deviceAPI, statePath string) (*integrationSync, error) {
	dir := filepath.Dir(statePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return nil, err
	}
	defer unlock()
	device, err := ensurePairedDevice(statePath)
	if err != nil {
		return nil, err
	}
	filename := filepath.Join(dir, "fila-"+device.DeviceID+".json")
	if deviceAccount.MatchString(device.Account) {
		if _, err := os.Stat(filename); errors.Is(err, os.ErrNotExist) {
			legacy := filepath.Join(dir, "fila-"+device.Account+"-"+device.DeviceID+".json")
			if err := os.Rename(legacy, filename); err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, err
			}
		} else if err != nil {
			return nil, err
		}
	}
	return &integrationSync{api: api, device: device, statePath: statePath, queue: progressCapture{
		filename: filename, device: device.DeviceID, statePath: statePath,
	}}, nil
}

func (sync *integrationSync) bindQueue() error {
	unlock, err := lockOfflineQueue(filepath.Dir(sync.statePath))
	if err != nil {
		return err
	}
	defer unlock()
	device, err := loadPairedDevice(sync.statePath)
	if err != nil {
		return err
	}
	if device != sync.device {
		return errDeviceToken
	}
	queue, err := sync.queue.loadDeviceQueue()
	if err != nil || queue.Device == "" {
		return err
	}
	return storeOfflineQueue(sync.queue.filename, queue)
}

func (sync *integrationSync) send(ctx context.Context, shelf *shelf) (result syncResult, err error) {
	defer func() {
		if errors.Is(err, errDeviceToken) {
			err = errors.Join(err, sync.clearRevokedDevice())
		}
	}()
	status, err := sync.prepareSend(ctx)
	if err != nil {
		return result, err
	}
	var linksErr error
	if shelf.dir != "" {
		if err := shelf.refresh(); err != nil {
			linksErr = errors.New("não foi possível atualizar a Biblioteca antes de sincronizar")
		}
	}
	result, err = sync.sendProgress(ctx, shelf, status.Quota.Warning == "cota_proxima")
	if linksErr == nil && !errors.Is(err, errDeviceToken) {
		linksErr = sync.sendLinks(ctx, shelf, status.ServerTime)
	}
	if !errors.Is(err, errDeviceToken) && !errors.Is(linksErr, errDeviceToken) {
		if petErr := sync.refreshPet(ctx); errors.Is(petErr, errDeviceToken) {
			return result, errors.Join(err, linksErr, petErr)
		} else if petErr != nil {
			// A arte é opcional e não altera o resultado do envio de leitura.
			log.Printf("atualizar tela de descanso: %v", petErr)
		}
	}
	return result, errors.Join(err, linksErr)
}

type syncDeviceStatus struct {
	DeviceID   string      `json:"aparelho_id"`
	ServerTime time.Time   `json:"hora_servidor"`
	Quota      deviceQuota `json:"cota"`
}

func (sync *integrationSync) prepareSend(ctx context.Context) (syncDeviceStatus, error) {
	var status syncDeviceStatus
	current, err := loadPairedDevice(sync.statePath)
	if err != nil {
		return status, err
	}
	if current.DeviceID != sync.queue.device || current.Token == "" ||
		!deviceAccount.MatchString(current.Account) || !deviceSecret.MatchString(current.BookSecret) {
		return status, errors.New("pareie o aparelho antes de sincronizar")
	}
	if current.Account != sync.device.Account {
		sync.quotaUntil = time.Time{}
	}
	sync.device = current
	if err := sync.api.post(ctx, "aparelho/verificar", current.Token, struct{}{}, &status); err != nil {
		return status, err
	}
	if status.DeviceID != current.DeviceID {
		return status, errors.New("a API informou outro aparelho")
	}
	return status, sync.bindQueue()
}

func (sync *integrationSync) pendingAutoProgress() bool {
	unlock, err := lockOfflineQueue(filepath.Dir(sync.statePath))
	if err != nil {
		return false
	}
	defer unlock()
	device, err := loadPairedDevice(sync.statePath)
	if err != nil || device.DeviceID != sync.queue.device || device.Token == "" ||
		!deviceAccount.MatchString(device.Account) || !deviceSecret.MatchString(device.BookSecret) {
		return false
	}
	queue, err := sync.queue.loadDeviceQueue()
	return err == nil && len(queue.Records) != 0
}

func (sync *integrationSync) sendAutomatic(ctx context.Context, shelf *shelf) (err error) {
	defer func() {
		if errors.Is(err, errDeviceToken) {
			err = errors.Join(err, sync.clearRevokedDevice())
		}
	}()
	if !sync.pendingAutoProgress() {
		return nil
	}
	status, err := sync.prepareSend(ctx)
	if err != nil {
		return err
	}
	if err := shelf.refresh(); err != nil {
		return err
	}
	_, err = sync.sendProgress(ctx, shelf, status.Quota.Warning == "cota_proxima")
	return err
}

func (sync *integrationSync) sendProgress(ctx context.Context, shelf *shelf, quotaNear bool) (result syncResult, err error) {
	result.quotaNear = quotaNear
	batch, err := nextOfflineBatch(sync.queue.filename, sync.device.Account)
	if err != nil || len(batch.Records) == 0 {
		return result, err
	}
	if delay := time.Until(sync.quotaUntil); delay > 0 {
		return result, &deviceQuotaError{Delay: delay}
	}
	wire := batchPayload{ID: batch.ID, Records: make([]json.RawMessage, 0, len(batch.Records))}
	needed := make(map[string]bool)
	for _, raw := range batch.Records {
		var record progressRecord
		if err := json.Unmarshal(raw, &record); err != nil {
			return result, err
		}
		// Fila anterior à decisão já podia ter k1 calculada. A fila só é
		// adotada pela conta original, então a chave do reenvio permanece.
		if !strings.HasPrefix(record.BookKey, "k1:") {
			key, err := integrationBookKey(record.BookKey, sync.device.BookSecret)
			if err != nil {
				return result, err
			}
			record.BookKey = key
		}
		encoded, err := json.Marshal(record)
		if err != nil {
			return result, err
		}
		wire.Records = append(wire.Records, encoded)
		needed[record.BookKey] = true
	}
	if err := sync.ensureBookCards(ctx, shelf, needed); err != nil {
		return result, err
	}

	var response struct {
		Results    []recordReview `json:"resultados"`
		Quota      deviceQuota    `json:"cota"`
		ServerTime time.Time      `json:"hora_servidor"`
	}
	if err := sync.api.post(ctx, "lote", sync.device.Token, wire, &response); err != nil {
		var quota *deviceQuotaError
		if errors.As(err, &quota) && quota.Delay > 0 {
			sync.quotaUntil = time.Now().Add(quota.Delay)
		}
		return result, err
	}
	if response.Results == nil {
		return result, errors.New("resposta da API sem resultados do lote")
	}
	review, err := reviewBatchResults(batch, true, response.Results)
	if err != nil {
		return result, err
	}
	if err := updateOfflineQueue(sync.queue.filename, sync.device.Account, batch, &review); err != nil {
		return result, err
	}
	result.quotaNear = result.quotaNear || response.Quota.Warning == "cota_proxima"
	quotaFull := false
	for _, item := range review.Records {
		switch item.Action {
		case "confirmar":
			result.confirmed++
		case "descartar_rejeitado":
			result.rejected++
		default:
			result.pending++
			result.waitingForCard = result.waitingForCard || item.Reason == "livro_sem_ficha"
			quotaFull = quotaFull || item.Status == "retido" && (item.Reason == "cota_cheia" || item.Reason == "cota_diaria")
		}
	}
	if quotaFull {
		delay := quotaDelay(0, response.Quota, response.ServerTime)
		if delay > 0 {
			sync.quotaUntil = time.Now().Add(delay)
		}
		return result, &deviceQuotaError{Delay: delay}
	}
	return result, nil
}

func (sync *integrationSync) clearRevokedDevice() error {
	unlock, err := lockOfflineQueue(filepath.Dir(sync.statePath))
	if err != nil {
		return err
	}
	defer unlock()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil || current != sync.device {
		return err
	}
	sync.device = pairedDevice{DeviceID: current.DeviceID, Name: current.Name}
	sync.quotaUntil = time.Time{}
	return errors.Join(removePetCache(petCachePath(sync.statePath, current)), storePairedDevice(sync.statePath, sync.device))
}

func (sync *integrationSync) ensureBookCards(ctx context.Context, shelf *shelf, needed map[string]bool) error {
	for _, entry := range shelf.books {
		if len(needed) == 0 {
			break
		}
		key, metadata, err := sync.bookMetadata(entry, needed)
		if err != nil || key == "" {
			continue
		}
		title := epubTitle(metadata)
		if title == "" {
			continue
		}
		body := map[string]string{"chave_livro": key, "titulo": title, "formato": "epub"}
		if author := epubAuthor(metadata); author != "" {
			body["autor"] = author
		}
		if isbn := epubISBN(metadata); isbn != "" {
			body["isbn"] = isbn
		}
		var result struct {
			ID      string `json:"ficha_id"`
			OnShelf bool   `json:"na_estante"`
		}
		if err := sync.api.post(ctx, "livros/ficha", sync.device.Token, body, &result); err != nil {
			return err
		}
		if result.ID == "" || !result.OnShelf {
			return errors.New("a API não confirmou a ficha na estante")
		}
		delete(needed, key)
	}
	return nil
}

func (sync *integrationSync) bookMetadata(entry shelfBook, needed map[string]bool) (string, packageXML, error) {
	file, err := os.Open(entry.path)
	if err != nil {
		return "", packageXML{}, err
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return "", packageXML{}, err
	}
	partial, err := legacyBookKey(file, stat.Size())
	if err != nil {
		return "", packageXML{}, err
	}
	key, err := integrationBookKey(partial, sync.device.BookSecret)
	if err != nil || needed != nil && !needed[key] {
		return "", packageXML{}, err
	}
	archive, err := zip.NewReader(file, stat.Size())
	if err != nil {
		return "", packageXML{}, err
	}
	_, _, metadata, err := epubPackage(archive)
	return key, metadata, err
}
