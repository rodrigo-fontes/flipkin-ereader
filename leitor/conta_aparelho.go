package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"path/filepath"
	"strings"
	"time"
)

var (
	errDeviceStateChanged = errors.New("o pareamento local mudou")
	accountAuto           = settingsRow(4)
	accountSyncButton     = image.Rect(margin, 1090, right, 1200)
	accountDisconnect     = image.Rect(margin, 1225, right, 1335)
	accountCancel         = image.Rect(margin, 720, width/2-12, 830)
	accountConfirm        = image.Rect(width/2+12, 720, right, 830)
)

func (sync *integrationSync) saveAccountSync(stamp time.Time, count *int) error {
	if stamp.IsZero() {
		return nil
	}
	unlock, err := lockOfflineQueue(filepath.Dir(sync.statePath))
	if err != nil {
		return err
	}
	defer unlock()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil {
		return err
	}
	if current.Token == "" || !current.samePairing(sync.device) {
		return errDeviceStateChanged
	}
	previous, _ := time.Parse(time.RFC3339, current.LastSyncAt)
	if stamp.After(previous) {
		current.LastSyncAt = stamp.UTC().Format(time.RFC3339)
	}
	if count != nil {
		current.SyncedBooks, current.BooksKnown = *count, true
	}
	if err := storePairedDevice(sync.statePath, current); err != nil {
		return err
	}
	sync.device = current
	return nil
}

func (r *reader) revokedMessage() string {
	return r.pairingText("Pareamento revogado. Pareie com a mesma conta para enviar o progresso salvo.", "Pairing revoked. Pair again with the same account to sync saved progress.", "Vinculación revocada. Vincula la misma cuenta para enviar el progreso guardado.")
}

func (r *reader) refreshAccount() {
	if client := r.integrationSync; client != nil && client.statePath != "" {
		current, err := loadPairedDevice(client.statePath)
		if err == nil && current.DeviceID == client.device.DeviceID {
			client.device = current
		}
	}
}

type accountProfile struct {
	DisplayName string    `json:"nome_exibicao"`
	PairedAt    time.Time `json:"pareado_em"`
}

type accountProfileResult struct {
	pairing pairedDevice
	profile accountProfile
	err     error
}

func (r *reader) startAccountProfile(ctx context.Context) {
	client := r.integrationSync
	if client == nil || client.api == nil || client.device.Token == "" || r.accountProfileWork != nil {
		return
	}
	if _, native := r.panel.(regionDisplay); !native {
		return
	}
	device, api := client.device, client.api
	background, cancel := context.WithTimeout(ctx, 8*time.Second)
	results := make(chan accountProfileResult, 1)
	r.accountProfileWork, r.accountProfileCancel = results, cancel
	go func() {
		result := accountProfileResult{pairing: device}
		result.err = api.post(background, "aparelho/conta", device.Token, struct{}{}, &result.profile)
		results <- result
	}()
}

func (r *reader) cancelAccountProfile() {
	if r.accountProfileCancel != nil {
		r.accountProfileCancel()
	}
	r.accountProfileWork, r.accountProfileCancel = nil, nil
}

func (r *reader) finishAccountProfile(ctx context.Context, result accountProfileResult, redraw bool) error {
	r.cancelAccountProfile()
	client := r.integrationSync
	if client == nil || !client.device.samePairing(result.pairing) {
		return nil
	}
	if errors.Is(result.err, errDeviceToken) {
		if err := client.clearPairing(true); err != nil {
			r.refreshAccount()
		}
		if redraw && r.settings == settingsAutoSync {
			return r.show(ctx, true)
		}
		return nil
	}
	if errors.Is(result.err, errUpdateReader) && r.settings == settingsAutoSync {
		return r.showUpdate(ctx, redraw)
	}
	if result.err != nil || result.profile.PairedAt.IsZero() {
		return nil
	}
	if err := client.saveAccountProfile(result); err != nil {
		if !errors.Is(err, errDeviceStateChanged) {
			log.Printf("salvar metadados da conta do FlipKin Reader: %v", err)
		}
		return nil
	}
	if redraw && r.settings == settingsAutoSync {
		return r.redrawArea(ctx, settingsRow(0).Union(settingsRow(1)))
	}
	return nil
}

