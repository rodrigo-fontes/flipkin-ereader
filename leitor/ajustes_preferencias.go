package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const settingsFilename = "preferencias-wing.json"

type deviceOptions struct {
	Night          *nightPreferences `json:"noite,omitempty"`
	Dark           bool              `json:"modo_escuro"`
	ReverseButtons bool              `json:"inverter_botoes"`
	PortraitLock   bool              `json:"bloquear_orientacao"`
	ShowClock      bool              `json:"mostrar_relogio"`
	SessionIdleMin int               `json:"inatividade_sessao_min,omitempty"`
	RestMode       string            `json:"modo_descanso,omitempty"`
	CoverSleep     bool              `json:"capa_no_descanso"`
}

type wingPreferences struct {
	Language string         `json:"idioma,omitempty"`
	AutoSync bool           `json:"sincronizacao_automatica"`
	Reading  readingOptions `json:"leitura"`
	Device   deviceOptions  `json:"aparelho"`
}

func loadWingPreferences(data string) wingPreferences {
	prefs := wingPreferences{Reading: defaultReadingOptions}
	raw, err := os.ReadFile(filepath.Join(data, settingsFilename))
	if err != nil {
		return prefs
	}
	if err := json.Unmarshal(raw, &prefs); err != nil {
		return wingPreferences{Reading: defaultReadingOptions}
	}
	prefs.Reading = prefs.Reading.normalized()
	return prefs
}

func readAutoSync(data string) bool {
	return loadWingPreferences(data).AutoSync
}

func saveWingPreferences(data string, prefs wingPreferences) error {
	if err := os.MkdirAll(data, 0700); err != nil {
		return err
	}
	return writeAtomic(data, filepath.Join(data, settingsFilename), func(file *os.File) error {
		return json.NewEncoder(file).Encode(prefs)
	})
}

func (r *reader) setAutoSync(value bool) error {
	prefs := loadWingPreferences(r.data)
	prefs.AutoSync = value
	if err := saveWingPreferences(r.data, prefs); err != nil {
		return err
	}
	r.autoSync = value
	return nil
}

func (r *reader) setDeviceOptions(value deviceOptions) error {
	prefs := loadWingPreferences(r.data)
	prefs.Device = value
	if err := saveWingPreferences(r.data, prefs); err != nil {
		return err
	}
	r.deviceOptions = value
	return nil
}
