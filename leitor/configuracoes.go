package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"strings"
	"time"
)

type settingsState uint8

const (
	settingsClosed settingsState = iota
	settingsQuick
	settingsReady
	settingsNetwork
	settingsLighting
	settingsAutoSync
	settingsAbout
	settingsConfirm
	settingsRestarting
	settingsSyncing
	settingsTypography
	settingsReading
	settingsLanguage
	settingsWiFiNetworks
	settingsWiFiJoin
	settingsJump
	settingsChapters
	settingsFolds
	settingsPairing
	settingsDisconnectAccount
	settingsQuickDetails
	settingsUpdate
	settingsBookFinish
	settingsSessionIdle
	settingsQuickPending
	settingsHighlight
	settingsDictionary
	settingsShelfOrganization
	settingsCollectionName
	settingsCollectionMembers
	settingsBookSearch
	settingsFocus
	settingsRestMode
	settingsReadingNote
	settingsPositionRecovery
	settingsNotebook
	settingsReadingSuggestions
	settingsEPUBExtras
	settingsReadingReminder
	settingsReadingJournal
	settingsLibraryContentSearch
	settingsTypographyProfiles
	settingsVocabulary
	settingsPDF
)

var (
	aboutExitArea         = image.Rect(right-512, footerActionY, right, footerActionY+actionHeight)
	settingsCancelButton  = image.Rect(margin, 590, 616, 710)
	settingsConfirmButton = image.Rect(648, 590, right, 710)
	settingsNetworkArea   = settingsMenuRow(2)
	settingsLight         = settingsMenuRow(1)
	settingsAutoSyncArea  = settingsMenuRow(3)
	settingsAboutArea     = settingsMenuRow(5)
)

func settingsRow(index int) image.Rectangle {
	top := 258 + index*161
	return image.Rect(margin, top, right, top+152)
}

type controlWords struct {
	syncLibrary, syncTitle, connectionDesc, lightDesc, syncDesc, about, aboutDesc                                              string
	battery, batteryHealth, version, storage, autoLightHint                                                                    string
	wifiConnected, wifiDisconnected, wifiNeeded, connectNeeded, airplaneFirst, syncUnavailable, autoSaveFailed, wifiDisconnect string
}

var controlTranslations = map[string]controlWords{
	"pt": {
		"Sincronizar", "Conta e sincronização",
		"Gerencie o Wi-Fi e o modo avião.", "Ajuste a luz frontal e o brilho automático.",
		"Veja a conta pareada e a última sincronização.",
		"Sobre o aparelho", "Veja a bateria, a versão e as opções de reinício.",
		"Carga da bateria", "Saúde da bateria", "Versão do FlipKin Reader", "Espaço livre",
		"O brilho automático continua ativo após o ajuste manual.",
		"Conectado", "Ligado, sem conexão", "Ligue o Wi-Fi para sincronizar.",
		"Nos Ajustes, abra Conexão e conecte-se a uma rede.", "Desative o modo avião e ligue o Wi-Fi para sincronizar.",
		"Pareie o FlipKin Reader com o app FlipKin para sincronizar.", "Não foi possível salvar a sincronização automática.",
		"Desconectar da rede atual",
	},
	"en": {
		"Sync", "Account and sync",
		"Manage Wi-Fi and airplane mode.", "Adjust frontlight and automatic brightness.",
		"View your paired account and last sync.",
		"About this device", "View battery, version, and restart options.",
		"Battery charge", "Battery health", "FlipKin Reader version", "Free space",
		"Automatic brightness remains active after a manual adjustment.",
		"Connected", "On, not connected", "Turn on Wi-Fi to sync.",
		"Open Connection in Settings and connect to a network.", "Turn off airplane mode and turn on Wi-Fi to sync.",
		"Pair FlipKin Reader with the FlipKin app to sync.", "Could not save automatic sync.",
		"Disconnect from current network",
	},
	"es": {
		"Sincronizar", "Cuenta y sincronización",
		"Gestiona el Wi-Fi y el modo avión.", "Ajusta la luz frontal y el brillo automático.",
		"Consulta la cuenta del dispositivo emparejado y la última sincronización.",
		"Acerca del dispositivo", "Consulta la batería, la versión y las opciones de reinicio.",
		"Carga de la batería", "Salud de la batería", "Versión de FlipKin Reader", "Espacio libre",
		"El brillo automático sigue activo después del ajuste manual.",
		"Conectado", "Activado, sin conexión", "Activa el Wi-Fi para sincronizar.",
		"En Ajustes, abre Conexión y conéctate a una red.", "Desactiva el modo avión y activa el Wi-Fi para sincronizar.",
		"Vincula FlipKin Reader con la app FlipKin para sincronizar.", "No se pudo guardar la sincronización automática.",
		"Desconectar de la red actual",
	},
}

