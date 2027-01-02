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

func validAutoSyncPairing(device pairedDevice) bool {
	return device.Token != "" && deviceAccount.MatchString(device.Account) && validDeviceID(device.DeviceID)
}

func (prefs readerPreferences) autoSyncMatches(device pairedDevice) bool {
	return prefs.AutoSync && validAutoSyncPairing(device) &&
		deviceAccount.MatchString(prefs.AutoSyncAccount) && validDeviceID(prefs.AutoSyncDevice) &&
		prefs.AutoSyncAccount == device.Account && prefs.AutoSyncDevice == device.DeviceID
}

func readAutoSync(data string) bool {
	prefs := loadReaderPreferences(data)
	if !prefs.AutoSync || !deviceAccount.MatchString(prefs.AutoSyncAccount) || !validDeviceID(prefs.AutoSyncDevice) {
		return false
	}
	device, err := loadPairedDevice(filepath.Join(data, "integracao", "estado.json"))
	return err == nil && prefs.autoSyncMatches(device)
}

func saveReaderPreferences(data string, prefs readerPreferences) error {
	if err := os.MkdirAll(data, 0700); err != nil {
		return err
	}
	return writeAtomic(data, filepath.Join(data, settingsFilename), func(file *os.File) error {
		return json.NewEncoder(file).Encode(prefs)
	})
}

func clearAutoSyncPreferences(data string) error {
	if data == "" {
		return nil
	}
	prefs := loadReaderPreferences(data)
	if !prefs.AutoSync && prefs.AutoSyncAccount == "" && prefs.AutoSyncDevice == "" {
		return nil
	}
	prefs.AutoSync = false
	prefs.AutoSyncAccount = ""
	prefs.AutoSyncDevice = ""
	return saveReaderPreferences(data, prefs)
}

func (r *reader) syncAutoSyncState() {
	r.autoSync = r.integrationSync != nil && r.autoSyncPreferencesMatch(r.integrationSync.device)
}

func (r *reader) clearAutoSync() error {
	r.autoSync = false
	return clearAutoSyncPreferences(r.data)
}

func (r *reader) setAutoSync(value bool) error {
	prefs := loadReaderPreferences(r.data)
	prefs.AutoSync = value
	if value {
		if r.integrationSync == nil {
			return os.ErrNotExist
		}
		device, err := loadPairedDevice(r.integrationSync.statePath)
		if err != nil || !device.samePairing(r.integrationSync.device) || !validAutoSyncPairing(device) {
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
	r.autoSync = value
	return nil
}

func (r *reader) autoSyncPreferencesMatch(expected pairedDevice) bool {
	if r.integrationSync == nil || !validAutoSyncPairing(expected) {
		return false
	}
	prefs := loadReaderPreferences(r.data)
	if !prefs.autoSyncMatches(expected) {
		return false
	}
	device, err := loadPairedDevice(r.integrationSync.statePath)
	return err == nil && device.samePairing(expected) && prefs.autoSyncMatches(device)
}

func (r *reader) autoSyncAuthorized() bool {
	return r.autoSync && r.integrationSync != nil && r.autoSyncPreferencesMatch(r.integrationSync.device)
}

func (r *reader) autoSyncAuthorizedFor(expected pairedDevice) bool {
	return r.autoSync && r.integrationSync != nil && r.integrationSync.device.samePairing(expected) && r.autoSyncPreferencesMatch(expected)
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
