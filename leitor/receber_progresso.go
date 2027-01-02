package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
)

type consultedBook struct {
	Key        string               `json:"chave_livro"`
	Known      *bool                `json:"conhecido"`
	Linked     *bool                `json:"vinculado"`
	LinkRef    string               `json:"vinculo_ref"`
	Card       string               `json:"ficha_id"`
	OnShelf    *bool                `json:"na_estante"`
	TotalPages json.RawMessage      `json:"total_paginas"`
	Progress   *readingProgress     `json:"pos_bp"`
	Pending    *bool                `json:"confirmacao_pendente"`
	Completion *consultedCompletion `json:"conclusao_reader"`
}

type remoteMove struct {
	path, key               string
	partial, ref            string
	source                  fs.FileInfo
	pending                 bool
	target, previouslySaved anchor
	advance                 readingProgress
}

type deferredRemoteMove struct {
	move   remoteMove
	device pairedDevice
}

func (r *reader) canApplyDeferredMove() bool {
	return r.deferredRemoteMove != nil && r.settings == settingsClosed && !r.readingPending && r.pageSaveWork == nil
}

func (r *reader) applyDeferredRemoteMove() {
	if !r.canApplyDeferredMove() {
		return
	}
	deferred := r.deferredRemoteMove
	r.deferredRemoteMove = nil
	if !deferred.device.samePairing(r.accountDevice()) || deferred.move.path != r.bookPath {
		return
	}
	if _, _, err := r.applyRemoteMoves([]remoteMove{deferred.move}); err != nil {
		r.readingWarning = r.pairingText("Posição do app não aplicada", "App position not applied", "Posición de la app no aplicada")
	}
}

// sendLocked reúne os erros com errors.Join. Só um aviso isolado de nota
// permite continuar. Uma falha de gravação ou de API junto dele ainda bloqueia.
func onlyPendingNote(err error) bool {
	switch e := err.(type) {
	case pendingNoteNotice:
		return true
	case interface{ Unwrap() []error }:
		parts := e.Unwrap()
		return len(parts) == 1 && onlyPendingNote(parts[0])
	}
	return false
}

func (sync *integrationSync) sendManual(ctx context.Context, library *shelf) (syncResult, []remoteMove, error) {
	if sync.dataDir == "" && library != nil && library.data != "" {
		sync.dataDir = library.data
	}
	release, err := sync.acquireSend(ctx)
	if err != nil {
		return syncResult{}, nil, err
	}
	defer release()
	result, sendErr := sync.sendLocked(ctx, library)
	notePending := onlyPendingNote(sendErr)
	var quota *deviceQuotaError
	if errors.Is(sendErr, errDeviceToken) || errors.Is(sendErr, errUpdateReader) ||
		(sendErr != nil && !notePending && !errors.As(sendErr, &quota)) {
		return result, nil, sendErr
	}
	var resumed []json.RawMessage
	moves, count, err := sync.consultProgress(ctx, library, &resumed)
	result.bookCount = count
	if err == nil && (sendErr == nil || notePending) && len(resumed) > 0 {
		err = sync.sendResumed(ctx, library, resumed, &result)
	}
	if err == nil && (sendErr == nil || notePending) {
		err = sync.sendReadingSessions(ctx, &result)
	}
	if errors.Is(err, errDeviceToken) {
		err = errors.Join(err, sync.clearPairing(true))
	}
	return result, moves, errors.Join(sendErr, err)
}

func (sync *integrationSync) readProgress(ctx context.Context, library *shelf) ([]remoteMove, *int, error) {
	return sync.consultProgress(ctx, library, nil)
}

// Envie apenas as posições reativadas, sem repetir notas ou lotes retidos.
func (sync *integrationSync) sendResumed(ctx context.Context, library *shelf, records []json.RawMessage, result *syncResult) error {
	items, err := offlineItems(records)
	if err != nil {
		return err
	}
	blocked := make(map[string]string)
	for len(items) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		batch, consumed := selectOfflineBatch(items, nil)
		if err := sync.sendProgressBatch(ctx, library, batch, result, blocked); err != nil {
			return err
		}
		items = items[consumed:]
	}
	return nil
}

