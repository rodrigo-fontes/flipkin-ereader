package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Configurada no empacotamento. Sem endereço, o Reader funciona só localmente.
var oasisDeviceAPI string

const (
	oasisIntegrationDir = "/var/local/flipkin-wing/integracao"
	integrationState    = "estado.json"
	migrationStateLimit = 64 << 10
)

type integrationFile struct {
	name string
	data []byte
}

// O diretório é exclusivo da integração. Nunca restringir pastas arbitrárias da CLI.
func prepareOasisDirectory(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return errors.New("diretório privado da integração inválido")
	}
	if info.Mode().Perm() != 0700 {
		if err := os.Chmod(dir, 0700); err != nil {
			return err
		}
		info, err = os.Lstat(dir)
		if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
			return errors.New("diretório da integração sem proteção")
		}
	}
	return nil
}

// migrateOasisIntegration moves one paired state and its associated files.
// The private copy is published as a directory before any USB file is removed.
func migrateOasisIntegration(legacy, private string) error {
	parent := filepath.Dir(private)
	if err := prepareOasisDirectory(parent); err != nil {
		return err
	}
	unlock, err := lockOfflineQueue(parent)
	if err != nil {
		return err
	}
	defer unlock()

	if _, err := os.Lstat(private); !errors.Is(err, os.ErrNotExist) {
		if err := prepareOasisDirectory(private); err != nil {
			return err
		}
	}
	source, err := os.Lstat(legacy)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !source.IsDir() {
		return errors.New("o diretório de integração no USB não é válido")
	}
	unlockUSB, err := lockOfflineQueue(legacy)
	if err != nil {
		return err
	}
	defer unlockUSB()

	state, err := readIntegrationFile(filepath.Join(legacy, integrationState), migrationStateLimit)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var device pairedDevice
	if json.Unmarshal(state, &device) != nil || !validDeviceID(device.DeviceID) {
		return errors.New("o estado de pareamento no USB é inválido")
	}
	files := []integrationFile{{integrationState, state}}
	names := []string{"fila-" + device.DeviceID + ".json", filepath.Base(petCachePath(integrationState, device))}
	if deviceAccount.MatchString(device.Account) {
		names = append(names, "fila-"+device.Account+"-"+device.DeviceID+".json")
	}
	for _, name := range names {
		data, err := readIntegrationFile(filepath.Join(legacy, name), offlineQueueBytes)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		files = append(files, integrationFile{name, data})
	}

	destination, err := os.Lstat(private)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if err := stageOasisIntegration(private, files); err != nil {
			return err
		}
	case err != nil:
		return err
	case !destination.IsDir() || destination.Mode().Perm() != 0700:
		return errors.New("o diretório privado de integração é inválido")
	}
	// A retomada após uma interrupção só remove do USB cópias idênticas.
	// Em especial, uma reinstalação antiga não pode sobrescrever o estado privado.
	for _, file := range files {
		copied, err := readIntegrationFile(filepath.Join(private, file.name), len(file.data))
		if err != nil {
			return err
		}
		if !bytes.Equal(file.data, copied) {
			return errors.New("os estados da integração no USB e no armazenamento interno divergem")
		}
	}
	if err := syncIntegrationDirectory(parent); err != nil {
		return err
	}
	// O estado fica por último. Se faltar energia, ele identifica as cópias
	// que ainda precisam ser comparadas e removidas na próxima abertura.
	for i := len(files) - 1; i >= 0; i-- {
		if err := os.Remove(filepath.Join(legacy, files[i].name)); err != nil {
			return err
		}
	}
	return syncIntegrationDirectory(legacy)
}

func stageOasisIntegration(private string, files []integrationFile) error {
	staged, err := os.MkdirTemp(filepath.Dir(private), ".integracao-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staged)
	for _, file := range files {
		if err := writeAtomic(staged, filepath.Join(staged, file.name), func(out *os.File) error {
			_, err := out.Write(file.data)
			return err
		}); err != nil {
			return err
		}
	}
	return os.Rename(staged, private)
}

func readIntegrationFile(path string, limit int) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > int64(limit) {
		return nil, fmt.Errorf("arquivo de integração inválido: %s", filepath.Base(path))
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err == nil && len(data) > limit {
		err = fmt.Errorf("arquivo de integração excede o limite: %s", filepath.Base(path))
	}
	return data, err
}

func syncIntegrationDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

// readerPairingStatePath diz onde está o pareamento deste modo de execução,
// sem depender de a integração ter conseguido abri-lo.
func readerPairingStatePath(oasis bool, explicit, data, library string) string {
	switch {
	case oasis:
		return filepath.Join(oasisIntegrationDir, integrationState)
	case explicit != "":
		return explicit
	case library != "":
		return filepath.Join(data, "integracao", integrationState)
	}
	return ""
}
