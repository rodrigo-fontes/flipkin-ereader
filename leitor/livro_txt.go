package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/unicode"
)

const maxPlainTextBytes = 8 << 20

func isPlainTextBook(filename string) bool {
	return strings.EqualFold(filepath.Ext(filename), ".txt")
}

func readerBookFile(filename string) bool {
	return isPlainTextBook(filename) || strings.EqualFold(filepath.Ext(filename), ".epub")
}

func openReaderBookContext(ctx context.Context, filename string) (*book, error) {
	if !isPlainTextBook(filename) {
		return openBookContext(ctx, filename)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, maxPlainTextBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxPlainTextBytes {
		return nil, errBookTextTooLarge
	}
	current, err := file.Stat()
	if err != nil || !sameEPUBFile(info, current) {
		return nil, errors.New("o TXT mudou durante a abertura")
	}
	title := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	volume, err := parsePlainTextBook(ctx, title, data)
	if err != nil {
		return nil, err
	}
	volume.source = info
	volume.txtChecksum = crc32.ChecksumIEEE(data)
	return volume, nil
}

// Na volta do USB, confira os bytes originais sem montar de novo os
// parágrafos ou converter um TXT UTF-16 inteiro para UTF-8.
func unchangedPlainText(path string, checksum uint32) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	digest := crc32.NewIEEE()
	n, err := io.Copy(digest, io.LimitReader(file, maxPlainTextBytes+1))
	return err == nil && n <= maxPlainTextBytes && digest.Sum32() == checksum
}

func parsePlainTextBook(ctx context.Context, title string, data []byte) (*book, error) {
	if bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff}) {
		decoder := unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM).NewDecoder()
		var err error
		data, err = decoder.Bytes(data)
		if err != nil {
			return nil, err
		}
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return nil, errors.New("TXT precisa estar em UTF-8 ou UTF-16")
	}
	section := chapter{href: "texto.txt"}
	contents := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(data))
	var paragraph strings.Builder
	flush := func() {
		section.appendParagraph(paragraph.String(), nil, nil)
		paragraph.Reset()
	}
	for row := range strings.SplitSeq(contents, "\n") {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		row = strings.TrimSpace(row)
		if row == "" {
			flush()
			continue
		}
		if paragraph.Len() != 0 {
			paragraph.WriteByte(' ')
		}
		paragraph.WriteString(row)
	}
	flush()
	if len(section.paragraphs) == 0 {
		return nil, errEmptyChapter
	}
	digest := sha256.New()
	_, _ = io.WriteString(digest, "txt\x00")
	length := 0
	for _, text := range section.paragraphs {
		_, _ = io.WriteString(digest, text+"\n")
		length += len(text) + 1
	}
	return &book{title: title, key: hex.EncodeToString(digest.Sum(nil)), chapters: []chapter{section}, length: length}, nil
}
