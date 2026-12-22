package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

type integrationSync struct {
	api           *deviceAPI
	device        pairedDevice
	statePath     string
	queue         progressCapture
	quotaUntil    time.Time
	workGate      chan struct{}
	bookCache     map[string]cachedSyncBook
	links         editionLinks
	poseRetry     *poseRetryState
	preparedPet   *preparedRestPet
	readingTotals *readingTotals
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
	if api != nil {
		local := *api
		local.clockStatePath = statePath
		api = &local
	}
	return &integrationSync{api: api, device: device, links: loadEditionLinks(statePath, device), poseRetry: &poseRetryState{}, statePath: statePath, workGate: make(chan struct{}, 1), bookCache: make(map[string]cachedSyncBook), queue: progressCapture{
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
	if !device.samePairing(sync.device) {
		return errDeviceStateChanged
	}
	queue, err := sync.queue.loadDeviceQueue()
	if err != nil || queue.Device == "" {
		return err
	}
	return storeOfflineQueue(sync.queue.filename, queue)
}

func (sync *integrationSync) acquireSend(ctx context.Context) (func(), error) {
	if sync.workGate == nil {
		return func() {}, ctx.Err()
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case sync.workGate <- struct{}{}:
		return func() { <-sync.workGate }, nil
	}
}

func (sync *integrationSync) send(ctx context.Context, shelf *shelf) (syncResult, error) {
	release, err := sync.acquireSend(ctx)
	if err != nil {
		return syncResult{}, err
	}
	defer release()
	return sync.sendLocked(ctx, shelf, nil)
}

func (sync *integrationSync) sendLocked(ctx context.Context, shelf *shelf, report syncReporter) (result syncResult, err error) {
	defer func() {
		if errors.Is(err, errDeviceToken) {
			err = errors.Join(err, sync.clearPairing(true))
		}
	}()
	status, err := sync.prepareSend(ctx)
	if err != nil {
		return result, err
	}
	report.stage(syncSending)
	var linksErr error
	if shelf.dir != "" {
		if err := shelf.refresh(); err != nil {
			linksErr = errors.New("não foi possível atualizar a Biblioteca antes de sincronizar")
		}
	}
	noteErr := sync.stageReadingNotes(shelf.data)
	if errors.Is(noteErr, errDeviceStateChanged) {
		return result, noteErr
	}
	progressShelf := shelf
	if linksErr != nil {
		// Uma fotografia desatualizada não comprova a origem dos registros antigos.
		empty := *shelf
		empty.books = nil
		progressShelf = &empty
	}
	result, err = sync.sendProgress(ctx, progressShelf, status.Quota.Warning == "cota_proxima")
	if errors.Is(err, errUpdateReader) {
		return result, err
	}
	if linksErr == nil && !errors.Is(err, errDeviceToken) {
		linksErr = sync.sendLinks(ctx, shelf, status.ServerTime)
	}
	if errors.Is(linksErr, errUpdateReader) {
		return result, errors.Join(err, linksErr)
	}
	result.serverTime = status.ServerTime
	if !errors.Is(err, errDeviceToken) && !errors.Is(linksErr, errDeviceToken) {
		completionErr := sync.sendCompletions(ctx, shelf.data)
		if errors.Is(completionErr, errDeviceToken) || errors.Is(completionErr, errUpdateReader) {
			return result, errors.Join(err, linksErr, completionErr)
		}
		if completionErr != nil {
			log.Print("envio de conclusões pendente")
		}
		if petErr := sync.refreshPet(ctx, shelf); errors.Is(petErr, errDeviceToken) || errors.Is(petErr, errUpdateReader) {
			return result, errors.Join(err, linksErr, noteErr, petErr)
		} else if petErr != nil {
			// A arte é opcional e não altera o resultado do envio de leitura.
			log.Printf("atualizar tela de descanso: %v", petErr)
		}
	}
	return result, errors.Join(err, linksErr, noteErr)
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

// Include durable notes even when their asynchronous queue write is late.
func (sync *integrationSync) hasRestSyncWork(data string) bool {
	if sync.pendingAutoProgress() {
		return true
	}
	_ = sync.stageReadingNotes(data)
	return sync.pendingAutoProgress()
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
	// Só o legado não arma o despertador. A sincronização manual e o
	// próximo envio de EPUBs conferem esses registros com a Biblioteca.
	if err == nil && len(queue.EPUB) != 0 {
		return true
	}
	completions, err := loadPendingCompletions(completionQueuePath(sync.statePath, device))
	return err == nil && len(completions) != 0
}

func (sync *integrationSync) wireBookKey(key string) (string, error) {
	if strings.HasPrefix(key, "k1:") {
		return key, nil
	}
	return integrationBookKey(key, sync.device.BookSecret)
}

// A fila antiga não distingue TXT de EPUB. Só uma correspondência única
// com um EPUB válido autoriza o envio. Também contamos arquivos locais
// para detectar ambiguidades, sem incluir suas chaves na requisição.
func (sync *integrationSync) legacyEPUBs(ctx context.Context, library *shelf, needed map[string]bool) map[string]bool {
	verified := make(map[string]bool)
	for _, entry := range library.books {
		if ctx.Err() != nil {
			return nil
		}
		key := localBookKey(entry.path, sync.device.BookSecret)
		if key == "" {
			return nil
		}
		if !needed[key] {
			continue
		}
		if _, seen := verified[key]; seen || !isSyncEPUB(entry.path) {
			verified[key] = false
			continue
		}
		confirmed, _, err := sync.bookMetadata(entry, needed)
		verified[key] = err == nil && confirmed == key
	}
	return verified
}

func (sync *integrationSync) progressBatch(ctx context.Context, library *shelf) (batchPayload, int, error) {
	queue, items, err := loadOfflineQueue(sync.queue.filename, sync.device.Account)
	if err != nil {
		return batchPayload{}, 0, err
	}
	legacy := make(map[string]bool)
	for i, item := range items {
		if !queue.EPUB[item.sequence] {
			key, err := sync.wireBookKey(item.bookKey)
			if err == nil {
				legacy[key] = true
			}
			items[i].bookKey = key
		}
	}
	var verified map[string]bool
	if len(legacy) != 0 {
		verified = sync.legacyEPUBs(ctx, library, legacy)
	}
	if err := ctx.Err(); err != nil {
		return batchPayload{}, 0, err
	}
	// Filtrar antes dos limites. O recibo deve se referir exatamente aos
	// registros originais enviados, inclusive quando há lacunas nos IDs.
	eligible := items[:0]
	for _, item := range items {
		if queue.EPUB[item.sequence] || verified[item.bookKey] {
			eligible = append(eligible, item)
		}
	}
	batch, err := offlineBatch(eligible)
	return batch, len(items) - len(eligible), err
}

func (sync *integrationSync) sendProgress(ctx context.Context, shelf *shelf, quotaNear bool) (result syncResult, err error) {
	result.quotaNear = quotaNear
	batch, held, err := sync.progressBatch(ctx, shelf)
	result.held = held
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
		record.BookKey, err = sync.wireBookKey(record.BookKey)
		if err != nil {
			return result, err
		}
		var encoded json.RawMessage
		if record.Type == "progresso" {
			encoded, err = json.Marshal(record)
		} else {
			var note noteRecord
			if err := json.Unmarshal(raw, &note); err != nil {
				return result, err
			}
			note.BookKey = record.BookKey
			encoded, err = json.Marshal(note)
		}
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
			if item.Reason == "livro_sem_ficha" {
				result.waitingForCard++
			}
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

func (sync *integrationSync) clearPairing(revoked bool) error {
	unlock, err := lockOfflineQueue(filepath.Dir(sync.statePath))
	if err != nil {
		return err
	}
	defer unlock()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil {
		return err
	}
	if !current.samePairing(sync.device) {
		return errDeviceStateChanged
	}
	cleared := pairedDevice{DeviceID: current.DeviceID, Name: current.Name, Revoked: revoked, deviceClock: current.deviceClock}
	if err := storePairedDevice(sync.statePath, cleared); err != nil {
		return err
	}
	sync.device = cleared
	sync.quotaUntil = time.Time{}
	sync.links = editionLinks{}
	sync.readingTotals = nil
	return errors.Join(
		removePairingCache(petCachePath(sync.statePath, current)),
		removePairingCache(poseCachePath(sync.statePath, current)),
		removePairingCache(completionQueuePath(sync.statePath, current)),
		removePairingCache(readingSessionsPath(sync.statePath, current)),
		removePairingCache(pairingCachePath(sync.statePath, current, "vinculos")),
	)
}

func (sync *integrationSync) ensureBookCards(ctx context.Context, shelf *shelf, needed map[string]bool) error {
	for _, entry := range shelf.books {
		if err := ctx.Err(); err != nil {
			return err
		}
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
		body := map[string]any{"chave_livro": key, "titulo": title, "formato": "epub"}
		if author := epubAuthor(metadata); author != "" {
			body["autor"] = author
		}
		if isbn := epubISBN(metadata); isbn != "" {
			body["isbn"] = isbn
		}
		cached := sync.bookCache[entry.path]
		if !cached.counted {
			volume, err := openBookContext(ctx, entry.path)
			if err := ctx.Err(); err != nil {
				return err
			}
			if err == nil {
				if !sameEPUBFile(cached.source, volume.source) {
					continue
				}
				cached.estimatedPages = estimatedEPUBPages(volume)
			}
			cached.counted = true
			sync.cacheBook(entry.path, cached)
		}
		if cached.estimatedPages > 0 {
			body["total_paginas_estimado"] = cached.estimatedPages
			body["total_estimado"] = true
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

func estimatedEPUBPages(volume *book) int {
	// Count the reader's normalized text independently of the screen layout.
	const charactersPerPage = 1800
	characters := 0
	for _, section := range volume.chapters {
		for _, paragraph := range section.paragraphs {
			characters += utf8.RuneCountInString(paragraph) + 1
		}
	}
	return min(20000, (characters+charactersPerPage-1)/charactersPerPage)
}

type cachedSyncBook struct {
	source         fs.FileInfo
	partial        string
	metadata       packageXML
	ready          bool
	counted        bool
	estimatedPages int
}

func (sync *integrationSync) bookMetadata(entry shelfBook, needed map[string]bool) (string, packageXML, error) {
	if !isSyncEPUB(entry.path) {
		return "", packageXML{}, nil
	}
	info, err := os.Stat(entry.path)
	if err != nil {
		return "", packageXML{}, err
	}
	cached := sync.bookCache[entry.path]
	if !sameEPUBFile(cached.source, info) {
		cached = cachedSyncBook{source: info}
	}
	if cached.partial == "" || !cached.ready {
		file, err := os.Open(entry.path)
		if err != nil {
			return "", packageXML{}, err
		}
		defer file.Close()
		info, err = file.Stat()
		if err != nil {
			return "", packageXML{}, err
		}
		if !sameEPUBFile(cached.source, info) {
			cached = cachedSyncBook{source: info}
		}
		if cached.partial == "" {
			cached.partial, err = legacyBookKey(file, info.Size())
			if err != nil {
				return "", packageXML{}, err
			}
		}
		key, err := integrationBookKey(cached.partial, sync.device.BookSecret)
		if err != nil {
			return "", packageXML{}, err
		}
		if needed != nil && !needed[key] {
			sync.cacheBook(entry.path, cached)
			return "", packageXML{}, nil
		}
		if !cached.ready {
			archive, err := zip.NewReader(file, info.Size())
			if err != nil {
				return "", packageXML{}, err
			}
			_, _, cached.metadata, err = epubPackage(archive)
			if err != nil {
				return "", packageXML{}, err
			}
			cached.ready = true
			cached.metadata.Manifest, cached.metadata.Spine.Items, cached.metadata.Guide = nil, nil, nil
		}
		sync.cacheBook(entry.path, cached)
		return key, cached.metadata, nil
	}
	key, err := integrationBookKey(cached.partial, sync.device.BookSecret)
	if err != nil || needed != nil && !needed[key] {
		return "", packageXML{}, err
	}
	return key, cached.metadata, nil
}

func (sync *integrationSync) cacheBook(path string, book cachedSyncBook) {
	if sync.bookCache == nil {
		sync.bookCache = make(map[string]cachedSyncBook)
	}
	if len(sync.bookCache) >= 512 {
		clear(sync.bookCache)
	}
	sync.bookCache[path] = book
}
