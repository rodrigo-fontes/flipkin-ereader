package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"
)

// readingProgress representa centésimos de ponto percentual do texto.
type readingProgress int

func progressAt(offset, length int) readingProgress {
	return readingProgress(int64(offset) * 10_000 / int64(length))
}

func (p readingProgress) percent() int {
	return int(p) / 100
}

type anchor struct {
	Chapter   string `json:"chapter"`
	Paragraph int    `json:"paragraph"`
	Byte      int    `json:"byte"`
}

func (c chapter) containsAnchor(position anchor) bool {
	if c.href != position.Chapter || position.Paragraph < 0 || position.Paragraph >= len(c.paragraphs) {
		return false
	}
	paragraph := c.paragraphs[position.Paragraph]
	return position.Byte >= 0 && position.Byte < len(paragraph) && utf8.RuneStart(paragraph[position.Byte])
}

func (b *book) progressForAnchor(position anchor) (readingProgress, bool) {
	for _, section := range b.chapters {
		if !section.containsAnchor(position) {
			continue
		}
		offset := section.offset + position.Byte
		for _, paragraph := range section.paragraphs[:position.Paragraph] {
			offset += len(paragraph) + 1
		}
		return progressAt(offset, b.length), true
	}
	return 0, false
}

func loadAnchor(filename string) (anchor, error) {
	var value anchor
	data, err := os.ReadFile(filename)
	if err != nil {
		return value, err
	}
	err = json.Unmarshal(data, &value)
	if err == nil && (value.Chapter == "" || value.Paragraph < 0 || value.Byte < 0) {
		err = errors.New("âncora inválida")
	}
	return value, err
}

func storeAnchor(filename string, value anchor) error {
	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return writeAtomic(dir, filename, func(file *os.File) error {
		return json.NewEncoder(file).Encode(value)
	})
}

func writeAtomic(dir, filename string, write func(*os.File) error) error {
	file, err := os.CreateTemp(dir, ".escrevendo-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())

	err = write(file)
	if err == nil {
		err = file.Sync()
	}
	err = errors.Join(err, file.Close())
	if err != nil {
		return err
	}
	if err := os.Rename(file.Name(), filename); err != nil {
		return err
	}
	directory, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer directory.Close()
	if err := directory.Sync(); err != nil {
		return fmt.Errorf("sincronizar %s: %w", dir, err)
	}
	return nil
}