func (r *reader) storageText() string {
	if r.language == "en" {
		return r.deviceStorageLabel
	}
	return strings.Replace(r.deviceStorageLabel, ".", ",", 1)
}

func (r *reader) hasBatteryHealth() bool {
	return r.batteryHealth != nil && r.deviceBatteryHealth > 0 && r.deviceBatteryHealth <= 100
}

func (r *reader) aboutStorageRow() int {
	if r.hasBatteryHealth() {
		return 2
	}
	return 1
}

func (r *reader) restartArea() image.Rectangle {
	return settingsRow(r.aboutStorageRow() + 2)
}

func paintSettingsHeader(canvas *image.Gray, style *typography, title string) {
	paintMark(canvas, style)
	write(canvas, style.ui, right-measure(style.ui, title), deviceHeaderLabelY, title, ink)
	rect(canvas, image.Rect(margin, deviceHeaderRuleY, right, deviceHeaderRuleY+2), rule)
}

func (r *reader) settingsCanvas(pressed image.Rectangle) *image.Gray {
	switch r.settings {
	case settingsShelfOrganization:
		return r.shelfOrganizationCanvas()
	case settingsCollectionName:
		return r.collectionNameCanvas()
	case settingsCollectionMembers:
		return r.collectionMembersCanvas()
	case settingsPositionRecovery:
		return r.positionRecoveryCanvas(pressed)
	}
	if r.settings == settingsBookFinish {
		return r.bookFinishCanvas(pressed)
	}
	if r.settings == settingsPairing {
		return r.pairCanvas(pressed)
	}
	if r.settings == settingsAutoSync || r.settings == settingsDisconnectAccount ||
		r.settings == settingsSyncing && r.manualSyncBack == settingsAutoSync {
		return r.accountCanvas(pressed)
	}
	if r.settings == settingsDictionary {
		return r.dictionaryCanvas()
	}
	if r.settings == settingsHighlight {
		return r.highlightCanvas()
	}
	if r.settings == settingsReadingNote {
		return r.readingNoteCanvas(pressed)
	}
	if r.settings == settingsFocus {
		return r.focusCanvas(pressed)
	}
	if r.settings == settingsReadingSuggestions {
		return r.readingSuggestionsCanvas(pressed)
	}
	if r.settings == settingsEPUBExtras {
		return r.epubExtrasCanvas(pressed)
	}
	if r.settings == settingsLibraryContentSearch {
		return r.libraryContentCanvas(pressed)
	}
	if r.settings == settingsTypographyProfiles {
		return r.typographyProfilesCanvas(pressed)
	}
	if r.settings == settingsPDF {
		return r.pdfCanvas(pressed)
	}
	if r.settings == settingsVocabulary {
		return r.vocabularyCanvas(pressed)
	}
	if r.settings == settingsReadingJournal {
		return r.readingJournalCanvas(pressed)
	}
	if r.settings == settingsReadingReminder {
		return r.reminderCanvas(pressed)
	}
	if r.settings == settingsNotebook {
		return r.notebookCanvas(pressed)
	}
	if r.settings == settingsFolds {
		return r.foldsCanvas(pressed)
	}
	if r.settings == settingsChapters {
		return r.chaptersCanvas(pressed)
	}
	if r.settings == settingsBookSearch {
		return r.bookSearchCanvas(pressed)
	}
	if r.settings == settingsJump {
		return r.jumpCanvas()
	}
	if r.settings == settingsQuickDetails {
		canvas := blank()
		paintSettingsHeader(canvas, r.style, r.pairingText("Conta FlipKin", "FlipKin account", "Cuenta FlipKin"))
		write(canvas, r.style.shelfHeading, margin, 288, r.pairingText("Resultado da sincronização", "Sync result", "Resultado de la sincronización"), ink)
		message := r.accountResultText()
		if r.accountDetailsBack == settingsQuick {
			message = r.quickNotice()
		}
		for i, row := range wrap(r.style.detail, message, right-margin) {
			write(canvas, r.style.detail, margin, 384+i*55, row.text, ink)
		}
		footer(canvas, r.style, r.labels.lighting.back, pressed == footerArea)
		return canvas
	}
	if r.settings == settingsQuick || r.settings == settingsSyncing && r.syncFromQuick {
		return r.quickCanvas(pressed)
	}
	if r.settings == settingsWiFiNetworks {
		return r.wifiNetworksCanvas(pressed)
	}
	if r.settings == settingsWiFiJoin {
		return r.wifiJoinCanvas(pressed)
	}
	if r.settings == settingsTypography {
		return r.typographyCanvas(pressed)
	}
	canvas := blank()
	style, labels := r.style, r.labels
	title := labels.settingsTitle
	switch r.settings {
	case settingsLighting:
		title = labels.lighting.title
	case settingsNetwork:
		title = labels.network.title
	case settingsLanguage:
		title = r.languageWords()[0]
	case settingsReading:
		title = labels.readingControls.device
	case settingsSessionIdle:
		title = r.sessionIdleTitle()
	case settingsRestMode:
		title = r.restModeTitle()
	case settingsAbout, settingsConfirm:
		title = labels.controls.about
	}
	paintSettingsHeader(canvas, style, title)

	noticeY := 1440
	switch r.settings {
	case settingsLighting:
		r.paintLighting(canvas, pressed)
		noticeY = 842
	case settingsNetwork:
		r.paintNetwork(canvas, pressed)
		noticeY = 1105
	case settingsUpdate:
		write(canvas, style.shelfHeading, margin, 490, shelfText(labels, "Atualize o FlipKin Reader", "Update FlipKin Reader", "Actualiza FlipKin Reader"), ink)
		for i, line := range wrap(style.detail, r.updateMessage(), right-margin) {
			write(canvas, style.detail, margin, 610+i*52, line.text, ink)
		}
		footer(canvas, style, labels.lighting.back, pressed == footerArea)
	case settingsAbout:
		charge, storage := labels.lighting.unavailable, labels.lighting.unavailable
		if r.deviceBattery >= 0 && r.batteryLevel != nil {
			charge = fmt.Sprintf("%d%%", r.deviceBattery)
		}
		if r.deviceStorageLabel != "" {
			storage = r.storageText()
		}
		paintSettingsInfo(canvas, style, settingsRow(0), labels.controls.battery, charge, iconBattery)
		if r.hasBatteryHealth() {
			health := fmt.Sprintf("%d%%", r.deviceBatteryHealth)
			paintSettingsInfo(canvas, style, settingsRow(1), labels.controls.batteryHealth, health, iconBatteryHealth)
		}
		storageRow := r.aboutStorageRow()
		paintSettingsInfo(canvas, style, settingsRow(storageRow), labels.controls.storage, storage, iconStorage)
		paintSettingsInfo(canvas, style, settingsRow(storageRow+1), labels.controls.version, displayedReaderVersion(), iconVersion)
		restart := r.restartArea()
		paintSettingsEntry(canvas, style, restart, labels.restart, "", iconRestart, pressed)
		footer(canvas, style, labels.lighting.back, pressed == footerArea)
		if !r.automatic {
			centeredButton(canvas, style.ui, aboutExitArea, labels.exit, pressed == aboutExitArea)
		}
		export := settingsRow(storageRow + 3)
		paintSettingsEntry(canvas, style, export, shelfText(labels, "Exportar log", "Export log", "Exportar registro"), "", iconStorage, pressed)
		noticeY = export.Max.Y + 66
		if integration := r.oasisIntegrationNotice(); integration != "" {
			write(canvas, style.settingsDetail, margin, noticeY, integration, muted)
			noticeY += 50
		}
	case settingsConfirm:
		write(canvas, style.shelfHeading, margin, 480, labels.restartQuestion, ink)
		write(canvas, style.settingsDetail, margin, 540, r.pairingText("A leitura volta na mesma página.", "Your reading resumes on the same page.", "La lectura vuelve en la misma página."), muted)
		centeredButton(canvas, style.action, settingsCancelButton, labels.cancel, pressed == settingsCancelButton)
		primaryButton(canvas, style.action, settingsConfirmButton, labels.restartConfirm, pressed == settingsConfirmButton)
		noticeY = 859
	case settingsLanguage:
		r.paintLanguages(canvas, pressed)
		noticeY = 860
	case settingsSessionIdle:
		r.paintSessionIdle(canvas, pressed)
		noticeY = 1130
	case settingsRestMode:
		r.paintRestModes(canvas, pressed)
	case settingsReading:
		r.deviceControlsCanvas(canvas, pressed)
		noticeY = 1494
	case settingsRestarting:
		return r.restartingCanvas()
	case settingsSyncing:
		write(canvas, style.shelfHeading, margin, 284, labels.syncing, ink)
		footer(canvas, style, labels.cancel, pressed == footerArea)
		return canvas
	default:
		r.paintSettingsMenu(canvas, pressed)
		back := labels.library
		if r.reading {
			back = labels.sleepReading
		}
		footer(canvas, style, back, pressed == footerArea)
	}
	paintSettingsText(canvas, style, r.settingsNotice, margin, noticeY, right-margin)
	return canvas
}

