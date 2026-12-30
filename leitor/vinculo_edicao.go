package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
)

// O cache é uma fotografia da última consulta completa. A gorrotina de
// sincronização publica um mapa novo, sem alterar o mapa usado pela tela.
type editionLinks struct {
	path    string
	books   map[string]bool
	refs    map[string]string
	outside map[string]*localPosition
}

type editionLinkFile struct {
	Books   map[string]bool           `json:"livros"`
	Refs    map[string]string         `json:"referencias,omitempty"`
	Outside map[string]*localPosition `json:"fora_da_estante,omitempty"`
}

func pairingCachePath(statePath string, device pairedDevice, kind string) string {
	key := sha256.Sum256([]byte(device.DeviceID + "\x00" + device.Account + "\x00" + device.Token))
	return filepath.Join(filepath.Dir(statePath), fmt.Sprintf("%s-%x.json", kind, key))
}

func loadEditionLinks(statePath string, device pairedDevice) editionLinks {
	if device.Token == "" || statePath == "" {
		return editionLinks{}
	}
	path := pairingCachePath(statePath, device, "vinculos")
	raw, err := readIntegrationFile(path, offlineQueueBytes)
	if err != nil {
		return editionLinks{}
	}
	var cached editionLinkFile
	if json.Unmarshal(raw, &cached) == nil && cached.Books != nil {
		return editionLinks{path: path, books: cached.Books, refs: cached.Refs, outside: cached.Outside}
	}
	var legacy map[string]bool
	if json.Unmarshal(raw, &legacy) != nil {
		return editionLinks{}
	}
	return editionLinks{path: path, books: legacy}
}

func (links editionLinks) save() error {
	return writeAtomic(filepath.Dir(links.path), links.path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(editionLinkFile{Books: links.books, Refs: links.refs, Outside: links.outside})
	})
}

func (sync *integrationSync) replaceEditionLinks(books map[string]bool, refs map[string]string) {
	_ = sync.applyEditionLinks(books, refs, nil, nil)
}

// A consulta publica uma fotografia completa. A confirmação de vínculo
// isolada não informa a presença na estante e preserva as demais chaves.
func (sync *integrationSync) applyEditionLinks(books map[string]bool, refs map[string]string, shelf map[string]bool, resumed *[]json.RawMessage) error {
	if sync.statePath == "" || sync.device.Token == "" {
		return nil
	}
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
	old := loadEditionLinks(sync.statePath, current)
	links := editionLinks{path: pairingCachePath(sync.statePath, current, "vinculos"), books: books, refs: refs, outside: old.outside}
	if shelf != nil {
		if err := sync.resumePositions(current, &links, shelf, resumed); err != nil {
			return err
		}
	}
	if err := links.save(); err != nil {
		return err
	}
	sync.links = links
	return discardSessionsWithChangedLinks(readingSessionsPath(sync.statePath, current), books, refs)
}

// Sob a trava da fila, transfira a última amostra rejeitada para o
// cache do pareamento antes de apagar a cópia de recuperação da fila.
func (sync *integrationSync) resumePositions(current pairedDevice, links *editionLinks, shelf map[string]bool, resumed *[]json.RawMessage) error {
	old := links.outside
	links.outside = make(map[string]*localPosition)
	var queue offlineQueue
	if sync.queue.filename != "" {
		var err error
		queue, err = sync.queue.queueForDevice(current)
		if err != nil {
			return err
		}
	}
	moved := false
	for partial, pos := range queue.Rejected {
		key, err := integrationBookKey(partial, current.BookSecret)
		if err != nil || partial != pos.Key {
			continue
		}
		if _, known := shelf[key]; !known {
			continue
		}
		if old == nil {
			old = make(map[string]*localPosition)
		}
		if old[key] == nil {
			old[key] = &pos
		}
		delete(queue.Rejected, partial)
		moved = true
	}
	var records []json.RawMessage
	for key, present := range shelf {
		pos := old[key]
		if !present {
			links.outside[key] = pos
			continue
		}
		if pos == nil {
			continue
		}
		wire, err := integrationBookKey(pos.Key, current.BookSecret)
		if err != nil || wire != key || pos.Progress < 0 || pos.Progress > fullReadingProgress || pos.Created.IsZero() {
			continue
		}
		if last, ok := queue.LastCapture[pos.Key]; ok && last == pos.Progress {
			continue
		}
		if err := queue.addPosition(current.DeviceID, key, *links, *pos); err != nil {
			return err
		}
		records = append(records, queue.Records[len(queue.Records)-1])
		links.outside[key] = pos
	}
	if !moved && len(records) == 0 {
		return nil
	}
	// Se a fila estiver cheia, a consulta continua válida. A próxima
	// consulta tenta retomar de novo, sem reservar IDs nem perder posições.
	if moved {
		if err := links.save(); err != nil {
			return err
		}
	}
	if err := storeOfflineQueue(sync.queue.filename, queue); err != nil {
		if errors.Is(err, errOfflineFull) {
			return nil
		}
		return err
	}
	for key, present := range shelf {
		if present {
			delete(links.outside, key)
		}
	}
	if resumed != nil {
		*resumed = records
	}
	return nil
}

