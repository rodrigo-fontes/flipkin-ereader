package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

type anchor struct {
	Chapter   string `json:"chapter"`
	Paragraph int    `json:"paragraph"`
	Byte      int    `json:"byte"`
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
