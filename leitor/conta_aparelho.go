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
	accountCancelSync     = image.Rect(376, 1210, 888, 1330)
	accountDisconnect     = image.Rect(840, footerActionY, right, footerActionY+actionHeight)
	accountCancel         = image.Rect(margin, 918, width/2-12, 1038)
	accountConfirm        = image.Rect(width/2+12, 918, right, 1038)
)

type accountSyncReport struct {
	Confirmed, Rejected, Pending, WaitingForCard int
	Held                                         int
	Advanced, WaitingChoice                      int
	QuotaNear                                    bool
}

func captureSyncReport(result syncResult, advanced, waitingChoice int) accountSyncReport {
	return accountSyncReport{
		Confirmed: result.confirmed, Rejected: result.rejected, Pending: result.pending,
		WaitingForCard: result.waitingForCard, Held: result.held, Advanced: advanced, WaitingChoice: waitingChoice,
		QuotaNear: result.quotaNear,
	}
}

func (report accountSyncReport) text(labels words) string {
	message := syncReadingNotice(labels, syncResult{
		confirmed: report.Confirmed, rejected: report.Rejected, pending: report.Pending, waitingForCard: report.WaitingForCard,
	})
	if report.Held > 0 {
		held := shelfText(labels, "%d atualizações ficaram no Reader porque ele não identificou os livros.", "%d updates stayed on the Reader because it could not identify the books.", "%d actualizaciones quedaron en el Reader porque no pudo identificar los libros.")
		if report.Held == 1 {
			held = shelfText(labels, "%d atualização ficou no Reader porque ele não identificou o livro.", "%d update stayed on the Reader because it could not identify the book.", "%d actualización quedó en el Reader porque no pudo identificar el libro.")
		}
		held = fmt.Sprintf(held, report.Held)
		if report.Confirmed+report.Rejected+report.Pending == 0 {
			message = held
		} else {
			message += " " + held
		}
	}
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
	queue, items, err := loadOfflineQueue(client.queue.filename, client.device.Account)
	if err == nil {
		r.accountPending, r.accountPendingReview, r.accountPendingKnown = len(items), 0, true
		for _, item := range items {
			if !queue.EPUB[item.sequence] {
				r.accountPendingReview++
			}
		}
	}
}

func (r *reader) accountQueueText() (title, detail string) {
	word := r.pairingText
	switch {
	case !r.accountPendingKnown:
		return word("Envios pendentes: indisponível", "Pending uploads unavailable", "Envíos pendientes no disponibles"), ""
	case r.accountPending == 0:
		return word("Nada para enviar", "Nothing to upload", "Nada por enviar"), ""
	case r.accountPending == 1:
		title = word("1 atualização de leitura pendente", "1 reading update pending", "1 actualización de lectura pendiente")
	default:
		title = fmt.Sprintf(word("%d atualizações de leitura pendentes", "%d reading updates pending", "%d actualizaciones de lectura pendientes"), r.accountPending)
	}
	switch {
	case r.accountPendingReview == r.accountPending:
		detail = word("Ao sincronizar, o Reader vai conferir os arquivos.", "The Reader will check the files when you sync.", "El Reader revisará los archivos al sincronizar.")
	case r.accountPendingReview > 0:
		detail = fmt.Sprintf(word("Prontas para enviar: %d. O Reader vai conferir as outras %d.", "Ready to upload: %d. The Reader will check the other %d.", "Listas para enviar: %d. El Reader revisará las otras %d."),
			r.accountPending-r.accountPendingReview, r.accountPendingReview)
	}
	return title, detail
}

