package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const readerProductName = "FlipKin Reader"

// Reconhece os nomes padrão de versões anteriores sem alterar nomes personalizados.
func readerDeviceName(name string) string {
	switch strings.TrimSpace(name) {
	case "", "Wing", "FlipKin Wing":
		return readerProductName
	default:
		return name
	}
}

type pairedDevice struct {
	deviceClock
	Revoked        bool               `json:"pareamento_revogado,omitempty"`
	DeviceID       string             `json:"aparelho_id"`
	Token          string             `json:"token,omitempty"`
	BookSecret     string             `json:"segredo_chave,omitempty"`
	Account        string             `json:"conta_ref,omitempty"`
	Name           string             `json:"nome_aparelho,omitempty"`
	DisplayName    string             `json:"nome_exibicao,omitempty"`
	PairedAt       string             `json:"pareado_em,omitempty"`
	LastSyncAt     string             `json:"ultima_sincronizacao,omitempty"`
	SyncedBooks    int                `json:"livros_sincronizados,omitempty"`
	BooksKnown     bool               `json:"livros_sincronizados_conhecido,omitempty"`
	LastSyncReport *accountSyncReport `json:"resultado_sincronizacao,omitempty"`
}

func (d pairedDevice) samePairing(other pairedDevice) bool {
	return d.DeviceID == other.DeviceID && d.Account == other.Account &&
		d.Token == other.Token && d.BookSecret == other.BookSecret
}

// O Oasis mantém o diretório exclusivo em 0700. Para caminhos da CLI,
// recuse pastas que terceiros podem alterar sem mudar as permissões delas.
func checkPairingDirectory(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	mode := info.Mode().Perm()
	if !info.IsDir() || mode&0022 != 0 || (dir == oasisIntegrationDir && mode != 0700) {
		return errors.New("diretório de pareamento sem proteção")
	}
	return nil
}

func storePairedDevice(filename string, device pairedDevice) error {
	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := checkPairingDirectory(dir); err != nil {
		return err
	}
	if info, err := os.Lstat(filename); err == nil {
		if !info.Mode().IsRegular() {
			return errors.New("arquivo de pareamento inválido")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return writeAtomic(dir, filename, func(file *os.File) error {
		// Verifique o modo efetivo antes de gravar o conteúdo no temporário.
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
			return errors.New("arquivo do pareamento sem proteção")
		}
		return json.NewEncoder(file).Encode(device)
	})
}

func loadPairedDevice(filename string) (pairedDevice, error) {
	var device pairedDevice
	if err := checkPairingDirectory(filepath.Dir(filename)); err != nil {
		return device, err
	}
	info, err := os.Lstat(filename)
	if err != nil {
		return device, err
	}
	if !info.Mode().IsRegular() || info.Size() > migrationStateLimit {
		return device, errors.New("arquivo de pareamento inválido")
	}
	file, err := os.Open(filename)
	if err != nil {
		return device, err
	}
	defer file.Close()
	actual, err := file.Stat()
	if err != nil || !os.SameFile(info, actual) {
		return device, errors.New("arquivo do pareamento mudou")
	}
	if actual.Mode().Perm() != 0600 {
		if err := file.Chmod(0600); err != nil {
			return device, err
		}
		actual, err = file.Stat()
		if err != nil || actual.Mode().Perm() != 0600 {
			return device, errors.New("arquivo do pareamento sem proteção")
		}
	}
	data, err := io.ReadAll(io.LimitReader(file, migrationStateLimit+1))
	if err != nil {
		return device, err
	}
	if len(data) > migrationStateLimit || json.Unmarshal(data, &device) != nil || !validDeviceID(device.DeviceID) {
		return pairedDevice{}, errors.New("estado do pareamento inválido")
	}
	return device, nil
}

// O chamador mantém o bloqueio do diretório ao criar o ID.
func ensurePairedDevice(filename string) (pairedDevice, error) {
	device, err := loadPairedDevice(filename)
	if !errors.Is(err, os.ErrNotExist) {
		return device, err
	}
	const alphabet = "ACDEFGHJKMNPQRTUWXY23456789"
	var id [10]byte
	for i := range id {
		index, err := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		if err != nil {
			return pairedDevice{}, err
		}
		id[i] = alphabet[index.Int64()]
	}
	device = pairedDevice{DeviceID: string(id[:])}
	return device, storePairedDevice(filename, device)
}

func pairDevice(ctx context.Context, api *deviceAPI, filename, dataDir, name string, input io.Reader, output io.Writer) error {
	dir := filepath.Dir(filename)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := checkPairingDirectory(dir); err != nil {
		return err
	}
	unlock, err := lockOfflineQueue(dir)
	if err != nil {
		return err
	}
	defer unlock()
	device, err := ensurePairedDevice(filename)
	if err != nil {
		return err
	}
	// Avisa antes de pedir o código; commitPairing repete a trava ao gravar.
	if hasPendingWipeMarker(dataDir, filename) {
		return errPendingWipeBlocksPairing
	}
	name = readerDeviceName(name)
	started := time.Now()
	request, err := api.startPairing(ctx, device.DeviceID, name)
	if err != nil {
		return err
	}
	expires := started.Add(request.Expires.Sub(request.ServerTime))
	scanner := bufio.NewScanner(input)
	for {
		if _, err := fmt.Fprintf(output, "Código: %s. Digite no app e pressione Enter para confirmar.\n", request.Code); err != nil {
			return err
		}
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return err
			}
			return errors.New("pareamento cancelado")
		}
		if strings.TrimSpace(scanner.Text()) != "" {
			return errors.New("pareamento cancelado")
		}
		if !time.Now().Before(expires) {
			return errors.New("código expirado, inicie o pareamento novamente")
		}
		result, err := api.exchangePairing(ctx, device.DeviceID, request.WaitSecret)
		if err != nil {
			return err
		}
		switch result.Status {
		case "aguardando":
			if _, err := fmt.Fprintln(output, "Aguardando a confirmação no app."); err != nil {
				return err
			}
		case "bloqueado":
			return fmt.Errorf("pareamento bloqueado, tente novamente em %d segundos", result.RetryAfter)
		case "expirado", "usado":
			return errors.New("código expirado ou usado, inicie o pareamento novamente")
		case "pareado":
			firstBefore, err := loadAnnotationAdoptionState(filename)
			if err != nil {
				return err
			}
			device = result.pairedDevice(device.DeviceID, name)
			device.observe(result.ServerTime, time.Now(), currentBootID())
			if err := commitPairing(dataDir, filename, device, nil); err != nil {
				return err
			}
			if !firstBefore.FirstPairingDone {
				_ = storeAnnotationAdoptionState(filename, annotationAdoptionState{
					FirstPairingDone: true,
					PendingAccount:   device.Account,
				})
			}
			_, err = fmt.Fprintln(output, "Aparelho conectado.")
			return err
		}
	}
}