func settingsMenuRow(index int) image.Rectangle {
	top := 196 + 152*index
	return image.Rect(margin, top, right, top+152)
}

func (r *reader) autoSyncArea() image.Rectangle { return settingsAutoSyncArea }

// Explica a indisponibilidade sem impedir que a leitura local continue.
func (r *reader) oasisIntegrationNotice() string {
	if !r.oasisIntegration || r.integrationSync != nil {
		return ""
	}
	if oasisDeviceAPI == "" {
		return r.pairingText("Pacote local. Sem sincronização com o FlipKin.", "Local package. FlipKin sync is unavailable.", "Paquete local. La sincronización con FlipKin no está disponible.")
	}
	return r.pairingText("Integração indisponível. A leitura continua local.", "Integration unavailable. Reading stays local.", "Integración no disponible. La lectura sigue siendo local.")
}

func (r *reader) aboutArea() image.Rectangle           { return settingsAboutArea }
func (r *reader) readingSettingsArea() image.Rectangle { return settingsMenuRow(0) }
func (r *reader) languageArea() image.Rectangle        { return settingsMenuRow(4) }

func (r *reader) paintSettingsMenu(canvas *image.Gray, pressed image.Rectangle) {
	labels, word := r.labels, r.pairingText
	style := r.listTypography()
	row := func(area image.Rectangle, title, detail string, icon settingsIcon) {
		paintSettingsEntry(canvas, style, area, title, ellipsis(style.settingsDetail, detail, area.Dx()-205), icon, pressed)
	}
	state := func(value bool) string { return strings.ToLower(r.settingState(true, value)) }
	reading := labels.readingControls.dark + " " + state(r.deviceOptions.Dark) + " · " + labels.readingControls.clock + " " + state(r.deviceOptions.ShowClock)
	row(r.readingSettingsArea(), word("Leitura e tela", "Reading and display", "Lectura y pantalla"), reading, iconReading)
	light := labels.lighting.unavailable
	if l := r.lighting; l != nil && l.level >= 0 {
		light = fmt.Sprintf("%s %d / %d", labels.lighting.intensity, l.level, frontlightMax)
		if l.auto >= 0 {
			light += " · " + labels.lighting.auto + " " + state(l.auto == 1)
		}
	}
	row(settingsLight, labels.lighting.title, light, iconLight)
	row(settingsNetworkArea, labels.network.title, "Wi-Fi: "+r.wifiLabel(), iconWiFi)
	account := word("Não pareado", "Not paired", "Sin emparejar")
	if device := r.accountDevice(); device.Token != "" {
		account = word("Pareado", "Paired", "Emparejado")
		if device.DisplayName != "" {
			account += word(" com ", " with ", " con ") + device.DisplayName
		}
		if device.LastSyncAt != "" {
			account += word(" · Sincronizado ", " · Synced ", " · Sincronizado ") + accountDate(labels, device.LastSyncAt)
		}
	}
	row(r.autoSyncArea(), word("Conta FlipKin", "FlipKin account", "Cuenta FlipKin"), account, iconLink)
	name := readerLanguages[0].title
	for _, language := range readerLanguages {
		if r.language == language.code {
			name = language.title
		}
	}
	row(r.languageArea(), r.languageWords()[0], name, iconLanguage)
	var about []string
	if r.batteryLevel != nil && r.deviceBattery >= 0 {
		about = append(about, fmt.Sprintf("%s %d%%", labels.controls.battery, r.deviceBattery))
	}
	if r.deviceStorageLabel != "" {
		about = append(about, r.storageText())
	}
	about = append(about, labels.controls.version+" "+displayedReaderVersion())
	row(r.aboutArea(), labels.controls.about, strings.Join(about, " · "), iconBattery)

}