func (r *reader) editionLinkLines() []string {
	if isPlainTextBook(r.bookPath) {
		return []string{
			r.pairingText("Livro TXT local", "Local TXT book", "Libro TXT local"),
			r.pairingText("O progresso deste TXT fica no Reader.", "Reading progress for this TXT stays on the Reader.", "El progreso de este TXT queda en el Reader."),
		}
	}
	client := r.integrationSync
	if client == nil || r.book == nil {
		return nil
	}
	device := client.device
	unlinked := r.pairingText("Livro sem vínculo: não entra nas estatísticas", "Unlinked book: excluded from statistics", "Libro sin vínculo: no cuenta en las estadísticas")
	if device.Token == "" {
		return []string{
			r.pairingText("Reader sem pareamento", "Reader not paired", "Reader sin emparejar"),
			r.pairingText("Pareie o Reader e vincule o livro para ter estatísticas.", "Pair the Reader and link the book for statistics.", "Empareja el Reader y vincula el libro para ver estadísticas."),
		}
	}
	key, err := integrationBookKey(r.book.partialKey, device.BookSecret)
	linked, known := client.links.books[key]
	if err != nil || !known || client.links.path != pairingCachePath(client.statePath, device, "vinculos") {
		return []string{r.pairingText("Vínculo ainda não confirmado", "Book link not yet confirmed", "Vínculo aún sin confirmar"), r.pairingText("Conta FlipKin → Sincronizar biblioteca", "FlipKin account → Sync library", "Cuenta FlipKin → Sincronizar biblioteca")}
	}
	if linked {
		return []string{r.pairingText("Livro vinculado ao FlipKin", "Book linked to FlipKin", "Libro vinculado a FlipKin")}
	}
	return []string{
		unlinked,
		r.pairingText("No app: Biblioteca → Livros do FlipKin Reader", "In the app: Library → FlipKin Reader books", "En la app: Biblioteca → Libros de FlipKin Reader"),
		r.pairingText("Já vinculou? Conta FlipKin → Sincronizar biblioteca", "Already linked? FlipKin account → Sync library", "¿Ya lo vinculaste? Cuenta FlipKin → Sincronizar biblioteca"),
	}
}

// Só abra EPUBs sem amostra do vínculo atual. Na primeira consulta a
// posição da conta ainda não foi aplicada. A fila revalida o vínculo sob trava.
func (sync *integrationSync) captureMissingBases(ctx context.Context, data string, entries map[string][]shelfBook, shelfState map[string]bool) error {
	if sync.queue.filename == "" || len(sync.links.refs) == 0 {
		return nil
	}
	queue, err := sync.queue.queueForDevice(sync.device)
	if err != nil {
		return err
	}
	captured := make(map[string]string, len(queue.CaptureRefs))
	for partial, ref := range queue.CaptureRefs {
		if key, err := integrationBookKey(partial, sync.device.BookSecret); err == nil {
			captured[key] = ref
		}
	}
	for key, ref := range sync.links.refs {
		if !shelfState[key] || ref == "" || captured[key] == ref {
			continue
		}
		for _, entry := range entries[key] {
			if err := ctx.Err(); err != nil {
				return err
			}
			volume, err := openBookContext(ctx, entry.path)
			if err != nil || !sameEPUBFile(entry.info, volume.source) {
				continue
			}
			wire, err := integrationBookKey(volume.partialKey, sync.device.BookSecret)
			if err != nil || wire != key {
				continue
			}
			_, err = sync.queue.captureLinkBase(volume, data, ref)
			switch {
			case errors.Is(err, errInvalidBasePosition), errors.Is(err, errOfflineFull):
				log.Printf("base de um livro adiada: %v", err)
			case err != nil:
				return err
			}
			break
		}
	}
	return ctx.Err()
}
