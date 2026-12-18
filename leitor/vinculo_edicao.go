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
	var books map[string]bool
	if err != nil || json.Unmarshal(raw, &books) != nil {
		return editionLinks{}
	}
	return editionLinks{path: path, books: books}
}

func (sync *integrationSync) replaceEditionLinks(books map[string]bool) {
	if sync.statePath == "" || sync.device.Token == "" {
		return
	}
	path := pairingCachePath(sync.statePath, sync.device, "vinculos")
	sync.links = editionLinks{path: path, books: books}
	// Falha do cache local não invalida posições já recebidas. Evite
	// restaurar vínculos antigos na próxima abertura.
	if err := writeAtomic(filepath.Dir(path), path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(books)
	}); err != nil {
		_ = removePairingCache(path)
	}
}

func (r *reader) editionLinkLines() []string {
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
		return []string{r.pairingText("Vínculo ainda não confirmado", "Book link not yet confirmed", "Vínculo aún sin confirmar"), r.pairingText("Sincronize e confira o livro no FlipKin.", "Sync and check the book in FlipKin.", "Sincroniza y revisa el libro en FlipKin.")}
	}
	if linked {
		return []string{r.pairingText("Livro vinculado ao FlipKin", "Book linked to FlipKin", "Libro vinculado a FlipKin")}
	}
	return []string{unlinked, r.pairingText("No FlipKin, abra o livro e toque em Vincular livro.", "In FlipKin, open the book and tap Link book.", "En FlipKin, abre el libro y pulsa Vincular libro.")}
}