func (r *reader) syncAvailable() bool {
	if r.integrationSync == nil {
		return r.testSync != nil
	}
	return r.integrationSync.device.Token != ""
}

func (r *reader) touchSettings(ctx context.Context, point image.Point) error {
	switch r.settings {
	case settingsShelfOrganization:
		return r.touchShelfOrganization(ctx, point)
	case settingsCollectionName:
		return r.touchCollectionName(ctx, point)
	case settingsCollectionMembers:
		return r.touchCollectionMembers(ctx, point)
	case settingsPositionRecovery:
		return r.touchPositionRecovery(ctx, point)
	case settingsHighlight:
		return r.touchHighlight(ctx, point)
	case settingsReadingNote:
		return r.touchReadingNote(ctx, point)
	case settingsDictionary:
		return r.touchDictionary(ctx, point)
	case settingsBookFinish:
		return r.touchBookFinish(ctx, point)
	case settingsJump:
		return r.touchJump(ctx, point)
	case settingsChapters:
		return r.touchChapters(ctx, point)
	case settingsReadingSuggestions:
		return r.touchReadingSuggestions(ctx, point)
	case settingsEPUBExtras:
		return r.touchEPUBExtras(ctx, point)
	case settingsLibraryContentSearch:
		return r.touchLibraryContentSearch(ctx, point)
	case settingsTypographyProfiles:
		return r.touchTypographyProfiles(ctx, point)
	case settingsPDF:
		return r.touchPDF(ctx, point)
	case settingsVocabulary:
		return r.touchVocabulary(ctx, point)
	case settingsReadingJournal:
		return r.touchReadingJournal(ctx, point)
	case settingsReadingReminder:
		return r.touchReminder(ctx, point)
	case settingsNotebook:
		return r.touchNotebook(ctx, point)
	case settingsFolds:
		return r.touchFolds(ctx, point)
	case settingsFocus:
		return r.touchFocus(ctx, point)
	case settingsBookSearch:
		return r.touchBookSearch(ctx, point)
	case settingsPairing:
		return r.touchReaderPairing(ctx, point)
	case settingsDisconnectAccount:
		return r.touchAccountDisconnect(ctx, point)
	case settingsQuickPending:
		if !point.In(image.Rect(0, 0, r.screenGeometry().w, quickHandle.Max.Y)) {
			r.cancelQuickProbe()
			return r.redrawArea(ctx, r.screenGeometry().strip())
		}
		return nil
	case settingsQuick:
		return r.touchQuick(ctx, point)
	case settingsQuickDetails:
		if point.In(footerArea) {
			r.settings = r.accountDetailsBack
			return r.show(ctx, false)
		}
		return nil
	case settingsTypography:
		return r.touchTypography(ctx, point)
	case settingsLanguage:
		return r.touchLanguages(ctx, point)
	case settingsSessionIdle:
		return r.touchSessionIdle(ctx, point)
	case settingsRestMode:
		return r.touchRestMode(ctx, point)
	case settingsReading:
		return r.touchDeviceControls(ctx, point)
	case settingsLighting:
		return r.touchLighting(ctx, point)
	case settingsNetwork:
		return r.touchNetwork(ctx, point)
	case settingsWiFiNetworks:
		return r.touchWiFiNetworks(ctx, point)
	case settingsWiFiJoin:
		return r.touchWiFiJoin(ctx, point)
	case settingsAutoSync:
		return r.touchAccount(ctx, point)
	case settingsAbout:
		if export := settingsRow(r.aboutStorageRow() + 3); point.In(export) {
			if err := r.confirmSetting(ctx, export); err != nil {
				return err
			}
			r.exportDiagnostics()
			return r.show(ctx, false)
		}
		if restart := r.restartArea(); point.In(restart) {
			return r.selectSettings(ctx, settingsConfirm, restart)
		}
	case settingsConfirm:
		switch {
		case point.In(settingsCancelButton):
			return r.selectSettings(ctx, settingsAbout, settingsCancelButton)
		case point.In(settingsConfirmButton):
			if err := r.confirmSetting(ctx, settingsConfirmButton); err != nil {
				return err
			}
			return r.restartFromSettings(ctx)
		}
		return nil
	case settingsSyncing:
		panel, syncArea, _, _ := r.quickActions()
		if r.syncFromQuick && (point.In(quickClose) || point.In(quickGripArea(panel)) || !point.In(panel)) {
			return r.collapseQuick(ctx)
		}
		if r.syncFromQuick && point.In(syncArea) || !r.syncFromQuick && point.In(footerArea) {
			r.cancelManualSync()
			return r.show(ctx, false)
		}
		return nil
	case settingsRestarting:
		return nil
	case settingsReady:
		switch {
		case point.In(settingsNetworkArea):
			return r.selectSettings(ctx, settingsNetwork, settingsNetworkArea)
		case point.In(settingsLight):
			return r.selectSettings(ctx, settingsLighting, settingsLight)
		case point.In(r.autoSyncArea()):
			return r.selectSettings(ctx, settingsAutoSync, r.autoSyncArea())
		case point.In(r.languageArea()):
			return r.selectSettings(ctx, settingsLanguage, r.languageArea())
		case point.In(r.readingSettingsArea()):
			return r.selectSettings(ctx, settingsReading, r.readingSettingsArea())
		case point.In(r.aboutArea()):
			return r.selectSettings(ctx, settingsAbout, r.aboutArea())
		case point.In(footerArea):
			return r.selectSettings(ctx, settingsClosed, footerArea)
		}
	}
	if r.settings != settingsReady && point.In(footerArea) {
		return r.selectSettings(ctx, settingsReady, footerArea)
	}
	return nil
}

