package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const shelfCollectionsFile = "colecoes.json"

type shelfStatus uint8

const (
	shelfAll shelfStatus = iota
	shelfUnread
	shelfInProgress
	shelfCompleted
)

type localCollection struct {
	Name  string   `json:"nome"`
	Books []string `json:"livros"`
}

func (b shelfBook) readingState() shelfStatus {
	switch {
	case b.completed || b.progress >= fullReadingProgress:
		return shelfCompleted
	case b.progress > 0 || !b.readAt.IsZero() || b.positionKnown && b.savedPage >= 0:
		return shelfInProgress
	default:
		return shelfUnread
	}
}

func shelfStatusLabel(labels words, state shelfStatus) string {
	switch state {
	case shelfUnread:
		return shelfText(labels, "Não iniciados", "Unread", "Sin empezar")
	case shelfInProgress:
		return shelfText(labels, "Em leitura", "Reading", "En lectura")
	case shelfCompleted:
		return shelfText(labels, "Lidos", "Finished", "Leídos")
	default:
		return shelfText(labels, "Todos", "All books", "Todos")
	}
}

func collectionBookKey(files []*zip.File) string {
	digest := sha256.New()
	for _, file := range files {
		if !file.FileInfo().IsDir() {
			fmt.Fprintf(digest, "%q %08x %d\n", file.Name, file.CRC32, file.UncompressedSize64)
		}
	}
	return hex.EncodeToString(digest.Sum(nil))
}

func (s *shelf) completionOnDisk(key string) bool {
	if len(key) != sha256.Size*2 {
		return false
	}
	if _, err := hex.DecodeString(key); err != nil {
		return false
	}
	marker, err := os.Stat(filepath.Join(s.data, key+".terminado"))
	return err == nil && marker.Mode().IsRegular()
}

func (s *shelf) loadCollections() {
	raw, err := os.ReadFile(filepath.Join(s.data, shelfCollectionsFile))
	var collections []localCollection
	if err == nil {
		err = json.Unmarshal(raw, &collections)
	} else if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err == nil {
		s.collections = collections
	}
	s.collectionsError = err
}

func (s *shelf) saveCollections(next []localCollection) error {
	if s.collectionsError != nil {
		return s.collectionsError
	}
	if err := os.MkdirAll(s.data, 0700); err != nil {
		return err
	}
	path := filepath.Join(s.data, shelfCollectionsFile)
	if err := writeAtomic(s.data, path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(next)
	}); err != nil {
		return err
	}
	s.collections, s.matched = next, nil
	s.page = min(s.page, max(0, s.pageCount()-1))
	return nil
}

func (s *shelf) collectionNamed(name string) int {
	key := strings.Join(strings.Fields(shelfSearchText(name)), " ")
	return slices.IndexFunc(s.collections, func(c localCollection) bool {
		return strings.Join(strings.Fields(shelfSearchText(c.Name)), " ") == key
	})
}

func (s *shelf) toggleCollectionBook(index int, book shelfBook) error {
	if book.collectionKey == "" {
		return errors.New("livro sem identificação local")
	}
	next := slices.Clone(s.collections)
	members := slices.Clone(next[index].Books)
	if i := slices.Index(members, book.collectionKey); i >= 0 {
		members = slices.Delete(members, i, i+1)
	} else {
		members = append(members, book.collectionKey)
	}
	next[index].Books = members
	return s.saveCollections(next)
}

func (s *shelf) setShelfFilter(state shelfStatus, collection string) {
	s.statusFilter, s.collectionFilter, s.matched = state, collection, nil
	s.page, s.pageBeforeSearch = 0, 0
}
