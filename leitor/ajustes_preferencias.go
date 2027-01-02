package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const settingsFilename = "preferencias-wing.json"

type deviceOptions struct {
	LargeInterface      bool              `json:"interface_maior,omitempty"`
	QuickControlsOpened bool              `json:"controles_rapidos_abertos,omitempty"`
	Night               *nightPreferences `json:"noite,omitempty"`
	Dark                bool              `json:"modo_escuro"`
	ReverseButtons      bool              `json:"inverter_botoes"`
	PortraitLock        bool              `json:"bloquear_orientacao"`
	ShowClock           bool              `json:"mostrar_relogio"`
	SessionIdleMin      int               `json:"inatividade_sessao_min,omitempty"`
	RestMode            string            `json:"modo_descanso,omitempty"`
	CoverSleep          bool              `json:"capa_no_descanso"`
}

type readerPreferences struct {
	Language        string         `json:"idioma,omitempty"`
	AutoSync        bool           `json:"sincronizacao_automatica"`
	AutoSyncAccount string         `json:"sincronizacao_automatica_conta,omitempty"`
	AutoSyncDevice  string         `json:"sincronizacao_automatica_aparelho,omitempty"`
	Reading         readingOptions `json:"leitura"`
	Device          deviceOptions  `json:"aparelho"`
}

func loadReaderPreferences(data string) readerPreferences {
	defaults := readerPreferences{Reading: defaultReaderProfile}
	raw, err := os.ReadFile(filepath.Join(data, settingsFilename))
	if err != nil {
		return defaults
	}
	prefs := defaults
	saved := struct {
		*readerPreferences
		Reading json.RawMessage `json:"leitura"`
	}{readerPreferences: &prefs}
	if err := json.Unmarshal(raw, &saved); err != nil {
		return defaults
	}
	if len(saved.Reading) > 0 && string(saved.Reading) != "null" {
		// Older files omit zero-valued paragraph controls.
		prefs.Reading = defaultReadingOptions
		if err := json.Unmarshal(saved.Reading, &prefs.Reading); err != nil {
			return defaults
		}
		prefs.Reading = prefs.Reading.normalized()
	}
	return prefs
}

func readAutoSync(data string) bool {
	return loadReaderPreferences(data).AutoSync
}

func saveReaderPreferences(data string, prefs readerPreferences) error {
	if err := os.MkdirAll(data, 0700); err != nil {
		return err
	}
	return writeAtomic(data, filepath.Join(data, settingsFilename), func(file *os.File) error {
		return json.NewEncoder(file).Encode(prefs)
	})
}

func (r *reader) setAutoSync(value bool) error {
	prefs := loadReaderPreferences(r.data)
	prefs.AutoSync = value
	if value {
		if r.integrationSync == nil {
			return os.ErrNotExist
		}
		device, err := loadPairedDevice(r.integrationSync.statePath)
		if err != nil || !device.samePairing(r.integrationSync.device) || device.Account == "" || device.DeviceID == "" || device.Token == "" {
			if err != nil {
				return err
			}
			return errDeviceStateChanged
		}
		prefs.AutoSyncAccount, prefs.AutoSyncDevice = device.Account, device.DeviceID
	} else {
		prefs.AutoSyncAccount, prefs.AutoSyncDevice = "", ""
	}
	if err := saveReaderPreferences(r.data, prefs); err != nil {
		return err
	}
	r.autoSync = value && r.autoSyncAuthorized()
	return nil
}

func (r *reader) autoSyncAuthorized() bool {
	if !r.autoSync || r.integrationSync == nil {
		return false
	}
	prefs := loadReaderPreferences(r.data)
	if prefs.AutoSyncAccount == "" || prefs.AutoSyncDevice == "" {
		return false
	}
	device, err := loadPairedDevice(r.integrationSync.statePath)
	return err == nil && device.samePairing(r.integrationSync.device) && device.Account == prefs.AutoSyncAccount && device.DeviceID == prefs.AutoSyncDevice
}

func (r *reader) setDeviceOptions(value deviceOptions) error {
	prefs := loadReaderPreferences(r.data)
	prefs.Device = value
	if err := saveReaderPreferences(r.data, prefs); err != nil {
		return err
	}
	r.deviceOptions = value
	if r.shelf != nil {
		r.shelf.setLargeRows(value.LargeInterface)
	}
	return nil
}
