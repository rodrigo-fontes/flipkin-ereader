package main

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadingTotalsRequireSamePairingAndBookLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "estado.json")
	device := pairedDevice{
		DeviceID: "ACDEFGHJK7", Token: "fkd_teste", Account: "c_1234567890abcdef",
		BookSecret: strings.Repeat("ab", 32),
	}
	if err := storePairedDevice(path, device); err != nil {
		t.Fatal(err)
	}
	volume := &book{key: "livro", partialKey: strings.Repeat("cd", 16)}
	key, err := integrationBookKey(volume.partialKey, device.BookSecret)
	if err != nil {
		t.Fatal(err)
	}
	client := &integrationSync{statePath: path, device: device, links: editionLinks{
		path:  pairingCachePath(path, device, "vinculos"),
		books: map[string]bool{key: true},
	}}
	r := reader{book: volume, integrationSync: client}
	if r.accountReadingTotals() != nil {
		t.Fatal("a interface presumiu totais que o servidor ainda não forneceu")
	}
	client.readingTotals = &readingTotals{pairing: pairingCachePath(path, device, "totais"), today: "12 / 20 min"}
	if r.accountReadingTotals() == nil {
		t.Fatal("os totais da conta pareada deveriam aparecer no livro vinculado")
	}
	style, err := newTypography()
	if err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(filepath.Dir(path), "livro.epub")
	if err := os.WriteFile(filename, []byte("arquivo de prova"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	volume.source = info
	r.bookPath, r.style, r.labels, r.panel = filename, style, translations["pt"], &testDisplay{}
	r.shelf = &shelf{
		continueView: true, last: lastBook{Key: volume.key},
		books: []shelfBook{{key: volume.key, path: filename, info: info, title: "Livro de teste", pages: 7, savedPage: 1}},
	}
	if err := r.touchShelf(context.Background(), image.Pt(850, 1390)); err != nil || !r.shelf.continueView {
		t.Fatalf("os totais não são um botão de biblioteca: %v", err)
	}
	if err := r.touchShelf(context.Background(), shelfTotalsBrowse.Min); err != nil || r.shelf.continueView {
		t.Fatalf("a ação reposicionada deve abrir a biblioteca: %v", err)
	}
	client.links.books[key] = false
	if r.accountReadingTotals() != nil {
		t.Fatal("a tela de livro sem vínculo deve manter o convite a vincular")
	}
	r.shelf.continueView = true
	client.api = &deviceAPI{}
	if !r.canLinkHomeBook() || r.shelfReadingTotals() != client.readingTotals {
		t.Fatal("Início deve manter os totais da conta ao oferecer o vínculo")
	}
	client.links.books[key] = true
	if r.canLinkHomeBook() || r.shelfReadingTotals() != client.readingTotals {
		t.Fatal("Início deve ocultar o convite ao vincular")
	}
	replacement := device
	replacement.Token = "fkd_outro_pareamento"
	if err := storePairedDevice(path, replacement); err != nil {
		t.Fatal(err)
	}
	if r.accountReadingTotals() != nil || r.shelfReadingTotals() != nil {
		t.Fatal("os totais devem sumir assim que o pareamento local mudar")
	}
	client.device = replacement
	client.links.path = pairingCachePath(path, client.device, "vinculos")
	if r.accountReadingTotals() != nil {
		t.Fatal("os totais de uma conta anterior não podem aparecer")
	}
}