func (r *reader) accountResultText() string {
	if r.settingsNotice != "" {
		return r.settingsNotice
	}
	if r.manualSyncNotice != "" {
		return r.manualSyncNotice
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
		if err := client.clearPairing(true); err != nil {
			r.refreshAccount()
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
		"Há términos ainda não enviados. Ao desparear, eles ficam só no Reader. Cancele para sincronizar primeiro.",
		"Some finishes haven't synced. Unpairing keeps them on the Reader. Cancel to sync first.",
		"Hay libros terminados sin sincronizar. Al desemparejar, solo quedan en el Reader. Cancela para sincronizar primero.")
}

func (r *reader) accountCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	labels, style := r.labels, r.style
	word := func(pt, en, es string) string { return shelfText(labels, pt, en, es) }
	paintSettingsHeader(canvas, style, word("Conta FlipKin", "FlipKin account", "Cuenta FlipKin"))
	device := r.accountDevice()
	block := r.onlineBlock()

	if r.settings == settingsDisconnectAccount {
		write(canvas, style.shelfHeading, margin, 342, word("Desparear este FlipKin Reader?", "Unpair this FlipKin Reader?", "¿Desemparejar este FlipKin Reader?"), ink)
		paintSettingsText(canvas, style, word(
			"Seus livros e seu ponto de leitura ficam no FlipKin Reader. Para retomar a sincronização, pareie com a mesma conta.",
			"Your books and reading position stay on the FlipKin Reader. To resume syncing, pair with the same account.",
			"Tus libros y tu posición de lectura se quedan en el FlipKin Reader. Para volver a sincronizar, empareja el dispositivo con la misma cuenta."), margin, 448, right-margin)
		paintSettingsText(canvas, style, block, margin, 609, right-margin)
		paintSettingsText(canvas, style, r.unsentCompletionWarning(device), margin, 703, right-margin)
		if r.disconnectWork != nil {
			paintSettingsText(canvas, style, word("Despareando…", "Unpairing…", "Desemparejando…"), margin, 972, right-margin)
		} else {
			centeredButton(canvas, style.ui, accountCancel, labels.cancel, pressed == accountCancel)
			primaryButtonState(canvas, style.action, accountConfirm, word("Desparear", "Unpair", "Desemparejar"), r.onlineActionState(pressed == accountConfirm))
		}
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
		paintSettingsInfo(canvas, style, accountRow(0), word("Última sincronização", "Last sync", "Última sincronización"), accountDate(labels, device.LastSyncAt), iconClock)
		paintSettingsInfo(canvas, style, accountRow(1), word("Livros na estante do app", "Books in the app library", "Libros en la biblioteca de la app"), books, iconReading)
		queueRow := accountRow(2)
		queueTitle, queueDetail := r.accountQueueText()
		x := paintSettingsRowIcon(canvas, queueRow, iconStorage, ink)
		baseline := centeredBaseline(style.ui, queueRow)
		if queueDetail != "" {
			baseline = queueRow.Min.Y + 48
			write(canvas, style.settingsDetail, x, queueRow.Min.Y+91, queueDetail, muted)
		}
		write(canvas, style.ui, x, baseline, queueTitle, ink)
		paintSettingsRowRule(canvas, queueRow)
		paintSettingsSwitch(canvas, style, accountAuto, word("Envio automático", "Automatic uploads", "Envío automático"), iconSync, r.autoSyncEnabled(), autoSyncPairingAvailable(device), pressed)

		roundedAction(canvas, accountResultCard, 8, rule)
		roundedAction(canvas, accountResultCard.Inset(2), 6, white)
		cardTitle := word("ÚLTIMO RESULTADO", "LAST RESULT", "ÚLTIMO RESULTADO")
		result := r.accountResultText()
		syncLabel := labels.controls.syncLibrary
		if r.settings == settingsSyncing || r.manualSync != nil {
			cardTitle = word("SINCRONIZAÇÃO", "SYNC PROGRESS", "SINCRONIZACIÓN")
			result = r.syncProgressText()
			if r.manualSyncCancelled {
				result = word("Cancelando…", "Cancelling…", "Cancelando…")
			}
		}
		if result == "" {
			result = word("Ainda não há resultado de sincronização.", "No sync result yet.", "Aún no hay un resultado de sincronización.")
		}
		write(canvas, style.groupLabel, 88, 883, cardTitle, muted)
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
		if r.manualSync != nil && !r.manualSyncCancelled {
			r.paintSyncProgress(canvas, image.Rect(88, 944, right-24, 956))
			hint := word("Pode voltar à biblioteca. A sincronização continua.", "You can return to the library. Sync will continue.", "Puedes volver a la biblioteca. La sincronización continúa.")
			if r.reading {
				hint = word("Pode voltar a ler. A sincronização continua.", "You can keep reading. Sync will continue.", "Puedes seguir leyendo. La sincronización continúa.")
			} else if r.shelf == nil {
				hint = word("Pode voltar ao início. A sincronização continua.", "You can return home. Sync will continue.", "Puedes volver al inicio. La sincronización continúa.")
			}
			write(canvas, style.settingsDetail, 88, 997, hint, muted)
		}
		syncState := r.onlineActionState(pressed == accountSyncButton)
		if r.manualSync != nil {
			syncState = buttonPressState(pressed == accountSyncButton)
			syncLabel = word("Voltar à biblioteca", "Back to library", "Volver a la biblioteca")
			if r.reading {
				syncLabel = word("Voltar à leitura", "Back to reading", "Volver a la lectura")
			} else if r.shelf == nil {
				syncLabel = word("Voltar ao início", "Back to home", "Volver al inicio")
			}
			cancel := word("Cancelar envio", "Cancel sync", "Cancelar envío")
			cancelState := buttonPressState(pressed == accountCancelSync)
			if r.manualSyncCancelled {
				cancel, cancelState = result, buttonDisabled
			}
			centeredButtonState(canvas, style.ui, accountCancelSync, cancel, cancelState)
		}
		primaryButtonState(canvas, style.action, accountSyncButton, syncLabel, syncState)
		hint := word("Envia notas, citações e progresso. Atualiza os livros do app.", "Sends notes, quotes and progress. Updates books from the app.", "Envía notas, citas y progreso. Actualiza los libros de la app.")
		if block != "" {
			hint = block
		}
		if date, err := time.Parse(time.RFC3339, device.PairedAt); err == nil && block == "" {
			format := word("02/01/2006", "01/02/2006", "02/01/2006")
			hint += " " + fmt.Sprintf(word("Pareado desde %s.", "Paired since %s.", "Emparejado desde %s."), date.Local().Format(format))
		}
		if r.manualSync == nil {
			for i, row := range wrap(style.settingsDetail, hint, right-margin) {
				write(canvas, style.settingsDetail, margin, 1216+i*42, row.text, muted)
			}
		}
		if r.manualSync == nil {
			centeredButtonState(canvas, style.ui, accountDisconnect, word("Desparear", "Unpair", "Desemparejar"), r.onlineActionState(pressed == accountDisconnect))
		}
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
		} else {
			if device.Revoked {
				detail = r.revokedMessage()
			}
			primaryButtonState(canvas, style.action, accountPairButton, word("Parear com o app", "Pair with app", "Emparejar con la app"), r.onlineActionState(pressed == accountPairButton))
			paintSettingsText(canvas, style, block, margin, 744, right-margin)
		}
		paintSettingsText(canvas, style, detail, margin, 411, right-margin)
		if r.settingsNotice != detail && r.settingsNotice != block {
			y := 744
			if block != "" {
				y += 52 * len(clippedLines(style.detail, block, right-margin))
			}
			paintSettingsText(canvas, style, r.settingsNotice, margin, y, right-margin)
		}
	}
	if r.settings != settingsDisconnectAccount {
		back := labels.lighting.back
		if r.manualSync != nil {
			back = labels.settingsTitle
		}
		footer(canvas, style, back, pressed == footerArea)
	}
	return canvas
}

