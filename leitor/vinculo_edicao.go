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

func (r *reader) editionLinkNotice() (text string, needsAttention bool) {
	if isPlainTextBook(r.bookPath) {
		return r.pairingText("TXT local. Progresso salvo no Reader.", "Local TXT. Progress stays on the Reader.", "TXT local. El progreso queda en el Reader."), true
	}
	client := r.integrationSync
	if client == nil || r.book == nil {
		return "", false
	}
	device := client.device
	if device.Token == "" {
		return r.pairingText("Pareie o Reader e vincule o livro.", "Pair the Reader and link the book.", "Empareja el Reader y vincula el libro."), true
	}
	key, err := integrationBookKey(r.book.partialKey, device.BookSecret)
	linked, known := client.links.books[key]
	if err != nil || !known || client.links.path != pairingCachePath(client.statePath, device, "vinculos") {
		return r.pairingText("Vínculo pendente. Vincule no app e sincronize.", "Link pending. Link in the app and sync.", "Vínculo pendiente. Vincula en la app y sincroniza."), true
	}
	if linked {
		return r.pairingText("Livro vinculado ao FlipKin", "Book linked to FlipKin", "Libro vinculado a FlipKin"), false
	}
	return r.pairingText("Sem vínculo. Vincule no app e sincronize.", "Unlinked. Link in the app and sync.", "Sin vínculo. Vincula en la app y sincroniza."), true
}
