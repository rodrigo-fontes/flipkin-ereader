package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"unicode/utf8"
)

// readingProgress representa centésimos de ponto percentual do texto.
type readingProgress int

const fullReadingProgress = 10_000

func progressAt(offset, length int) readingProgress {
	return readingProgress(int64(offset) * fullReadingProgress / int64(length))
}

func (p readingProgress) percent() int {
	return int(p) / 100
}

func remoteProgressAction(local, effectiveTarget readingProgress, localKnown, confirmationPending bool) string {
	switch {
	case confirmationPending:
		return "aguardar_confirmacao"
	case !localKnown:
		return "verificar_posicao_local"
	case effectiveTarget > local:
		return "avancar_para_remoto"
	default:
		return "manter_local"
	}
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

func (b *book) anchorForProgress(progress readingProgress) (chapterIndex int, position anchor, effective readingProgress) {
	// Escolha o último byte que ainda cabe na faixa de progresso solicitada.
	limit := 0
	if progress > 0 {
		lastInRange := ((int64(progress)+1)*int64(b.length) - 1) / fullReadingProgress
		limit = int(min(lastInRange, int64(b.length-1)))
	}
	index := sort.Search(len(b.chapters), func(i int) bool {
		return b.chapters[i].offset > limit
	}) - 1
	section := b.chapters[index]
	start, paragraphIndex := section.offset, 0
	for limit > start+len(section.paragraphs[paragraphIndex]) {
		start += len(section.paragraphs[paragraphIndex]) + 1
		paragraphIndex++
	}
	paragraph := section.paragraphs[paragraphIndex]
	// O separador entre parágrafos e os bytes de continuação UTF-8 não são âncoras.
	at := min(limit-start, len(paragraph)-1)
	for !utf8.RuneStart(paragraph[at]) {
		at--
	}
	return index, anchor{Chapter: section.href, Paragraph: paragraphIndex, Byte: at}, progressAt(start+at, b.length)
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