func (r *reader) settingsFrame() settingsState {
	switch r.settings {
	case settingsQuickPending:
		return settingsClosed
	case settingsSyncing:
		if r.syncFromQuick {
			return settingsQuick
		}
		return r.manualSyncBack
	default:
		return r.settings
	}
}

// A troca de layout precisa limpar o quadro anterior. Atualizar valores no mesmo painel pode ser parcial.
func (s settingsState) needsCleanTransition() bool {
	switch s {
	case settingsQuick, settingsQuickDetails, settingsReady, settingsLighting, settingsNetwork,
		settingsWiFiNetworks, settingsWiFiJoin, settingsAutoSync, settingsAbout, settingsConfirm,
		settingsReading, settingsLanguage, settingsSessionIdle, settingsRestMode, settingsTypography:
		return true
	default:
		return false
	}
}

func (r *reader) hasSettingsBack() bool {
	switch r.settings {
	case settingsUpdate, settingsReady, settingsLighting, settingsNetwork, settingsWiFiNetworks, settingsWiFiJoin, settingsAutoSync, settingsAbout, settingsReading, settingsLanguage, settingsSessionIdle, settingsRestMode:
		return true
	default:
		return false
	}
}

func (r *reader) selectSettings(ctx context.Context, next settingsState, area image.Rectangle) error {
	r.cancelQuickProbe()
	r.cancelWiFiWork()
	if next == settingsLighting || next == settingsNetwork || next == settingsAbout {
		if err := r.confirmSetting(ctx, area); err != nil {
			return err
		}
	}
	r.settings, r.settingsNotice = next, ""
	switch next {
	case settingsReady, settingsLighting, settingsNetwork, settingsAbout:
		return r.startSettingsProbe(ctx, next)
	case settingsAutoSync:
		r.refreshAccount()
		r.refreshAccountQueue()
		return r.startSettingsProbe(ctx, next)
	case settingsDisconnectAccount:
		return r.startSettingsProbe(ctx, next)
	}
	return r.show(ctx, false)
}

