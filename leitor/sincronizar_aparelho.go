package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

type integrationSync struct {
	api                       *deviceAPI
	device                    pairedDevice
	expectedPairing           *pairedDevice
	statePath                 string
	dataDir                   string
	annotationAdoptionPending bool
	queue                     progressCapture
	quotaUntil                time.Time
	workGate                  chan struct{}
	bookCache                 map[string]cachedSyncBook
	links                     editionLinks
	poseRetry                 *poseRetryState
	preparedPet               *preparedRestPet
	readingTotals             *readingTotals
}

func newIntegrationSync(api *deviceAPI, statePath string) (*integrationSync, error) {
	return newIntegrationSyncWithData(api, statePath, integrationDefaultDataDir(statePath))
}

func integrationDefaultDataDir(statePath string) string {
	if statePath == "" {
		return ""
	}
	dir := filepath.Dir(filepath.Clean(statePath))
	if filepath.Base(dir) == "integracao" && dir != oasisIntegrationDir {
		return filepath.Dir(dir)
	}
	return ""
}

func newIntegrationSyncWithData(api *deviceAPI, statePath, dataDir string) (*integrationSync, error) {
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
	adoptState, adoptStateErr := loadAnnotationAdoptionState(statePath)
	adoptPending := adoptStateErr != nil
	if adoptStateErr == nil && device.Token != "" && deviceAccount.MatchString(device.Account) && !adoptState.FirstPairingDone {
		adoptState = annotationAdoptionState{
			FirstPairingDone: true,
			PendingAccount:   device.Account,
		}
		if err := storeAnnotationAdoptionState(statePath, adoptState); err != nil {
			adoptPending = true
		}
	}
	if err := migratePairingEventQueues(statePath, device); err != nil {
		return nil, err
	}
	if err := adoptProgressQueue(dir, device.Account, device.DeviceID); err != nil {
		return nil, err
	}
	if adoptStateErr == nil && device.Token != "" && deviceAccount.MatchString(device.Account) &&
		adoptState.PendingAccount == device.Account {
		if dataDir != "" {
			if err := adoptOwnerlessAnnotationsInDir(dataDir, device.Account); err != nil {
				log.Printf("adotar anotações locais na abertura do FlipKin Reader: %v", err)
				adoptPending = true
			} else {
				adoptState.PendingAccount = ""
				if err := storeAnnotationAdoptionState(statePath, adoptState); err != nil {
					adoptPending = true
				}
			}
		} else {
			adoptPending = true
		}
	}
	filename := progressQueuePath(dir, device.Account, device.DeviceID)
	if api != nil {
		local := *api
		local.clockStatePath = statePath
		api = &local
	}
	return &integrationSync{
		api: api, device: device, dataDir: dataDir,
		annotationAdoptionPending: adoptPending,
		links:                     loadEditionLinks(statePath, device), poseRetry: &poseRetryState{}, statePath: statePath, workGate: make(chan struct{}, 1), bookCache: make(map[string]cachedSyncBook), queue: progressCapture{
			filename: filename, account: device.Account, device: device.DeviceID, statePath: statePath,
		},
	}, nil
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
	queue, err := sync.queue.queueForDevice(device)
	if err != nil || queue.Device == "" {
		return err
	}
	if err := queue.resolveProgressClock(device.deviceClock); err != nil {
		return err
	}
	return storeOfflineQueue(sync.queue.filename, queue)
}

func (sync *integrationSync) captureAuthorizedPairing() integrationSync {
	copy := *sync
	expected := copy.device
	copy.expectedPairing = &expected
	return copy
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
	return sync.sendLocked(ctx, shelf)
}

