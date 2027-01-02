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
	accountAuto           = accountRow(3)
	accountSyncButton     = image.Rect(margin, 1050, right, 1170)
	accountPairButton     = image.Rect(margin, 560, right, 680)
	accountResultCard     = image.Rect(margin, 846, right, 1026)
	accountDisconnect     = image.Rect(840, footerActionY, right, footerActionY+actionHeight)
	accountCancel         = accountModalCancel
	accountConfirm        = accountModalConfirm
)

type accountSyncReport struct {
	Confirmed, Rejected, Pending, WaitingForCard int
	Advanced, WaitingChoice                      int
	QuotaNear                                    bool
}

func captureSyncReport(result syncResult, advanced, waitingChoice int) accountSyncReport {
	return accountSyncReport{
		Confirmed: result.confirmed, Rejected: result.rejected, Pending: result.pending,
		WaitingForCard: result.waitingForCard, Advanced: advanced, WaitingChoice: waitingChoice,
		QuotaNear: result.quotaNear,
	}
}

func (report accountSyncReport) text(labels words) string {
	message := syncReadingNotice(labels, syncResult{
		confirmed: report.Confirmed, rejected: report.Rejected, pending: report.Pending, waitingForCard: report.WaitingForCard,
	})
	if report.QuotaNear {
		message += " " + labels.syncQuotaNear
	}
	if report.Advanced > 0 {
		message += " " + fmt.Sprintf(shelfText(labels, "Posições recebidas do app: %d.", "Positions received from the app: %d.", "Posiciones recibidas de la app: %d."), report.Advanced)
	}
	if report.WaitingChoice > 0 {
		message += " " + fmt.Sprintf(shelfText(labels, "Aguardando escolha no app: %d.", "Waiting for a choice in the app: %d.", "Pendientes de decisión en la app: %d."), report.WaitingChoice)
	}
	return message
}

func accountRow(index int) image.Rectangle {
	y := 342 + index*120
	return image.Rect(margin, y, right, y+120)
}

func (r *reader) refreshAccountQueue() {
	r.accountPendingKnown = false
	client := r.integrationSync
	if client == nil || !deviceAccount.MatchString(client.device.Account) || client.queue.filename == "" {
		return
	}
	_, items, err := loadOfflineQueue(client.queue.filename, client.device.Account)
	if err == nil {
		r.accountPending, r.accountPendingKnown = len(items), true
	}
}

func (r *reader) accountResultText() string {
	if r.settingsNotice != "" {
		return r.settingsNotice
	}
	if report := r.accountDevice().LastSyncReport; report != nil {
		return report.text(r.labels)
	}
	return ""
}

func (sync *integrationSync) saveAccountSync(stamp time.Time, count *int, report *accountSyncReport) error {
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
	if !stamp.Before(previous) {
		current.LastSyncAt = stamp.UTC().Format(time.RFC3339)
		if report != nil {
			current.LastSyncReport = report
		}
		if count != nil {
			current.SyncedBooks, current.BooksKnown = *count, true
		}
	}
	if err := storePairedDevice(sync.statePath, current); err != nil {
		return err
	}
	sync.device = current
	return nil
}

func (r *reader) revokedMessage() string {
	return r.pairingText("Pareamento revogado. Pareie com a mesma conta para enviar o progresso salvo.", "Pairing revoked. Pair again with the same account to sync saved progress.", "Emparejamiento revocado. Empareja el dispositivo con la misma cuenta para enviar el progreso guardado.")
}

