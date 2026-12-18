package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

type deviceLink struct {
	Key      string  `json:"chave_livro"`
	Title    string  `json:"titulo"`
	Author   *string `json:"autor"`
	ISBN     *string `json:"isbn"`
	Format   string  `json:"formato"`
	State    string  `json:"estado"`
	LastSync string  `json:"ultima_sync"`
}

type deviceLinkList struct {
	Hash  string       `json:"hash_vinculos"`
	Name  string       `json:"nome_aparelho"`
	Books []deviceLink `json:"livros"`
}

func cleanLinkText(text string, limit int) string {
	text = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '<' || r == '>' {
			return ' '
		}
		return r
	}, text)
	runes := []rune(strings.TrimSpace(text))
	return strings.TrimSpace(string(runes[:min(len(runes), limit)]))
}

func optionalLinkText(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

func linkHash(books []deviceLink) string {
	lines := make([]string, 0, len(books))
	for _, book := range books {
		author, isbn := "", ""
		if book.Author != nil {
			author = *book.Author
		}
		if book.ISBN != nil {
			isbn = *book.ISBN
		}
		lines = append(lines, strings.Join([]string{book.Key, book.State, book.Title, author, isbn, book.Format}, "|"))
	}
	return fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(strings.Join(lines, "\n"))))
}

func (sync *integrationSync) libraryLinks(shelf *shelf, now time.Time) (deviceLinkList, error) {
	list := deviceLinkList{Name: cleanLinkText(sync.device.Name, 20), Books: make([]deviceLink, 0, len(shelf.books))}
	if list.Name == "" || list.Name == "Wing" || list.Name == "FlipKin Wing" {
		list.Name = readerProductName
	}
	stamp := now.UTC().Format("2006-01-02T15:04:05Z")
	seen := make(map[string]bool)
	for _, entry := range shelf.books {
		key, metadata, err := sync.bookMetadata(entry, nil)
		// Falhas temporárias de acesso não devem limpar a lista do servidor.
		var access *os.PathError
		if errors.As(err, &access) {
			return deviceLinkList{}, errors.New("não foi possível ler um EPUB da Biblioteca")
		}
		if err != nil || seen[key] {
			continue
		}
		title := cleanLinkText(epubTitle(metadata), 280)
		if title == "" {
			continue // O título local de fallback pode ser o nome do arquivo.
		}
		seen[key] = true
		list.Books = append(list.Books, deviceLink{
			Key: key, Title: title, Author: optionalLinkText(cleanLinkText(epubAuthor(metadata), 200)),
			ISBN: optionalLinkText(epubISBN(metadata)), Format: "epub", State: "no_aparelho", LastSync: stamp,
		})
	}
	if len(list.Books) > 5000 {
		return deviceLinkList{}, errors.New("a Biblioteca excede o limite de 5.000 vínculos")
	}
	sort.Slice(list.Books, func(i, j int) bool { return list.Books[i].Key < list.Books[j].Key })
	list.Hash = linkHash(list.Books)
	return list, nil
}

func (sync *integrationSync) sendLinks(ctx context.Context, shelf *shelf, now time.Time) error {
	list, err := sync.libraryLinks(shelf, now)
	if err != nil {
		return err
	}
	summary := struct {
		Hash  string `json:"hash_vinculos"`
		Count int    `json:"quantidade"`
	}{list.Hash, len(list.Books)}
	var decision struct {
		List string `json:"lista"`
	}
	if err := sync.api.post(ctx, "vinculos/resumo", sync.device.Token, summary, &decision); err != nil {
		return err
	}
	switch decision.List {
	case "igual":
		return nil
	case "mande":
	default:
		return errors.New("resposta inválida ao resumo de vínculos")
	}

	payload, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if len(payload) > 1024*1024 {
		return errors.New("a lista de vínculos excede 1 MB")
	}
	var confirmation struct {
		Count *int `json:"gravados"`
	}
	if err := sync.api.request(ctx, http.MethodPut, "vinculos/lista", sync.device.Token, json.RawMessage(payload), &confirmation); err != nil {
		return err
	}
	if confirmation.Count == nil || *confirmation.Count != len(list.Books) {
		return errors.New("a API não confirmou a lista completa de vínculos")
	}
	return nil
}