func (sync *integrationSync) consultProgress(ctx context.Context, library *shelf, resumed *[]json.RawMessage) ([]remoteMove, *int, error) {
	shelfState := make(map[string]bool)
	keys := make([]string, 0, len(library.books))
	byKey := make(map[string][]shelfBook)
	for _, entry := range library.books {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		key, _, err := sync.bookMetadata(entry, nil)
		if err != nil || key == "" {
			continue
		}
		if _, exists := byKey[key]; !exists {
			keys = append(keys, key)
		}
		byKey[key] = append(byKey[key], entry)
	}
	var moves []remoteMove
	var reversals []completionReversal
	var estimates []consultedBook
	cards := make(map[string]struct{})
	links := make(map[string]bool, len(keys))
	refs := make(map[string]string)
	completeCount := true
	for group := range slices.Chunk(keys, 200) {
		var response struct {
			Books []consultedBook `json:"livros"`
		}
		if err := sync.api.post(ctx, "progresso/consulta", sync.device.Token, struct {
			Keys []string `json:"chaves"`
		}{group}, &response); err != nil {
			return nil, nil, err
		}
		if len(response.Books) != len(group) {
			return nil, nil, errors.New("consulta de progresso incompleta")
		}
		for i, remote := range response.Books {
			if remote.Key != group[i] || remote.Known == nil {
				return nil, nil, errors.New("chave inesperada na consulta de progresso")
			}
			if !*remote.Known {
				links[remote.Key] = false
				continue
			}
			// Servidores anteriores conhecem a ficha sem informar vínculo com uma edição.
			if remote.Linked != nil {
				links[remote.Key] = *remote.Linked
				if *remote.Linked && len(remote.LinkRef) <= 256 && remote.LinkRef != "" {
					refs[remote.Key] = remote.LinkRef
				}
			}
			if remote.OnShelf != nil {
				shelfState[remote.Key] = *remote.OnShelf
			}
			if remote.OnShelf == nil || remote.Card == "" {
				completeCount = false
			} else if *remote.OnShelf {
				cards[remote.Card] = struct{}{}
				if string(remote.TotalPages) == "null" {
					estimates = append(estimates, remote)
				}
			}
			if remote.Pending == nil {
				return nil, nil, errors.New("posição inválida na consulta de progresso")
			}
			progress := readingProgress(0)
			if remote.Progress != nil {
				progress = *remote.Progress
			}
			if progress < 0 || progress > fullReadingProgress || remote.Progress == nil && *remote.Pending {
				return nil, nil, errors.New("posição inválida na consulta de progresso")
			}
			for _, entry := range byKey[remote.Key] {
				reversed := refs[remote.Key] != "" && remote.Completion != nil &&
					remote.Completion.State == "desfeito" && remote.Completion.ID != ""
				// Zero never advances a saved position. Only open it when a pending
				// marker might need to be cleared after resolving a conflict in the app.
				if progress == 0 && !*remote.Pending && !hasPendingRemote(library.metadata[entry.key]) && entry.key != "" && !reversed {
					continue
				}
				if progress == 0 && !*remote.Pending && entry.key == "" && !reversed && !shelfHasPendingRemote(library) {
					continue
				}
				volume, err := openBookContext(ctx, entry.path)
				if err != nil || !sameEPUBFile(entry.info, volume.source) {
					continue
				}
				if reversed {
					reversals = append(reversals, completionReversal{volume.key, remote.LinkRef, remote.Completion.ID})
				}
				move := remoteMove{path: entry.path, key: volume.key, source: volume.source, pending: *remote.Pending}
				if sync.queue.filename != "" && shelfState[remote.Key] && refs[remote.Key] != "" {
					move.partial, move.ref = volume.partialKey, refs[remote.Key]
				}
				if !move.pending && progress > 0 {
					position := filepath.Join(library.data, volume.key+".json")
					old, err := loadAnchor(position)
					if err != nil && !errors.Is(err, os.ErrNotExist) {
						continue
					}
					local, valid := volume.progressForAnchor(old)
					if err == nil && !valid {
						continue
					}
					_, target, effective := volume.anchorForProgress(progress)
					if effective > local {
						move.previouslySaved, move.target, move.advance = old, target, effective
					}
				}
				moves = append(moves, move)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if err := sync.applyEditionLinks(links, refs, shelfState, resumed); err != nil {
		return nil, nil, err
	}
	if err := sync.captureMissingBases(ctx, library.data, byKey, shelfState); err != nil {
		return nil, nil, err
	}
	if len(reversals) > 0 {
		reopened, err := sync.applyCompletionReversals(library.data, reversals)
		if err != nil {
			return nil, nil, err
		}
		moves = slices.DeleteFunc(moves, func(move remoteMove) bool { return reopened[move.key] })
	}
	err := sync.sendMissingPageEstimates(ctx, estimates, byKey)
	if !completeCount {
		return moves, nil, err
	}
	count := len(cards)
	return moves, &count, err
}

func hasPendingRemote(value json.RawMessage) bool {
	var stored struct {
		Pending bool `json:"confirmacao_pendente"`
	}
	return json.Unmarshal(value, &stored) == nil && stored.Pending
}

func shelfHasPendingRemote(library *shelf) bool {
	for _, value := range library.metadata {
		if hasPendingRemote(value) {
			return true
		}
	}
	return false
}

func (r *reader) applyRemoteMoves(moves []remoteMove) (advanced, pending int, err error) {
	if len(moves) == 0 || r.shelf == nil {
		return 0, 0, nil
	}
	metadataPath := filepath.Join(r.shelf.data, "livros.json")
	metadata := make(map[string]json.RawMessage)
	if contents, readErr := os.ReadFile(metadataPath); readErr == nil {
		if json.Unmarshal(contents, &metadata) != nil {
			return 0, 0, errors.New("metadados locais inválidos")
		}
		if metadata == nil {
			metadata = make(map[string]json.RawMessage)
		}
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return 0, 0, readErr
	}
	changed := false
	seen := make(map[string]bool)
	for _, move := range moves {
		stat, statErr := os.Stat(move.path)
		if statErr != nil || !sameEPUBFile(move.source, stat) || seen[move.key] {
			continue
		}
		seen[move.key] = true
		if move.pending != hasPendingRemote(metadata[move.key]) {
			fields := make(map[string]json.RawMessage)
			if previous := metadata[move.key]; len(previous) > 0 && (json.Unmarshal(previous, &fields) != nil || fields == nil) {
				continue
			}
			if move.pending {
				fields["confirmacao_pendente"] = json.RawMessage("true")
			} else {
				delete(fields, "confirmacao_pendente")
			}
			updated, encodeErr := json.Marshal(fields)
			if encodeErr != nil {
				return advanced, pending, encodeErr
			}
			metadata[move.key] = updated
			changed = true
		}
		if move.pending {
			pending++
			continue
		}
		if move.target.Chapter == "" {
			continue
		}
		position := filepath.Join(r.shelf.data, move.key+".json")
		existing, readErr := loadAnchor(position)
		if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
			continue
		}
		active := r.book != nil && r.book.key == move.key && r.bookPath == move.path
		nextPage := -1
		if active {
			current, ok := r.book.progressForAnchor(r.activeAnchor())
			if ok && current >= move.advance {
				continue
			}
			// Keep the page stable while the reader is editing or saving it.
			if r.reading && (r.readingPending || r.pageSaveWork != nil || r.settings == settingsHighlight ||
				r.settings == settingsReadingNote || r.settings == settingsDictionary || r.settings == settingsBookSearch) {
				if r.deferredRemoteMove == nil || r.deferredRemoteMove.move.advance <= move.advance {
					r.deferredRemoteMove = &deferredRemoteMove{move: move, device: r.accountDevice()}
				}
				continue
			}
			nextPage = findPage(r.pages, r.book.chapters, move.target)
			if nextPage < 0 {
				continue
			}
		} else if existing != move.previouslySaved {
			continue
		}
		save := func() error { return storeAnchor(position, move.target) }
		var saveErr error
		if move.ref != "" {
			if r.integrationSync == nil {
				return advanced, pending, errDeviceStateChanged
			}
			saveErr = r.integrationSync.queue.adoptPosition(move.partial, move.ref, move.advance, save)
			// Sem base, adotar agora poderia transformar a posição da conta em leitura.
			if errors.Is(saveErr, errMissingCaptureBase) || errors.Is(saveErr, errOfflineFull) {
				log.Printf("adoção de um livro adiada: %v", saveErr)
				continue
			}
		} else {
			saveErr = save()
		}
		if saveErr != nil {
			return advanced, pending, fmt.Errorf("salvar progresso recebido: %w", saveErr)
		}
		if active {
			r.current, r.saved, r.viewAnchor = nextPage, nextPage, move.target
			r.readingAnchorPending = false
			r.updateShelfProgress()
		}
		advanced++
	}
	if changed {
		if err := writeAtomic(r.shelf.data, metadataPath, func(file *os.File) error { return json.NewEncoder(file).Encode(metadata) }); err != nil {
			return advanced, pending, err
		}
		r.shelf.metadata = metadata
	}
	return advanced, pending, nil
}