func (r *reader) refreshAccount() {
	if client := r.integrationSync; client != nil && client.statePath != "" {
		current, err := loadPairedDevice(client.statePath)
		if err == nil && current.DeviceID == client.device.DeviceID {
			client.device = current
		}
	}
	r.syncAutoSyncState()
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
	if client == nil || client.api == nil || client.device.Token == "" || r.accountProfileWork != nil || r.onlineBlock() != "" {
		return
	}
	if _, native := r.panel.(regionDisplay); !native {
		return
	}
	device, api := client.device, client.api
	background, cancel := context.WithTimeout(ctx, 8*time.Second)
	results := make(chan accountProfileResult, 1)
	r.accountProfileWork, r.accountProfileCancel = results, cancel
	network, labels := r.quickSnapshot().network, r.labels
	go func() {
		result := accountProfileResult{pairing: device}
		if result.err = network.verifyWiFi(background, labels); result.err == nil {
			result.err = api.post(background, "aparelho/conta", device.Token, struct{}{}, &result.profile)
		}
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
		if r.data != "" {
			client.dataDir = r.data
		}
		if err := client.clearPairing(true); err != nil {
			r.refreshAccount()
		}
		r.reloadOpenBookAnnotations()
		if err := r.clearAutoSync(); err != nil {
			log.Printf("limpar sincronização automática após revogação: %v", err)
		}
		if redraw && r.settings == settingsAutoSync {
			return r.show(ctx, true)
		}
		return nil
	}
	if errors.Is(result.err, errUpdateReader) {
		r.updateRequired = true
		if r.settings == settingsAutoSync {
			return r.showUpdate(ctx, redraw)
		}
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
		return r.redrawArea(ctx, image.Rect(margin, 204, right, 340).Union(image.Rect(margin, 1186, right, 1300)))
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

func (r *reader) unsentCompletionWarning(device pairedDevice) string {
	client := r.integrationSync
	if client == nil || device.Token == "" {
		return ""
	}
	pending, err := loadPendingCompletions(completionQueuePath(client.statePath, device))
	if err == nil && len(pending) == 0 {
		return ""
	}
	if err != nil {
		return r.pairingText(
			"Não foi possível conferir os términos. Cancele e sincronize antes de desparear.",
			"Couldn't check for unsent finishes. Cancel and sync before unpairing.",
			"No se pudieron comprobar los finales. Cancela y sincroniza antes de desemparejar.")
	}
	return r.pairingText(
		"Há términos ainda não enviados. Eles ficam no Reader e podem ser enviados ao parear a mesma conta.",
		"Some finishes haven't synced. They stay on the Reader and can be sent after pairing the same account.",
		"Hay libros terminados sin sincronizar. Se conservan en el Reader y puedes enviarlos al emparejar la misma cuenta.")
}

func (r *reader) disconnectState(pressed bool) buttonState {
	if r.updateRequired || r.manualSync != nil || r.disconnectWork != nil || r.accountDevice().Token == "" {
		return buttonDisabled
	}
	return buttonPressState(pressed)
}

func (r *reader) unpairRetainedText() string {
	return r.pairingText(
		"Livros e leituras ficam aqui. Para sincronizar, pareie com a mesma conta.",
		"Books and progress stay here. Pair with the same account to sync.",
		"Libros y lecturas quedan aquí. Para sincronizar, usa la misma cuenta.")
}

func (r *reader) unpairWarning() string {
	if r.updateRequired {
		return r.updateMessage()
	}
	return r.pairingText("Sem Wi-Fi, o acesso continua ativo no app. Revogue-o lá também.", "Without Wi-Fi, access stays active in the app. Revoke it there too.", "Sin Wi-Fi, el acceso sigue activo en la app. Revócalo allí también.")
}

func (r *reader) unpairedOfflineNotice() string {
	return r.pairingText("Reader despareado. Revogue o acesso também no app.", "Reader unpaired. Revoke access in the app too.", "Reader desemparejado. Revoca el acceso también en la app.")
}

func unpairNextTextY(nominal, previousY, rows int) int {
	if rows == 0 {
		return nominal
	}
	return max(nominal, previousY+46*(rows-1)+72)
}

func (r *reader) accountCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	labels, style := r.labels, r.style
	word := func(pt, en, es string) string { return shelfText(labels, pt, en, es) }
	paintSettingsHeader(canvas, style, word("Conta FlipKin", "FlipKin account", "Cuenta FlipKin"))
	device := r.accountDevice()
	block := r.onlineBlock()

	if r.settings == settingsDisconnectAccount {
		r.paintDisconnectAccountCanvas(canvas, pressed)
	} else if r.settings == settingsWipeLocalData {
		r.paintWipeLocalDataCanvas(canvas, pressed)
	} else if device.Token != "" {
		badge := image.Rect(margin, 204, margin+112, 316)
		rect(canvas, badge, ink)
		paintControlIcon(canvas, badge.Inset(20), iconLink, white)
		write(canvas, style.settingsDetail, 204, 236, word("Pareado com", "Paired with", "Emparejado con"), muted)
		account := device.DisplayName
		if account == "" && deviceAccount.MatchString(device.Account) {
			account = word("Final ", "Ending in ", "Termina en ") + strings.ToUpper(device.Account[len(device.Account)-4:])
		}
		if account == "" {
			account = labels.lighting.unavailable
		}
		write(canvas, style.shelfHeading, 204, 295, ellipsis(style.shelfHeading, account, right-204), ink)
		rect(canvas, image.Rect(margin, 340, right, 342), rule)

		books := word("Sem registro", "Unavailable", "Sin registro")
		if device.BooksKnown {
			books = fmt.Sprint(device.SyncedBooks)
		}
		pending := word("Sem registro", "Unavailable", "Sin registro")
		if r.accountPendingKnown {
			pending = fmt.Sprintf(word("%d registros", "%d records", "%d registros"), r.accountPending)
			if r.accountPending == 1 {
				pending = word("1 registro", "1 record", "1 registro")
			}
		}
		paintSettingsInfo(canvas, style, accountRow(0), word("Última sincronização", "Last sync", "Última sincronización"), accountDate(labels, device.LastSyncAt), iconClock)
		paintSettingsInfo(canvas, style, accountRow(1), word("Livros sincronizados", "Synced books", "Libros sincronizados"), books, iconReading)
		paintSettingsInfo(canvas, style, accountRow(2), word("Aguardando envio", "Waiting to upload", "En espera de envío"), pending, iconAccount)
		paintSettingsSwitch(canvas, style, accountAuto, word("Envio automático", "Automatic uploads", "Envío automático"), iconSync, r.autoSyncAuthorized(), validAutoSyncPairing(device), pressed)

		roundedAction(canvas, accountResultCard, 8, rule)
		roundedAction(canvas, accountResultCard.Inset(2), 6, white)
		write(canvas, style.groupLabel, 88, 883, word("RESULTADO", "RESULT", "RESULTADO"), muted)
		result := r.accountResultText()
		syncLabel := labels.controls.syncLibrary
		if r.settings == settingsSyncing || r.manualSync != nil {
			result = labels.syncing
			syncLabel = labels.cancel
			if r.manualSyncCancelled {
				result = word("Cancelando…", "Cancelling…", "Cancelando…")
				syncLabel = result
			}
		}
		if result == "" {
			result = word("Ainda não há resultado de sincronização.", "No sync result yet.", "Aún no hay un resultado de sincronización.")
		}
		rows := wrap(style.settingsDetail, result, 1088)
		if len(rows) > 3 {
			details := word("Detalhes", "Details", "Detalles")
			write(canvas, style.settingsDetail, right-24-measure(style.settingsDetail, details), 883, details, ink)
		}
		for i, row := range rows[:min(3, len(rows))] {
			text := row.text
			if i == 2 && len(rows) > 3 {
				text = ellipsis(style.settingsDetail, text+"…", 1088)
			}
			write(canvas, style.settingsDetail, 88, 924+i*42, text, ink)
		}
		syncState := r.onlineActionState(pressed == accountSyncButton)
		if r.manualSync != nil {
			syncState = buttonPressState(pressed == accountSyncButton)
			if r.manualSyncCancelled {
				syncState = buttonDisabled
			}
		}
		primaryButtonState(canvas, style.action, accountSyncButton, syncLabel, syncState)
		hint := word("Envia sua leitura e busca o progresso salvo no app.", "Uploads your reading and checks the progress saved in the app.", "Envía tu lectura y busca el progreso guardado en la app.")
		if block != "" {
			hint = block
		}
		if date, err := time.Parse(time.RFC3339, device.PairedAt); err == nil && block == "" {
			format := word("02/01/2006", "01/02/2006", "02/01/2006")
			hint += " " + fmt.Sprintf(word("Pareado desde %s.", "Paired since %s.", "Emparejado desde %s."), date.Local().Format(format))
		}
		for i, row := range wrap(style.settingsDetail, hint, right-margin) {
			write(canvas, style.settingsDetail, margin, 1216+i*42, row.text, muted)
		}
		disconnectState := r.disconnectState(pressed == accountDisconnect)
		centeredButtonState(canvas, style.ui, accountDisconnect, word("Desparear", "Unpair", "Desemparejar"), disconnectState)
	} else {
		badge := image.Rect(margin, 204, margin+112, 316)
		rect(canvas, badge, ink)
		rect(canvas, badge.Inset(3), white)
		paintControlIcon(canvas, badge.Inset(20), iconLink, ink)
		write(canvas, style.settingsDetail, 204, 236, word("Este aparelho", "This device", "Este dispositivo"), muted)
		write(canvas, style.shelfHeading, 204, 295, word("Não pareado", "Not paired", "Sin emparejar"), ink)
		rect(canvas, image.Rect(margin, 340, right, 342), rule)
		detail := word("Continue lendo. Pareie com o FlipKin para sincronizar e atualizar seu pet.", "Keep reading. Pair with FlipKin to sync and update your pet.", "Sigue leyendo. Vincula con FlipKin para sincronizar y actualizar a tu mascota.")
		if r.integrationSync == nil {
			detail = labels.controls.syncUnavailable
		} else if device.Revoked {
			detail = r.revokedMessage()
		}
		paintSettingsText(canvas, style, detail, margin, 411, right-margin)
		nextY := 580
		if r.integrationSync != nil {
			pairState := r.onlineActionState(pressed == accountPairButton)
			if r.wipeIncomplete || r.hasPendingWipe() {
				pairState = buttonDisabled
			}
			primaryButtonState(canvas, style.action, accountPairButton, word("Parear com o app", "Pair with app", "Emparejar con la app"), pairState)
			nextY = accountPairButton.Max.Y + 48
		}
		if r.canOpenLocalWipe() {
			wipeArea := accountWipeButton
			if r.integrationSync == nil {
				wipeArea = accountPairButton
			}
			centeredButton(canvas, style.action, wipeArea, word("Apagar anotações e leituras deste Reader", "Delete notes and reading data from this Reader", "Borrar anotaciones y lecturas de este Reader"), pressed == wipeArea)
			nextY = wipeArea.Max.Y + 44
		}
		if r.accountDataCleaned && r.settingsNotice != "" {
			nextY = paintCompletedNoticeCard(canvas, style, nextY, word("CONCLUÍDO", "DONE", "COMPLETADO"), r.settingsNotice) + 38
		} else if r.wipeIncomplete {
			nextY = paintAlertBox(canvas, style, nextY, r.wipeIncompleteNoticeText(), 3) + 28
		} else if r.canOpenLocalWipe() {
			hint := word(
				"Vai vender ou emprestar este Reader? Apague antes os grifos, notas e histórico salvos no aparelho.",
				"Selling or lending this Reader? First delete the highlights, notes, and reading history saved on the device.",
				"¿Vas a vender o prestar este Reader? Borra antes los subrayados, notas e historial guardados en el dispositivo.",
			)
			hintLines := clippedLinesMax(style.settingsDetail, hint, right-margin, 3)
			for i, line := range hintLines {
				write(canvas, style.settingsDetail, margin, nextY+22+i*42, line, muted)
			}
			nextY += 22 + len(hintLines)*42 + 34
		}
		if r.integrationSync != nil && block != "" {
			rows := paintSettingsTextMax(canvas, style, block, margin, nextY+22, right-margin, 2)
			nextY += 22 + 52*rows + 16
		}
		if r.settingsNotice != "" && r.settingsNotice != detail && r.settingsNotice != block && !r.accountDataCleaned &&
			(!r.wipeIncomplete || r.settingsNotice != r.wipeIncompleteNoticeText()) {
			paintSettingsText(canvas, style, r.settingsNotice, margin, nextY+22, right-margin)
		}
	}
	if r.settings != settingsDisconnectAccount && r.settings != settingsWipeLocalData {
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
		if err := r.setAutoSync(!r.autoSyncAuthorized()); err != nil {
			log.Printf("salvar sincronização automática: %v", err)
			r.settingsNotice = r.labels.controls.autoSaveFailed
		}
		return r.show(ctx, false)
	case point.In(accountPairButton) && r.needsPairing():
		if r.hasPendingWipe() {
			r.wipeIncomplete = true
			r.settingsNotice = r.wipeIncompleteNoticeText()
			return r.show(ctx, false)
		}
		if r.onlineBlock() != "" {
			return nil
		}
		if err := r.confirmSetting(ctx, accountPairButton); err != nil {
			return err
		}
		return r.startReaderPairing(ctx)
	case point.In(accountResultCard) && device.Token != "" && r.accountResultText() != "":
		r.accountDetailsBack = settingsAutoSync
		r.settings = settingsQuickDetails
		return r.show(ctx, false)
	case point.In(accountSyncButton) && r.integrationSync != nil && device.Token != "":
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
		if r.onlineBlock() != "" {
			return nil
		}
		if err := r.confirmSetting(ctx, accountSyncButton); err != nil {
			return err
		}
		r.captureReading()
		return r.syncFromSettings(ctx)
	case point.In(accountWipeButton) && r.integrationSync != nil && r.canOpenLocalWipe(),
		point.In(accountPairButton) && r.integrationSync == nil && r.canOpenLocalWipe():
		return r.openWipeLocalData(ctx)
	case point.In(accountDisconnect) && r.disconnectState(false) != buttonDisabled:
		if err := r.confirmSetting(ctx, accountDisconnect); err != nil {
			return err
		}
		return r.openDisconnectAccount(ctx)
	case point.In(footerArea):
		return r.selectSettings(ctx, settingsReady, footerArea)
	}
	return nil
}

type accountDisconnectResult struct {
	before, after pairedDevice
	remoteErr     error
	localErr      error
	wipeData      bool
	wiped         bool
	wipeErr       error
}

func (sync *integrationSync) disconnectAccount(ctx context.Context) accountDisconnectResult {
	return sync.disconnectWithNetwork(ctx, nil)
}

// Só a falta de Wi-Fi antes do pedido permite desparear apenas no Reader.
// Uma recusa do servidor ou falha durante a requisição mantém o pareamento.
func (sync *integrationSync) disconnectWithNetwork(ctx context.Context, wifiErr error) accountDisconnectResult {
	return sync.disconnectAndMaybeWipe(ctx, wifiErr, false, "")
}

func (sync *integrationSync) disconnectAndMaybeWipe(ctx context.Context, wifiErr error, wipeData bool, dataDir string, protectedPaths ...string) accountDisconnectResult {
	result := accountDisconnectResult{before: sync.device, after: sync.device, remoteErr: wifiErr, wipeData: wipeData}
	if wifiErr != nil && !errors.Is(wifiErr, errWiFiNotConfirmed) {
		return result
	}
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
	if err := ctx.Err(); err != nil {
		result.localErr = err
		return result
	}
	if wifiErr == nil {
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
	}
	if wipeData {
		if err := writePendingWipeMarkerForDevice(dataDir, sync.statePath, current); err != nil {
			_ = removePendingWipeMarkers(dataDir, sync.statePath)
			result.localErr = err
			return result
		}
		result.localErr = sync.clearPairingSkippingAnnotations(false, true)
		if result.localErr != nil && sync.device.Token != "" {
			_ = removePendingWipeMarkers(dataDir, sync.statePath)
		}
	} else {
		if dataDir != "" {
			sync.dataDir = dataDir
		}
		result.localErr = sync.clearPairing(false)
	}
	result.after = sync.device
	if wipeData && result.after.Token == "" {
		result.wipeErr = wipeDeviceReadingDataWithoutNewMarker(dataDir, sync.statePath, protectedPaths...)
		result.wiped = result.wipeErr == nil
	}
	return result
}

func (r *reader) touchAccountDisconnect(ctx context.Context, point image.Point) error {
	if r.disconnectWork != nil {
		return nil
	}
	if point.In(accountUnpairKeepCard) {
		if r.unpairWipeData {
			r.unpairWipeData = false
			return r.show(ctx, false)
		}
		return nil
	}
	if point.In(accountUnpairWipeCard) {
		if !r.unpairWipeData {
			r.unpairWipeData = true
			r.wipePending = r.flushAndCountPendingUploads()
			return r.show(ctx, false)
		}
		return nil
	}
	if point.In(accountCancel) {
		return r.selectSettings(ctx, settingsAutoSync, accountCancel)
	}
	if !point.In(accountConfirm) || r.disconnectState(false) == buttonDisabled {
		return nil
	}
	if err := r.confirmSetting(ctx, accountConfirm); err != nil {
		return err
	}
	wipeData := r.unpairWipeData
	if wipeData {
		hadWarning := r.wipePending.hasWarning()
		latest := r.flushAndCountPendingUploads()
		if latest.count > r.wipePending.count || (!hadWarning && latest.hasWarning()) {
			r.wipePending = latest
			return r.show(ctx, false)
		}
		r.wipePending = latest
	}
	dataDir := r.data
	protectedPaths := r.protectedBookPaths()
	worker := *r.integrationSync
	if _, native := r.panel.(regionDisplay); !native {
		var wifiErr error
		if r.network.wifiBlock(r.labels) != "" {
			wifiErr = errWiFiNotConfirmed
		}
		return r.finishAccountDisconnect(ctx, worker.disconnectAndMaybeWipe(ctx, wifiErr, wipeData, dataDir, protectedPaths...), true)
	}
	background, cancel := context.WithCancel(ctx)
	results := make(chan accountDisconnectResult, 1)
	r.disconnectWork, r.disconnectCancel = results, cancel
	if err := r.show(ctx, false); err != nil {
		r.cancelAccountDisconnect()
		r.disconnectWork = nil
		return err
	}
	network, labels := r.quickSnapshot().network, r.labels
	go func() {
		results <- worker.disconnectAndMaybeWipe(background, network.verifyWiFi(background, labels), wipeData, dataDir, protectedPaths...)
	}()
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
		r.integrationSync.links = editionLinks{}
		r.integrationSync.readingTotals = nil
		r.idleSleepCover.schedule(sleepCoverSource{})
		if err := r.clearAutoSync(); err != nil {
			log.Printf("limpar sincronização automática ao desparear: %v", err)
		}
		if result.wipeData {
			r.resetInMemoryReadingData()
			r.wipeIncomplete = result.wipeErr != nil
		} else {
			r.reloadOpenBookAnnotations()
		}
	}
	r.settings = settingsAutoSync
	r.accountDataCleaned = false
	labels := r.labels
	switch {
	case errors.Is(result.remoteErr, errUpdateReader):
		return r.showUpdate(ctx, redraw)
	case result.remoteErr != nil && !errors.Is(result.remoteErr, errWiFiNotConfirmed):
		r.settingsNotice = shelfText(labels, "Pareamento mantido. Confira o Wi-Fi e tente desparear de novo.", "Still paired. Check Wi-Fi and try unpairing again.", "Sigue emparejado. Comprueba la red Wi-Fi e intenta desemparejar de nuevo.")
	case result.after.Token != "":
		if errors.Is(result.localErr, errDeviceStateChanged) {
			r.refreshAccount()
		}
		r.settingsNotice = shelfText(labels, "Não foi possível desparear agora. Verifique o armazenamento e tente novamente.", "Could not unpair right now. Check storage and try again.", "No se pudo desemparejar ahora. Revisa el almacenamiento e inténtalo de nuevo.")
	case result.wipeData && result.wipeErr != nil:
		r.settingsNotice = shelfText(labels, "Reader despareado, mas não foi possível apagar todos os dados locais. Use o botão acima para tentar de novo.", "Reader unpaired, but could not delete all local data. Use the button above to try again.", "Reader desemparejado, pero no se pudieron borrar todos los datos locales. Usa el botón de arriba para intentarlo de nuevo.")
	case result.wiped && errors.Is(result.remoteErr, errWiFiNotConfirmed):
		r.accountDataCleaned = true
		r.settingsNotice = shelfText(labels, "Dados de leitura apagados deste Reader. Os livros continuam na biblioteca. Revogue o acesso também no app.", "Reading data deleted from this Reader. Your books remain in the library. Revoke access in the app too.", "Datos de lectura borrados de este Reader. Los libros continúan en la biblioteca. Revoca el acceso también en la app.")
	case result.wiped:
		r.accountDataCleaned = true
		r.settingsNotice = r.wipeCleanedNoticeText()
	case errors.Is(result.remoteErr, errWiFiNotConfirmed):
		r.settingsNotice = r.unpairedOfflineNotice()
	default:
		r.settingsNotice = shelfText(labels, "FlipKin Reader despareado da conta FlipKin.", "FlipKin Reader unpaired from your FlipKin account.", "FlipKin Reader desemparejado de la cuenta FlipKin.")
	}
	if result.localErr != nil && !errors.Is(result.localErr, context.Canceled) {
		log.Printf("desconectar conta do FlipKin Reader: %v", result.localErr)
	}
	if result.wipeErr != nil {
		log.Printf("limpar dados locais ao desparear o FlipKin Reader: %v", result.wipeErr)
	}
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}