func (sync *integrationSync) sendLocked(ctx context.Context, shelf *shelf) (result syncResult, err error) {
	if sync.dataDir == "" && shelf != nil && shelf.data != "" {
		sync.dataDir = shelf.data
	}
	defer func() {
		if errors.Is(err, errDeviceToken) {
			err = errors.Join(err, sync.clearPairing(true))
		}
	}()
	sync.retryPendingAnnotationAdoption(shelf.data)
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
	noteErr := sync.stageReadingNotes(shelf.data)
	if errors.Is(noteErr, errDeviceStateChanged) {
		return result, noteErr
	}
	result, err = sync.sendProgress(ctx, shelf, status.Quota.Warning == "cota_proxima")
	if errors.Is(err, errUpdateReader) || errors.Is(err, errDevicePaused) {
		return result, err
	}
	if linksErr == nil && !errors.Is(err, errDeviceToken) {
		linksErr = sync.sendLinks(ctx, shelf, status.ServerTime)
	}
	if errors.Is(linksErr, errUpdateReader) || errors.Is(linksErr, errDevicePaused) {
		return result, errors.Join(err, linksErr)
	}
	result.serverTime = status.ServerTime
	if !errors.Is(err, errDeviceToken) && !errors.Is(linksErr, errDeviceToken) {
		completionErr := sync.sendCompletions(ctx, shelf.data)
		if errors.Is(completionErr, errDeviceToken) || errors.Is(completionErr, errUpdateReader) || errors.Is(completionErr, errDevicePaused) {
			return result, errors.Join(err, linksErr, completionErr)
		}
		if completionErr != nil {
			log.Print("envio de conclusões pendente")
		}
		if petErr := sync.refreshPet(ctx, shelf); errors.Is(petErr, errDeviceToken) || errors.Is(petErr, errUpdateReader) || errors.Is(petErr, errDevicePaused) {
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

func (sync *integrationSync) confirmPairing() error {
	if sync.statePath == "" {
		return nil
	}
	current, err := loadPairedDevice(sync.statePath)
	if err != nil {
		return err
	}
	if !current.samePairing(sync.device) {
		return errDeviceStateChanged
	}
	return nil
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
	if sync.expectedPairing != nil && !current.samePairing(*sync.expectedPairing) {
		return status, errDeviceStateChanged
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
	if err := sync.confirmPairing(); err != nil {
		return status, err
	}
	return status, sync.bindQueue()
}

func (sync *integrationSync) pendingAutoProgress() bool {
	if sync.expectedPairing != nil {
		return sync.pendingAutoProgressFor(*sync.expectedPairing)
	}
	return sync.pendingAutoProgressFor(pairedDevice{})
}

func (sync *integrationSync) pendingAutoProgressFor(expected pairedDevice) bool {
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
	if expected.DeviceID != "" && !device.samePairing(expected) {
		return false
	}
	queue, queueErr := sync.queue.loadDeviceQueue()
	if queueErr == nil && len(queue.Records) != 0 {
		return true
	}
	completions, err := loadPendingCompletions(completionQueuePath(sync.statePath, device))
	if err == nil && len(completions) != 0 {
		return true
	}
	sessions, err := loadPendingReadingSessions(readingSessionsPath(sync.statePath, device))
	if err != nil || queueErr != nil {
		return false
	}
	links := loadEditionLinks(sync.statePath, device)
	for _, entry := range sessions {
		if (entry.WireID != "" || queue.LastSequence < math.MaxUint64) && entry.readyToSend(links, device) {
			return true
		}
	}
	return false
}

func (sync *integrationSync) setQuotaDelay(delay time.Duration) {
	if delay > 0 {
		sync.quotaUntil = time.Now().Add(delay)
	}
}

func quotaWaitFrom(mono, wall time.Duration) time.Duration {
	if delay := min(mono, wall); delay > 0 {
		return delay
	}
	return 0
}

func (sync *integrationSync) quotaWaitAt(now time.Time) time.Duration {
	if sync.quotaUntil.IsZero() {
		return 0
	}
	return quotaWaitFrom(sync.quotaUntil.Sub(now), sync.quotaUntil.Round(0).Sub(now.Round(0)))
}

func (sync *integrationSync) sendProgress(ctx context.Context, shelf *shelf, quotaNear bool) (result syncResult, err error) {
	result.quotaNear = quotaNear
	_, items, err := loadOfflineQueue(sync.queue.filename, sync.device.Account)
	if err != nil {
		return result, err
	}
	if delay := sync.quotaWaitAt(time.Now()); delay > 0 {
		return result, &deviceQuotaError{Delay: delay}
	}
	if len(items) == 0 {
		return result, nil
	}

	// Work from a snapshot. Records added while sending wait for the next
	// session. Only acknowledged records are removed from the live queue.
	blocked := make(map[string]string)
	for len(items) > 0 {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		batch, consumed := selectOfflineBatch(items, func(item offlineItem) bool {
			key, _ := sync.progressBookKey(item.bookKey)
			reason, held := blocked[key]
			if held {
				result.pending++
				if reason == "livro_sem_ficha" {
					result.waitingForCard++
				}
			}
			return held
		})
		if len(batch.Records) == 0 {
			break
		}
		if err := sync.sendProgressBatch(ctx, shelf, batch, &result, blocked); err != nil {
			return result, err
		}
		items = items[consumed:]
	}
	return result, nil
}

func (sync *integrationSync) progressBookKey(key string) (string, error) {
	if strings.HasPrefix(key, "k1:") {
		return key, nil
	}
	return integrationBookKey(key, sync.device.BookSecret)
}

func (sync *integrationSync) sendProgressBatch(ctx context.Context, shelf *shelf, batch batchPayload, result *syncResult, blocked map[string]string) error {
	if err := sync.confirmPairing(); err != nil {
		return err
	}
	wire := batchPayload{ID: batch.ID, Records: make([]json.RawMessage, 0, len(batch.Records))}
	needed := make(map[string]bool)
	keys := make(map[string]string, len(batch.Records))
	for _, raw := range batch.Records {
		var record progressRecord
		if err := json.Unmarshal(raw, &record); err != nil {
			return err
		}
		key, err := sync.progressBookKey(record.BookKey)
		if err != nil {
			return err
		}
		record.BookKey = key
		keys[record.ID] = key
		var encoded json.RawMessage
		if record.Type == "progresso" {
			encoded, err = json.Marshal(record)
		} else {
			var note noteRecord
			if err := json.Unmarshal(raw, &note); err != nil {
				return err
			}
			note.BookKey = record.BookKey
			encoded, err = json.Marshal(note)
		}
		if err != nil {
			return err
		}
		wire.Records = append(wire.Records, encoded)
		needed[record.BookKey] = true
	}
	if err := sync.ensureBookCards(ctx, shelf, needed); err != nil {
		return err
	}
	if err := sync.confirmPairing(); err != nil {
		return err
	}

	var response struct {
		Results    []recordReview `json:"resultados"`
		Quota      deviceQuota    `json:"cota"`
		ServerTime time.Time      `json:"hora_servidor"`
	}
	if err := sync.api.post(ctx, "lote", sync.device.Token, wire, &response); err != nil {
		var quota *deviceQuotaError
		if errors.As(err, &quota) && quota.Delay > 0 {
			sync.setQuotaDelay(quota.Delay)
		}
		return err
	}
	if response.Results == nil {
		return errors.New("resposta da API sem resultados do lote")
	}
	review, err := reviewBatchResults(batch, true, response.Results)
	if err != nil {
		return err
	}
	if err := updateOfflineQueue(sync.queue.filename, sync.device.Account, batch, &review); err != nil {
		return err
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
			blocked[keys[item.ID]] = item.Reason
			result.pending++
			if item.Reason == "livro_sem_ficha" {
				result.waitingForCard++
			}
			quotaFull = quotaFull || item.Status == "retido" && (item.Reason == "cota_cheia" || item.Reason == "cota_diaria")
		}
	}
	if quotaFull {
		delay := quotaDelay(0, response.Quota, response.ServerTime)
		sync.setQuotaDelay(delay)
		return &deviceQuotaError{Delay: delay}
	}
	return nil
}

func (sync *integrationSync) annotationDataDir() string {
	if sync.dataDir != "" {
		return sync.dataDir
	}
	return integrationDefaultDataDir(sync.statePath)
}

func (sync *integrationSync) retryPendingAnnotationAdoption(fallbackDataDir string) {
	if sync == nil || sync.device.Token == "" || !deviceAccount.MatchString(sync.device.Account) || sync.statePath == "" {
		return
	}
	dataDir := sync.annotationDataDir()
	if dataDir == "" {
		dataDir = fallbackDataDir
	}
	if dataDir == "" {
		return
	}
	unlock, err := lockOfflineQueue(filepath.Dir(sync.statePath))
	if err != nil {
		return
	}
	defer unlock()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil || !current.samePairing(sync.device) {
		return
	}
	adoptState, err := loadAnnotationAdoptionState(sync.statePath)
	if err != nil {
		sync.annotationAdoptionPending = true
		return
	}
	if !adoptState.FirstPairingDone {
		adoptState = annotationAdoptionState{
			FirstPairingDone: true,
			PendingAccount:   current.Account,
		}
		if err := storeAnnotationAdoptionState(sync.statePath, adoptState); err != nil {
			sync.annotationAdoptionPending = true
			return
		}
	}
	if adoptState.PendingAccount != current.Account {
		sync.annotationAdoptionPending = false
		return
	}
	if err := adoptOwnerlessAnnotationsInDir(dataDir, current.Account); err != nil {
		log.Printf("repetir adoção de anotações locais: %v", err)
		sync.annotationAdoptionPending = true
		return
	}
	adoptState.PendingAccount = ""
	if err := storeAnnotationAdoptionState(sync.statePath, adoptState); err == nil {
		sync.annotationAdoptionPending = false
	} else {
		sync.annotationAdoptionPending = true
	}
}

func (sync *integrationSync) clearPairing(revoked bool) error {
	return sync.clearPairingSkippingAnnotations(revoked, false)
}

func (sync *integrationSync) clearPairingSkippingAnnotations(revoked, skipAnnotationAdoption bool) error {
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
	adoptState, adoptErr := loadAnnotationAdoptionState(sync.statePath)
	if adoptErr != nil && !skipAnnotationAdoption && !revoked {
		return adoptErr
	}
	if adoptErr == nil && current.Token != "" && deviceAccount.MatchString(current.Account) && !adoptState.FirstPairingDone {
		adoptState = annotationAdoptionState{
			FirstPairingDone: true,
			PendingAccount:   current.Account,
		}
		if err := storeAnnotationAdoptionState(sync.statePath, adoptState); err != nil && !skipAnnotationAdoption && !revoked {
			return err
		}
	}
	if !skipAnnotationAdoption && adoptErr == nil && current.Token != "" && deviceAccount.MatchString(current.Account) &&
		adoptState.PendingAccount == current.Account {
		if dataDir := sync.annotationDataDir(); dataDir != "" {
			if err := adoptOwnerlessAnnotationsInDir(dataDir, current.Account); err != nil {
				sync.annotationAdoptionPending = true
				if !revoked {
					return err
				}
				log.Printf("adotar anotações locais pendente durante revogação: %v", err)
			} else {
				adoptState.PendingAccount = ""
				if err := storeAnnotationAdoptionState(sync.statePath, adoptState); err != nil {
					sync.annotationAdoptionPending = true
					if !revoked {
						return err
					}
					log.Printf("salvar estado de adoção durante revogação: %v", err)
				} else {
					sync.annotationAdoptionPending = false
				}
			}
		}
	}
	if err := migratePairingEventQueues(sync.statePath, current); err != nil {
		return err
	}
	cleared := pairedDevice{
		DeviceID:    current.DeviceID,
		Name:        current.Name,
		Revoked:     revoked,
		deviceClock: current.deviceClock,
	}
	if err := storePairedDevice(sync.statePath, cleared); err != nil {
		return err
	}
	sync.device = cleared
	sync.annotationAdoptionPending = false
	sync.quotaUntil = time.Time{}
	sync.links = editionLinks{}
	sync.queue.filename = progressQueuePath(filepath.Dir(sync.statePath), "", current.DeviceID)
	sync.queue.account = ""
	sync.readingTotals = nil
	return errors.Join(
		removePairingCache(petCachePath(sync.statePath, current)),
		removePairingCache(poseCachePath(sync.statePath, current)),
		removePairingCache(pairingCachePath(sync.statePath, current, "vinculos")),
		removePairingCache(pairingCachePath(sync.statePath, current, "estimativas")),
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
		sent, err := sync.sendBookCard(ctx, entry, key, metadata, "")
		if err != nil {
			return err
		}
		if sent {
			delete(needed, key)
		}
	}
	return nil
}

func (sync *integrationSync) sendBookCard(ctx context.Context, entry shelfBook, key string, metadata packageXML, expectedCard string) (bool, error) {
	title := cleanLinkText(epubTitle(metadata), 280)
	if title == "" {
		return false, nil
	}
	body := map[string]any{"chave_livro": key, "titulo": title, "formato": "epub"}
	if author := cleanLinkText(epubAuthor(metadata), 200); author != "" {
		body["autor"] = author
	}
	if isbn := epubISBN(metadata); isbn != "" {
		body["isbn"] = isbn
	}
	cached := sync.bookCache[entry.path]
	if !cached.counted {
		volume, err := openBookContext(ctx, entry.path)
		if err := ctx.Err(); err != nil {
			return false, err
		}
		if err == nil {
			if !sameEPUBFile(cached.source, volume.source) {
				return false, nil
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
	if cached.estimatedPages == 0 && expectedCard != "" {
		return false, nil
	}
	if err := sync.confirmPairing(); err != nil {
		return false, err
	}
	var result struct {
		ID      string `json:"ficha_id"`
		OnShelf *bool  `json:"na_estante"`
	}
	if err := sync.api.post(ctx, "livros/ficha", sync.device.Token, body, &result); err != nil {
		if errors.Is(err, deviceHTTPError(http.StatusUnprocessableEntity)) {
			return false, errors.Join(&bookMetadataError{title: title}, err)
		}
		return false, err
	}
	if result.ID == "" || result.OnShelf == nil || expectedCard != "" && result.ID != expectedCard {
		return false, errors.New("a API não confirmou a ficha do livro")
	}
	if expectedCard != "" && !*result.OnShelf {
		return false, nil
	}
	return true, nil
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
	if isPlainTextBook(entry.path) || isPDFBook(entry.path) {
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