func (sync *integrationSync) saveAccountProfile(result accountProfileResult) error {
	unlock, err := lockOfflineQueue(filepath.Dir(sync.statePath))
	if err != nil {
		return err
	}
	defer unlock()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil {
		return err
	}
	if current.Token == "" || !current.samePairing(result.pairing) {
		return errDeviceStateChanged
	}
	name := strings.Join(strings.Fields(result.profile.DisplayName), " ")
	date := result.profile.PairedAt.UTC().Format(time.RFC3339)
	if current.DisplayName != name || current.PairedAt != date {
		current.DisplayName, current.PairedAt = name, date
		if err := storePairedDevice(sync.statePath, current); err != nil {
			return err
		}
	}
	sync.device = current
	return nil
}

func (r *reader) accountDevice() pairedDevice {
	if r.integrationSync != nil {
		return r.integrationSync.device
	}
	return pairedDevice{}
}

func accountDate(labels words, stamp string) string {
	value, err := time.Parse(time.RFC3339, stamp)
	if err != nil {
		return shelfText(labels, "Sem registro", "Unavailable", "Sin registro")
	}
	format := "02/01/06 15:04"
	if labels.resumeTitle == translations["en"].resumeTitle {
		format = "01/02/06 15:04"
	}
	return value.Local().Format(format)
}