type manualSyncResult struct {
	result  syncResult
	err     error
	blocked string
	client  *integrationSync
	moves   []remoteMove
}

func (r *reader) syncFromSettings(ctx context.Context) error {
	if r.manualSync != nil || !r.syncAvailable() || r.settings == settingsQuick && !r.quickSyncAvailable() {
		return nil
	}
	if r.testSync == nil && r.onlineBlock() != "" {
		return nil
	}
	_, native := r.panel.(regionDisplay)
	r.manualSyncBack = r.settings
	r.lastSyncAt = time.Now()
	r.manualSyncCancelled, r.manualSyncNotice = false, ""
	r.manualSyncProgress = syncProgress{stage: syncPreparing}
	r.manualSyncOutcome = ""
	if !native {
		r.syncFromQuick = r.settings == settingsQuick
		r.settings = settingsSyncing
		if err := r.show(ctx, false); err != nil {
			return err
		}
	}
	var library shelf
	if r.shelf != nil {
		library = *r.shelf
		library.books = append([]shelfBook(nil), r.shelf.books...)
	}
	var client *integrationSync
	if r.integrationSync != nil {
		worker := *r.integrationSync
		client = &worker
	}
	testClient := r.testSync
	labels := r.labels
	checkNetwork := r.quickSnapshot().network
	work := func(ctx context.Context, report syncReporter) manualSyncResult {
		result := manualSyncResult{client: client}
		if client != nil {
			if native {
				if checkNetwork != nil {
					checkNetwork.refresh(ctx)
				}
				result.blocked = checkNetwork.wifiBlock(labels)
			}
			if err := ctx.Err(); err != nil {
				result.err = err
			} else if result.blocked == "" {
				result.result, result.moves, result.err = client.sendManual(ctx, &library, report)
			}
		} else {
			result.result, result.err = testClient.send(ctx)
		}
		return result
	}
	if !native {
		return r.finishManualSync(ctx, work(ctx, nil), true)
	}
	background, cancel := context.WithCancel(ctx)
	results := make(chan manualSyncResult, 1)
	updates := make(chan syncProgress, 1)
	r.manualSync, r.manualSyncCancel, r.manualSyncUpdates = results, cancel, updates
	if err := r.show(ctx, false); err != nil {
		cancel()
		r.manualSync, r.manualSyncCancel, r.manualSyncUpdates = nil, nil, nil
		return err
	}
	go func() {
		results <- work(background, func(update syncProgress) {
			select {
			case <-updates:
			default:
			}
			updates <- update
		})
	}()
	return nil
}

