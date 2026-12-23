package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// O cache é uma fotografia da última consulta completa. A gorrotina de
// sincronização publica um mapa novo, sem alterar o mapa usado pela tela.
type editionLinks struct {
	path  string
	books map[string]bool
	refs  map[string]string
}

type editionLinkFile struct {
	Books map[string]bool   `json:"livros"`
	Refs  map[string]string `json:"referencias,omitempty"`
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
	raw, err := readIntegrationFile(path, 512<<10)
	if err != nil {
		return editionLinks{}
	}
	var cached editionLinkFile
	if json.Unmarshal(raw, &cached) == nil && cached.Books != nil {
		return editionLinks{path: path, books: cached.Books, refs: cached.Refs}
	}
	var legacy map[string]bool
	if json.Unmarshal(raw, &legacy) != nil {
		return editionLinks{}
	}
	return editionLinks{path: path, books: legacy}
}

func (sync *integrationSync) replaceEditionLinks(books map[string]bool, refs map[string]string) {
	if sync.statePath == "" || sync.device.Token == "" {
		return
	}
	dir := filepath.Dir(sync.statePath)
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return
	}
	defer unlock()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil || !current.samePairing(sync.device) {
		return
	}
	path := pairingCachePath(sync.statePath, current, "vinculos")
	sync.links = editionLinks{path: path, books: books, refs: refs}
	// Falha do cache local não invalida posições já recebidas. Evite
	// restaurar vínculos antigos na próxima abertura.
	if err := writeAtomic(filepath.Dir(path), path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(editionLinkFile{Books: books, Refs: refs})
	}); err != nil {
		_ = removePairingCache(path)
	}
	_ = discardSessionsWithChangedLinks(readingSessionsPath(sync.statePath, current), books, refs)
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
		return []string{r.pairingText("Vínculo ainda não confirmado", "Book link not yet confirmed", "Vínculo aún sin confirmar"), r.pairingText("Se já vinculou no app, abra Ajustes → Conta FlipKin → Sincronizar.", "If you linked it in the app, open Settings → FlipKin account → Sync.", "Si ya lo vinculaste en la app, abre Ajustes → Cuenta FlipKin → Sincronizar.")}
	}
	if linked {
		return []string{r.pairingText("Livro vinculado ao FlipKin", "Book linked to FlipKin", "Libro vinculado a FlipKin")}
	}
	return []string{
		unlinked,
		r.pairingText("No app: Biblioteca → Livros do FlipKin Reader", "In the app: Library → FlipKin Reader Books", "En la app: Biblioteca → Libros del FlipKin Reader"),
		r.pairingText("Já vinculou? Ajustes → Conta FlipKin → Sincronizar", "Already linked? Settings → FlipKin account → Sync", "¿Ya lo vinculaste? Ajustes → Cuenta FlipKin → Sincronizar"),
	}
}