func (r *reader) accountCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	labels, style := r.labels, r.style
	word := func(pt, en, es string) string { return shelfText(labels, pt, en, es) }
	paintSettingsHeader(canvas, style, word("Conta FlipKin", "FlipKin account", "Cuenta FlipKin"))
	device := r.accountDevice()

	if r.settings == settingsDisconnectAccount {
		write(canvas, style.shelfHeading, margin, 342, word("Desconectar este FlipKin Reader?", "Disconnect this FlipKin Reader?", "¿Desconectar este FlipKin Reader?"), ink)
		paintSettingsText(canvas, style, word(
			"Seus livros e seu ponto de leitura ficam no FlipKin Reader. Para retomar a sincronização, conecte a mesma conta.",
			"Your books and reading position stay on the FlipKin Reader. To resume syncing, connect the same account.",
			"Tus libros y tu posición de lectura se quedan en el FlipKin Reader. Para volver a sincronizar, conecta la misma cuenta."), margin, 448, right-margin)
		if r.network != nil && r.network.connected == 0 {
			paintSettingsText(canvas, style, word(
				"Conecte-se ao Wi-Fi para desparear.",
				"Connect to Wi-Fi to unpair.",
				"Conéctate a la red Wi-Fi para desvincular."), margin, 609, right-margin)
		}
		if r.disconnectWork != nil {
			paintSettingsText(canvas, style, word("Desconectando…", "Disconnecting…", "Desconectando…"), margin, 766, right-margin)
		} else {
			centeredButton(canvas, style.ui, accountCancel, labels.cancel, pressed == accountCancel)
			centeredButton(canvas, style.action, accountConfirm, word("Desconectar", "Disconnect", "Desconectar"), pressed == accountConfirm)
		}
	} else if device.Token != "" {
		write(canvas, style.detail, margin, 233, word("Pareado", "Paired", "Emparejado"), muted)
		account := device.DisplayName
		if account == "" && deviceAccount.MatchString(device.Account) {
			account = word("Final ", "Ending in ", "Termina en ") + strings.ToUpper(device.Account[len(device.Account)-4:])
		}
		if account == "" {
			account = labels.lighting.unavailable
		}
		books := word("Sem registro", "Unavailable", "Sin registro")
		if device.BooksKnown {
			books = fmt.Sprintf("%d", device.SyncedBooks)
		}
		paintSettingsInfo(canvas, style, settingsRow(0), word("Conta", "Account", "Cuenta"), account, iconAccount)
		paintSettingsInfo(canvas, style, settingsRow(1), word("Pareado em", "Paired on", "Emparejado el"), accountDate(labels, device.PairedAt), iconClock)
		paintSettingsInfo(canvas, style, settingsRow(2), word("Livros sincronizados", "Synced books", "Libros sincronizados"), books, iconReading)
		paintSettingsInfo(canvas, style, settingsRow(3), word("Última sincronização", "Last sync", "Última sincronización"), accountDate(labels, device.LastSyncAt), iconSync)
		paintSettingsSwitch(canvas, style, accountAuto, word("Envio automático", "Automatic uploads", "Envío automático"), iconSync, r.autoSync, true, pressed)
		syncLabel := labels.controls.syncNow
		if r.settings == settingsSyncing || r.manualSync != nil {
			syncLabel = labels.syncing
			if !r.manualSyncCancelled {
				syncLabel = labels.cancel
			}
		}
		centeredButton(canvas, style.action, accountSyncButton, syncLabel, pressed == accountSyncButton)
		centeredButton(canvas, style.ui, accountDisconnect, word("Desconectar conta", "Disconnect account", "Desconectar cuenta"), pressed == accountDisconnect)
	} else {
		write(canvas, style.shelfHeading, margin, 339, word("Despareado", "Not paired", "Sin emparejar"), ink)
		detail := word("Conecte sua conta para sincronizar os livros e a leitura.", "Connect your account to sync books and reading progress.", "Conecta tu cuenta para sincronizar los libros y la lectura.")
		if r.integrationSync == nil {
			detail = labels.controls.syncUnavailable
		} else {
			if device.Revoked {
				detail = r.revokedMessage()
			}
			centeredButton(canvas, style.action, accountSyncButton, word("Conectar app", "Connect app", "Conectar aplicación"), pressed == accountSyncButton)
		}
		paintSettingsText(canvas, style, detail, margin, 450, right-margin)
	}
	if !device.Revoked || r.settingsNotice != r.revokedMessage() {
		paintSettingsText(canvas, style, r.settingsNotice, margin, 1400, right-margin)
	}
	if r.settings != settingsDisconnectAccount {
		footer(canvas, style, labels.lighting.back, pressed == footerArea)
	}
	return canvas
}

func (r *reader) touchAccount(ctx context.Context, point image.Point) error {
	device := r.accountDevice()
	switch {
	case point.In(accountAuto) && device.Token != "":
		if err := r.confirmSetting(ctx, accountAuto); err != nil {
			return err
		}
		r.settingsNotice = ""
		if err := r.setAutoSync(!r.autoSync); err != nil {
			log.Printf("salvar sincronização automática: %v", err)
			r.settingsNotice = r.labels.controls.autoSaveFailed
		}
		return r.show(ctx, false)
	case point.In(accountSyncButton) && r.integrationSync != nil:
		if r.manualSync != nil {
			if r.manualSyncCancelled {
				return nil
			}
			if err := r.confirmSetting(ctx, accountSyncButton); err != nil {
				return err
			}
			r.cancelManualSync()
			return r.show(ctx, false)
		}
		if err := r.confirmSetting(ctx, accountSyncButton); err != nil {
			return err
		}
		if r.needsPairing() {
			return r.startWingPairing(ctx)
		}
		r.captureReading()
		return r.syncFromSettings(ctx)
	case point.In(accountDisconnect) && device.Token != "" && r.manualSync == nil:
		if err := r.confirmSetting(ctx, accountDisconnect); err != nil {
			return err
		}
		return r.selectSettings(ctx, settingsDisconnectAccount, accountDisconnect)
	case point.In(footerArea):
		return r.selectSettings(ctx, settingsReady, footerArea)
	}
	return nil
}

type accountDisconnectResult struct {
	before, after pairedDevice
	remoteErr     error
	localErr      error
}

