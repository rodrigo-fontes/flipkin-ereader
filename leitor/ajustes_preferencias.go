package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const settingsFilename = "preferencias-wing.json"

type wingPreferences struct {
	AutoSync bool `json:"sincronizacao_automatica"`
}

func readAutoSync(data string) bool {
	raw, err := os.ReadFile(filepath.Join(data, settingsFilename))
	var value wingPreferences
	return err == nil && json.Unmarshal(raw, &value) == nil && value.AutoSync
}

func (r *reader) setAutoSync(value bool) error {
	if err := os.MkdirAll(r.data, 0700); err != nil {
		return err
	}
	if err := writeAtomic(r.data, filepath.Join(r.data, settingsFilename), func(file *os.File) error {
		return json.NewEncoder(file).Encode(wingPreferences{AutoSync: value})
	}); err != nil {
		return err
	}
	r.autoSync = value
	return nil
}