func (r *reader) cancelManualSync() {
	if r.manualSyncCancel != nil {
		r.manualSyncCancel()
		r.manualSyncCancelled = true
	}
	if r.settings == settingsSyncing {
		r.settings, r.syncFromQuick = r.manualSyncBack, false
		r.settingsNotice = ""
	}
}

func (r *reader) finishManualSync(ctx context.Context, completed manualSyncResult, redraw bool) error {
	if r.manualSyncCancel != nil {
		r.manualSyncCancel()
	}
	r.manualSync, r.manualSyncCancel, r.manualSyncUpdates = nil, nil, nil
	if completed.client != nil {
		r.integrationSync.links = completed.client.links
		r.integrationSync.readingTotals = completed.client.readingTotals
		r.integrationSync.device = completed.client.device
		r.integrationSync.quotaUntil = completed.client.quotaUntil
		r.refreshAccount()
	}
	notebookChanged := r.settings == settingsNotebook && r.refreshNotebookAccount()
	if r.manualSyncCancelled {
		r.manualSyncCancelled = false
		if redraw && notebookChanged {
			return r.show(ctx, true)
		}
		if redraw && r.settings == settingsClosed {
			return r.redrawManualSync(ctx)
		}
		if redraw && (r.settings == settingsQuick || r.settings == settingsAutoSync) {
			r.settingsNotice = r.pairingText("Sincronização cancelada.", "Sync cancelled.", "Sincronización cancelada.")
			return r.show(ctx, false)
		}
		return nil
	}
	advanced, pending, applyErr := r.applyRemoteMoves(completed.moves)
	completed.err = errors.Join(completed.err, applyErr)
	if r.settings == settingsSyncing {
		r.settings, r.syncFromQuick = r.manualSyncBack, false
	}
	r.recordProof("sincronização manual: concluída=%t", completed.err == nil && completed.blocked == "")
	if errors.Is(completed.err, errUpdateReader) {
		r.updateRequired = true
		if r.settings == r.manualSyncBack {
			return r.showUpdate(ctx, redraw)
		}
		r.manualSyncNotice = r.updateMessage()
		return nil
	}
	noteChanged := r.refreshNoteWarning()
	result, err, blocked := completed.result, completed.err, completed.blocked
	notice := ""
	var quota *deviceQuotaError
	switch {
	case errors.Is(err, errDeviceToken):
		notice = r.revokedMessage()
	case blocked != "":
		notice = blocked
	case errors.As(err, &quota):
		notice = r.labels.syncQuotaFull
		if quota.Delay > 0 {
			minutes := int((quota.Delay + time.Minute - 1) / time.Minute)
			notice = fmt.Sprintf(r.labels.syncQuotaRetry, minutes)
		}
	case err != nil:
		if r.integrationSync == nil {
			log.Printf("sincronizar com servidor de teste: %v", err)
		} else {
			log.Printf("sincronizar com a API do aparelho: %v", err)
		}
		notice = r.labels.syncFailed
	case result.quotaNear:
		notice = r.labels.syncQuotaNear
	default:
		notice = syncReadingNotice(r.labels, result)
	}
	if err == nil && blocked == "" {
		report := captureSyncReport(result, advanced, pending)
		notice = report.text(r.labels)
		if completed.client != nil {
			if err := r.integrationSync.saveAccountSync(result.serverTime, result.bookCount, &report); err != nil {
				log.Printf("salvar histórico de sincronização: %v", err)
			}
		}
	}
	if r.settings == settingsAutoSync {
		r.refreshAccountQueue()
	}
	if redraw && notebookChanged {
		return r.show(ctx, true)
	}
	if r.settings == r.manualSyncBack {
		r.settingsNotice = notice
		if redraw {
			// No Oasis, o resultado também precisa limpar pixels da interface nativa.
			_, native := r.panel.(regionDisplay)
			return r.show(ctx, native)
		}
	} else {
		r.manualSyncNotice = notice
		switch {
		case completed.err != nil || completed.blocked != "" || result.rejected > 0:
			r.manualSyncOutcome = r.pairingText("Confira a sincronização", "Check sync result", "Revisa la sincronización")
		case result.pending > 0 || result.held > 0:
			r.manualSyncOutcome = r.pairingText("Há envios pendentes", "Some items still pending", "Hay envíos pendientes")
		case pending > 0 || (r.shelf != nil && shelfHasPendingRemote(r.shelf)):
			r.manualSyncOutcome = r.pairingText("Escolha a posição no app", "Choose position in app", "Elige la posición en la app")
		default:
			r.manualSyncOutcome = r.pairingText("Sincronização concluída", "Sync complete", "Sincronización completa")
		}
		r.manualSyncBadgeUntil = time.Now().Add(6 * time.Second)
		if redraw && (r.settings == settingsQuick || r.settings == settingsAutoSync) {
			r.settingsNotice = notice
			return r.show(ctx, false)
		}
		if redraw && r.settings == settingsClosed {
			if advanced > 0 && r.reading {
				return r.show(ctx, false)
			}
			if noteChanged && r.reading {
				if err := r.redrawArea(ctx, r.screenGeometry().status()); err != nil {
					return err
				}
			}
			return r.redrawManualSync(ctx)
		}
	}
	return nil
}