func (sync *integrationSync) disconnectAccount(ctx context.Context) accountDisconnectResult {
	result := accountDisconnectResult{before: sync.device, after: sync.device}
	release, err := sync.acquireSend(ctx)
	if err != nil {
		result.localErr = err
		return result
	}
	defer release()
	current, err := loadPairedDevice(sync.statePath)
	if err != nil || !current.samePairing(sync.device) || current.Token == "" {
		result.localErr = errors.Join(err, errDeviceStateChanged)
		return result
	}
	var response struct {
		Revoked bool `json:"revogado"`
	}
	result.remoteErr = sync.api.post(ctx, "aparelho/desparear", current.Token, struct{}{}, &response)
	if errors.Is(result.remoteErr, errDeviceToken) {
		result.remoteErr = nil
	} else if result.remoteErr == nil && !response.Revoked {
		result.remoteErr = errors.New("a API não confirmou a desconexão")
	}
	if result.remoteErr != nil {
		return result
	}
	result.localErr = sync.clearPairing(false)
	result.after = sync.device
	return result
}

func (r *reader) touchAccountDisconnect(ctx context.Context, point image.Point) error {
	if r.disconnectWork != nil {
		return nil
	}
	if point.In(accountCancel) {
		return r.selectSettings(ctx, settingsAutoSync, accountCancel)
	}
	if !point.In(accountConfirm) || r.accountDevice().Token == "" || r.manualSync != nil {
		return nil
	}
	if err := r.confirmSetting(ctx, accountConfirm); err != nil {
		return err
	}
	worker := *r.integrationSync
	if _, native := r.panel.(regionDisplay); !native {
		return r.finishAccountDisconnect(ctx, worker.disconnectAccount(ctx), true)
	}
	background, cancel := context.WithCancel(ctx)
	results := make(chan accountDisconnectResult, 1)
	r.disconnectWork, r.disconnectCancel = results, cancel
	if err := r.show(ctx, false); err != nil {
		r.cancelAccountDisconnect()
		r.disconnectWork = nil
		return err
	}
	go func() { results <- worker.disconnectAccount(background) }()
	return nil
}

func (r *reader) cancelAccountDisconnect() {
	if r.disconnectCancel != nil {
		r.disconnectCancel()
		r.disconnectCancel = nil
	}
}

func (r *reader) finishAccountDisconnect(ctx context.Context, result accountDisconnectResult, redraw bool) error {
	r.cancelAccountDisconnect()
	r.disconnectWork = nil
	if !r.accountDevice().samePairing(result.before) {
		return nil
	}
	r.integrationSync.device = result.after
	if result.after.Token == "" {
		r.integrationSync.quotaUntil = time.Time{}
		r.idleSleepCover.schedule(sleepCoverSource{})
	}
	r.settings = settingsAutoSync
	labels := r.labels
	switch {
	case errors.Is(result.remoteErr, errUpdateReader):
		return r.showUpdate(ctx, redraw)
	case result.remoteErr != nil:
		r.settingsNotice = shelfText(labels, "Pareamento mantido. Confira o Wi-Fi e tente desparear de novo.", "Still paired. Check Wi-Fi and try unpairing again.", "Sigue vinculado. Comprueba la red Wi-Fi e intenta desvincular de nuevo.")
	case result.after.Token != "":
		r.settingsNotice = shelfText(labels, "Não foi possível apagar a credencial. Tente novamente.", "Could not remove the credential. Try again.", "No se pudo borrar la credencial. Inténtalo de nuevo.")
	default:
		r.settingsNotice = shelfText(labels, "FlipKin Reader desconectado da conta FlipKin.", "FlipKin Reader disconnected from your FlipKin account.", "FlipKin Reader desconectado de la cuenta FlipKin.")
	}
	if result.localErr != nil && !errors.Is(result.localErr, context.Canceled) {
		log.Printf("desconectar conta do FlipKin Reader: %v", result.localErr)
	}
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}
