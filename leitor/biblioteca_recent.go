package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

const recentShelfFile = "leituras-recentes.json"

type recentShelfBook struct {
	Size     int64           `json:"tamanho"`
	Modified time.Time       `json:"modificado"`
	ReadAt   time.Time       `json:"lido_em"`
	Progress readingProgress `json:"progresso"`
	Key      string          `json:"chave,omitempty"`
}

func (s *shelf) readRecentShelf() map[string]recentShelfBook {
	books := make(map[string]recentShelfBook)
	file, err := os.Open(filepath.Join(s.data, recentShelfFile))
	if err != nil {
		return books
	}
	defer file.Close()
	if err := json.NewDecoder(io.LimitReader(file, 2<<20)).Decode(&books); err != nil {
		return nil
	}
	return books
}

func (entry recentShelfBook) matches(info fs.FileInfo) bool {
	return !entry.ReadAt.IsZero() && info != nil && entry.Size == info.Size() &&
		entry.Modified.Equal(info.ModTime()) && entry.Progress >= 0 && entry.Progress <= fullReadingProgress
}

func (r *reader) saveRecentShelf() {
	s := r.shelf
	if s == nil || !s.recentDirty {
		return
	}
	books := make(map[string]recentShelfBook)
	for _, book := range s.books {
		if book.readAt.IsZero() || book.info == nil {
			continue
		}
		books[book.path] = recentShelfBook{Size: book.info.Size(), Modified: book.info.ModTime(), ReadAt: book.readAt, Progress: book.progress, Key: book.key}
	}
	if err := writeAtomic(s.data, filepath.Join(s.data, recentShelfFile), func(file *os.File) error {
		return json.NewEncoder(file).Encode(books)
	}); err == nil {
		s.recentDirty = false
	}
}