func syncReadingNotice(labels words, result syncResult) string {
	var details []string
	if result.confirmed > 0 {
		message := shelfText(labels, "%d registros sincronizados.", "%d records synced.", "%d registros sincronizados.")
		if result.confirmed == 1 {
			message = shelfText(labels, "%d registro sincronizado.", "%d record synced.", "%d registro sincronizado.")
		}
		details = append(details, fmt.Sprintf(message, result.confirmed))
	}
	if result.pending > 0 {
		message := shelfText(labels, "%d registros de leitura aguardam sincronização.", "%d reading records are waiting to sync.", "%d registros de lectura esperan sincronización.")
		if result.pending == 1 {
			message = shelfText(labels, "%d registro de leitura aguarda sincronização.", "%d reading record is waiting to sync.", "%d registro de lectura espera sincronización.")
		}
		details = append(details, fmt.Sprintf(message, result.pending))
	}
	if result.rejected > 0 {
		message := shelfText(labels, "Registros recusados pelo FlipKin: %d.", "Records rejected by FlipKin: %d.", "Registros rechazados por FlipKin: %d.")
		details = append(details, fmt.Sprintf(message, result.rejected))
	}
	if len(details) == 0 {
		return labels.syncEmpty
	}
	if result.pending > 0 && result.waitingForCard == result.pending {
		details = append(details, shelfText(labels, "Há registros à espera de uma ficha no FlipKin.", "Some records are waiting for a book entry in FlipKin.", "Hay registros pendientes de una ficha en FlipKin."))
	} else if result.pending > 0 && result.confirmed == 0 && result.rejected == 0 {
		details = append(details, shelfText(labels, "Seu progresso está salvo no FlipKin Reader.", "Your progress is saved on FlipKin Reader.", "Tu progreso está guardado en el FlipKin Reader."))
	}
	return strings.Join(details, " ")
}

func (r *reader) restartFromSettings(ctx context.Context) error {
	if err := r.saveReading(); err != nil {
		log.Printf("salvar posição antes de reiniciar: %v", err)
		r.settingsNotice = r.labels.saveFailed
		return r.show(ctx, false)
	}
	if r.restartDevice == nil {
		r.settingsNotice = r.labels.restartUnavailable
		return r.show(ctx, false)
	}
	r.settings = settingsRestarting
	if err := r.show(ctx, false); err != nil {
		return err
	}
	if err := r.restartDevice(ctx); err != nil {
		log.Printf("reiniciar aparelho: %v", err)
		r.settings = settingsConfirm
		r.settingsNotice = r.labels.restartFailed
		return r.show(ctx, false)
	}
	return nil
}

func (r *reader) openSettings(ctx context.Context) error {
	r.settings, r.settingsNotice = settingsReady, ""
	return r.startSettingsProbe(ctx, settingsReady)
}