func (r *reader) touchAccount(ctx context.Context, point image.Point) error {
	device := r.accountDevice()
	switch {
	case point.In(accountAuto) && autoSyncPairingAvailable(device):
		if err := r.confirmSetting(ctx, accountAuto); err != nil {
			return err
		}
		r.settingsNotice = ""
		if err := r.setAutoSync(!r.autoSyncEnabled()); err != nil {
			log.Printf("salvar sincronização automática: %v", err)
			r.settingsNotice = r.labels.controls.autoSaveFailed
		}
		return r.show(ctx, false)
	case point.In(accountPairButton) && r.needsPairing() && r.onlineBlock() == "":
		if err := r.confirmSetting(ctx, accountPairButton); err != nil {
			return err
		}
		return r.startReaderPairing(ctx)
	case point.In(accountResultCard) && device.Token != "" && r.manualSync == nil && r.accountResultText() != "":
		r.accountDetailsBack = settingsAutoSync
		r.settings = settingsQuickDetails
		return r.show(ctx, false)
	case point.In(accountCancelSync) && r.manualSync != nil && !r.manualSyncCancelled:
		if err := r.confirmSetting(ctx, accountCancelSync); err != nil {
			return err
		}
		r.cancelManualSync()
		return r.show(ctx, false)
	case point.In(accountSyncButton) && r.manualSync != nil:
		return r.selectSettings(ctx, settingsClosed, accountSyncButton)
	case point.In(accountSyncButton) && r.integrationSync != nil && device.Token != "":
		if r.onlineBlock() != "" {
			return nil
		}
		if err := r.confirmSetting(ctx, accountSyncButton); err != nil {
			return err
		}
		r.captureReading()
		return r.syncFromSettings(ctx)
	case point.In(accountDisconnect) && device.Token != "" && r.manualSync == nil && r.onlineBlock() == "":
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
	if !point.In(accountConfirm) || r.accountDevice().Token == "" || r.manualSync != nil || r.onlineBlock() != "" {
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
	network, labels := r.quickSnapshot().network, r.labels
	go func() {
		if err := network.verifyWiFi(background, labels); err != nil {
			results <- accountDisconnectResult{before: worker.device, after: worker.device, remoteErr: err}
			return
		}
		results <- worker.disconnectAccount(background)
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
		r.idleSleepCover.schedule(sleepCoverSource{})
	}
	r.settings = settingsAutoSync
	labels := r.labels
	switch {
	case errors.Is(result.remoteErr, errUpdateReader):
		return r.showUpdate(ctx, redraw)
	case result.remoteErr != nil:
		r.settingsNotice = shelfText(labels, "Pareamento mantido. Confira o Wi-Fi e tente desparear de novo.", "Still paired. Check Wi-Fi and try unpairing again.", "Sigue emparejado. Comprueba la red Wi-Fi e intenta desemparejar de nuevo.")
	case result.after.Token != "":
		r.settingsNotice = shelfText(labels, "Não foi possível apagar a credencial. Tente novamente.", "Could not remove the credential. Try again.", "No se pudo borrar la credencial. Inténtalo de nuevo.")
	default:
		r.settingsNotice = shelfText(labels, "FlipKin Reader despareado da conta FlipKin.", "FlipKin Reader unpaired from your FlipKin account.", "FlipKin Reader desemparejado de la cuenta FlipKin.")
	}
	if result.localErr != nil && !errors.Is(result.localErr, context.Canceled) {
		log.Printf("desconectar conta do FlipKin Reader: %v", result.localErr)
	}
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}
