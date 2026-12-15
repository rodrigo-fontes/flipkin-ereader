package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"time"
)

type settingsState uint8

const (
	settingsClosed settingsState = iota
	settingsQuick
	settingsReady
	settingsNetwork
	settingsLighting
	settingsBluetooth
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
)

var (
	settingsCancelButton    = image.Rect(margin, 605, 510, 727)
	settingsConfirmButton   = image.Rect(542, 605, right, 727)
	settingsNetworkArea     = settingsRow(0)
	settingsLight           = settingsRow(1)
	settingsBluetoothArea   = settingsRow(2)
	settingsAutoSyncArea    = settingsRow(3)
	settingsAboutArea       = settingsRow(4)
	settingsAutoSwitch      = settingsRow(0)
	settingsBluetoothSwitch = settingsRow(0)
	settingsBluetoothPair   = settingsRow(1)
)

func settingsRow(index int) image.Rectangle {
	top := 258 + index*161
	return image.Rect(margin, top, right, top+152)
}

type controlWords struct {
	syncNow, syncTitle, connectionDesc, lightDesc, bluetoothDesc, syncDesc, about, aboutDesc                                                     string
	bluetooth, battery, batteryHealth, version, storage, autoSync, autoSyncDesc, manualHint, autoLightHint                                       string
	wifiConnected, wifiDisconnected, wifiNeeded, connectNeeded, airplaneFirst, syncUnavailable, autoSaveFailed, networkSetupHint, wifiDisconnect string
}

var controlTranslations = map[string]controlWords{
	"pt": {
		"Sincronizar agora", "Sincronização",
		"Gerencie o Wi-Fi e o modo avião.", "Ajuste a luz frontal e o brilho automático.",
		"Controle os acessórios sem fio.", "Controle o envio automático do progresso.",
		"Sobre o aparelho", "Veja a bateria, a versão e as opções de reinício.",
		"Bluetooth", "Carga da bateria", "Saúde da bateria", "Versão do Wing", "Espaço livre", "Sincronização automática",
		"Após 30 minutos em descanso, o Wing envia o progresso pendente ao FlipKin.",
		"Com essa opção desligada, você ainda pode usar Sincronizar agora nos Ajustes rápidos.",
		"O brilho automático continua ativo após o ajuste manual.",
		"Conectado", "Ligado, sem conexão", "Ligue o Wi-Fi para sincronizar.",
		"Abra Conectividade nas Configurações e conecte-se a uma rede.", "Desative o modo avião e ligue o Wi-Fi para sincronizar.",
		"Conecte o Wing ao FlipKin para sincronizar.", "Não foi possível salvar a sincronização automática.",
		"Para adicionar outra rede, abra os ajustes de Wi-Fi do Kindle.", "Desconectar da rede atual",
	},
	"en": {
		"Sync now", "Sync",
		"Manage Wi-Fi and airplane mode.", "Adjust frontlight and automatic brightness.",
		"Control wireless accessories.", "Manage automatic progress uploads.",
		"About this device", "View battery, version, and restart options.",
		"Bluetooth", "Battery charge", "Battery health", "Wing version", "Free space", "Automatic sync",
		"After 30 minutes asleep, Wing sends pending progress to FlipKin.",
		"You can still use Sync now in Quick settings when this option is off.",
		"Automatic brightness remains active after a manual adjustment.",
		"Connected", "On, not connected", "Turn on Wi-Fi to sync.",
		"Open Connectivity in Settings and connect to a network.", "Turn off airplane mode and turn on Wi-Fi to sync.",
		"Connect Wing to FlipKin to sync.", "Could not save automatic sync.",
		"To add another network, open the Kindle Wi-Fi settings.", "Disconnect from current network",
	},
	"es": {
		"Sincronizar ahora", "Sincronización",
		"Gestiona el Wi-Fi y el modo avión.", "Ajusta la luz frontal y el brillo automático.",
		"Controla accesorios inalámbricos.", "Controla el envío automático del progreso.",
		"Acerca del dispositivo", "Consulta la batería, la versión y las opciones de reinicio.",
		"Bluetooth", "Carga de la batería", "Salud de la batería", "Versión de Wing", "Espacio libre", "Sincronización automática",
		"Tras 30 minutos en reposo, Wing envía el progreso pendiente a FlipKin.",
		"Con esta opción desactivada, puedes usar Sincronizar ahora en Ajustes rápidos.",
		"El brillo automático sigue activo después del ajuste manual.",
		"Conectado", "Activado, sin conexión", "Activa el Wi-Fi para sincronizar.",
		"Abre Conectividad en Configuración y conéctate a una red.", "Desactiva el modo avión y activa el Wi-Fi para sincronizar.",
		"Conecta Wing a FlipKin para sincronizar.", "No se pudo guardar la sincronización automática.",
		"Para añadir otra red, abre los ajustes de Wi-Fi del Kindle.", "Desconectar de la red actual",
	},
}

var nativeSettingsTranslations = map[string][4]string{
	"pt": {"Abrir ajustes do Kindle", "Parear um fone", "Use os ajustes do Kindle e reabra o Wing ao terminar.", "Não foi possível abrir os ajustes do Kindle."},
	"en": {"Open Kindle settings", "Pair headphones", "Use Kindle settings, then reopen Wing.", "Could not open Kindle settings."},
	"es": {"Abrir ajustes del Kindle", "Emparejar auriculares", "Usa los ajustes del Kindle y vuelve a abrir Wing.", "No se pudieron abrir los ajustes del Kindle."},
}

func (r *reader) nativeSettingsWords() [4]string {
	if labels, ok := nativeSettingsTranslations[r.language]; ok {
		return labels
	}
	return nativeSettingsTranslations["pt"]
}

func (r *reader) requestNativeSettings(ctx context.Context, area image.Rectangle) error {
	if err := r.confirmSetting(ctx, area); err != nil {
		return err
	}
	if err := r.nativeSettings(ctx); err != nil {
		log.Printf("solicitar configurações do Kindle: %v", err)
		r.settingsNotice = r.nativeSettingsWords()[3]
		return r.show(ctx, false)
	}
	r.captureReading()
	r.wantsKindleSettings = true
	return nil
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
	rect(canvas, image.Rect(margin, 177, right, 180), rule)
}

func (r *reader) settingsCanvas(pressed image.Rectangle) *image.Gray {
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
	case settingsBluetooth:
		title = labels.controls.bluetooth
	case settingsAutoSync:
		title = labels.controls.autoSync
	case settingsLanguage:
		title = r.languageWords()[0]
	case settingsReading:
		title = labels.readingControls.device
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
	case settingsBluetooth:
		r.paintBluetooth(canvas, pressed)
		footer(canvas, style, labels.lighting.back, pressed == footerArea)
		noticeY = 640
	case settingsAutoSync:
		paintSettingsSwitch(canvas, style, settingsAutoSwitch, labels.controls.autoSync, iconSync, r.autoSync, true, pressed)
		paintSettingsText(canvas, style, labels.controls.autoSyncDesc, margin, 506, right-margin)
		paintSettingsText(canvas, style, labels.controls.manualHint, margin, 694, right-margin)
		footer(canvas, style, labels.lighting.back, pressed == footerArea)
		noticeY = 922
	case settingsAbout:
		charge, storage := labels.lighting.unavailable, labels.lighting.unavailable
		if r.deviceBattery >= 0 && r.batteryLevel != nil {
			charge = fmt.Sprintf("%d%%", r.deviceBattery)
		}
		if r.deviceStorage != nil {
			if value := r.deviceStorage(); value != "" {
				storage = value
			}
		}
		paintSettingsInfo(canvas, style, settingsRow(0), labels.controls.battery, charge, iconBattery)
		if r.hasBatteryHealth() {
			health := fmt.Sprintf("%d%%", r.deviceBatteryHealth)
			paintSettingsInfo(canvas, style, settingsRow(1), labels.controls.batteryHealth, health, iconBatteryHealth)
		}
		storageRow := r.aboutStorageRow()
		paintSettingsInfo(canvas, style, settingsRow(storageRow), labels.controls.storage, storage, iconStorage)
		paintSettingsInfo(canvas, style, settingsRow(storageRow+1), labels.controls.version, wingVersion(), iconVersion)
		restart := r.restartArea()
		paintSettingsEntry(canvas, style, restart, labels.restart, "", iconRestart, pressed)
		footer(canvas, style, labels.lighting.back, pressed == footerArea)
		noticeY = restart.Max.Y + 66
	case settingsConfirm:
		write(canvas, style.shelfHeading, margin, 555, labels.restartQuestion, ink)
		centeredButton(canvas, style.action, settingsCancelButton, labels.cancel, pressed == settingsCancelButton)
		centeredButton(canvas, style.action, settingsConfirmButton, labels.restartConfirm, pressed == settingsConfirmButton)
		noticeY = 831
	case settingsLanguage:
		r.paintLanguages(canvas, pressed)
		noticeY = 860
	case settingsReading:
		r.deviceControlsCanvas(canvas, pressed)
		noticeY = 1430
	case settingsRestarting:
		write(canvas, style.shelfHeading, margin, 284, labels.restarting, ink)
		return canvas
	case settingsSyncing:
		write(canvas, style.shelfHeading, margin, 284, labels.syncing, ink)
		return canvas
	default:
		paintSettingsEntry(canvas, style, settingsNetworkArea, labels.network.title, labels.controls.connectionDesc, iconWiFi, pressed)
		paintSettingsEntry(canvas, style, settingsLight, labels.lighting.title, labels.controls.lightDesc, iconLight, pressed)
		if r.bluetooth != nil {
			paintSettingsEntry(canvas, style, settingsBluetoothArea, labels.controls.bluetooth, labels.controls.bluetoothDesc, iconBluetooth, pressed)
		}
		paintSettingsEntry(canvas, style, r.autoSyncArea(), labels.controls.syncTitle, labels.controls.syncDesc, iconSync, pressed)
		paintSettingsEntry(canvas, style, r.aboutArea(), labels.controls.about, labels.controls.aboutDesc, iconBattery, pressed)
		paintSettingsEntry(canvas, style, r.readingSettingsArea(), labels.readingControls.device, labels.readingControls.deviceDesc, iconReading, pressed)
		language := r.languageWords()
		paintSettingsEntry(canvas, style, r.languageArea(), language[0], language[1], iconLanguage, pressed)
		back := labels.library
		if r.reading {
			back = labels.sleepReading
		}
		footer(canvas, style, back, pressed == footerArea)
	}
	paintSettingsText(canvas, style, r.settingsNotice, margin, noticeY, right-margin)
	return canvas
}

func (r *reader) autoSyncArea() image.Rectangle {
	if r.bluetooth == nil {
		return settingsBluetoothArea
	}
	return settingsAutoSyncArea
}

func (r *reader) aboutArea() image.Rectangle {
	if r.bluetooth == nil {
		return settingsAutoSyncArea
	}
	return settingsAboutArea
}

func (r *reader) readingSettingsArea() image.Rectangle {
	return r.aboutArea().Add(image.Pt(0, 161))
}

func (r *reader) languageArea() image.Rectangle {
	return r.readingSettingsArea().Add(image.Pt(0, 161))
}

func (r *reader) syncAvailable() bool {
	return r.testSync != nil || r.integrationSync != nil
}

func (r *reader) touchSettings(ctx context.Context, point image.Point) error {
	switch r.settings {
	case settingsQuick:
		return r.touchQuick(ctx, point)
	case settingsTypography:
		return r.touchTypography(ctx, point)
	case settingsLanguage:
		return r.touchLanguages(ctx, point)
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
	case settingsBluetooth:
		if point.In(settingsBluetoothSwitch) {
			return r.changeBluetooth(ctx, settingsBluetoothSwitch)
		}
		if point.In(settingsBluetoothPair) && r.nativeSettings != nil && !r.airplane() {
			return r.requestNativeSettings(ctx, settingsBluetoothPair)
		}
	case settingsAutoSync:
		if point.In(settingsAutoSwitch) {
			if err := r.confirmSetting(ctx, settingsAutoSwitch); err != nil {
				return err
			}
			r.settingsNotice = ""
			if err := r.setAutoSync(!r.autoSync); err != nil {
				log.Printf("salvar sincronização automática: %v", err)
				r.settingsNotice = r.labels.controls.autoSaveFailed
			}
			return r.show(ctx, false)
		}
	case settingsAbout:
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
	case settingsRestarting, settingsSyncing:
		return nil
	case settingsReady:
		switch {
		case point.In(settingsNetworkArea):
			return r.selectSettings(ctx, settingsNetwork, settingsNetworkArea)
		case point.In(settingsLight):
			return r.selectSettings(ctx, settingsLighting, settingsLight)
		case r.bluetooth != nil && point.In(settingsBluetoothArea):
			return r.selectSettings(ctx, settingsBluetooth, settingsBluetoothArea)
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

func (r *reader) hasSettingsBack() bool {
	switch r.settings {
	case settingsReady, settingsLighting, settingsNetwork, settingsWiFiNetworks, settingsWiFiJoin, settingsBluetooth, settingsAutoSync, settingsAbout, settingsReading, settingsLanguage:
		return true
	default:
		return false
	}
}

func (r *reader) selectSettings(ctx context.Context, next settingsState, area image.Rectangle) error {
	r.cancelQuickProbe()
	r.cancelWiFiWork()
	if next == settingsLighting || next == settingsNetwork || next == settingsBluetooth || next == settingsAbout {
		if err := r.confirmSetting(ctx, area); err != nil {
			return err
		}
	}
	r.settings, r.settingsNotice = next, ""
	switch next {
	case settingsLighting:
		if r.lighting != nil {
			r.lighting.refresh(ctx)
		}
	case settingsNetwork:
		if r.network != nil {
			r.network.refresh(ctx)
		}
		return r.showNetwork(ctx)
	case settingsBluetooth:
		r.bluetooth.refresh(ctx)
	case settingsAbout:
		if r.batteryLevel != nil {
			r.deviceBattery = r.batteryLevel(ctx)
		}
		if r.batteryHealth != nil {
			r.deviceBatteryHealth = r.batteryHealth()
		}
	}
	return r.show(ctx, false)
}
func (r *reader) syncFromSettings(ctx context.Context) error {
	back := r.settings
	r.syncFromQuick = back == settingsQuick
	r.settings = settingsSyncing
	r.lastSyncAt = time.Now()
	if err := r.show(ctx, false); err != nil {
		return err
	}
	var result syncResult
	var err error
	if r.integrationSync != nil {
		result, err = r.integrationSync.send(ctx, r.shelf)
	} else {
		result, err = r.testSync.send(ctx)
	}
	r.settings = back
	r.syncFromQuick = false
	var quota *deviceQuotaError
	switch {
	case errors.As(err, &quota):
		r.settingsNotice = r.labels.syncQuotaFull
		if quota.Delay > 0 {
			minutes := int((quota.Delay + time.Minute - 1) / time.Minute)
			r.settingsNotice = fmt.Sprintf(r.labels.syncQuotaRetry, minutes)
		}
	case err != nil:
		if r.integrationSync == nil {
			log.Printf("sincronizar com servidor de teste: %v", err)
		} else {
			log.Printf("sincronizar com a API do aparelho: %v", err)
		}
		r.settingsNotice = r.labels.syncFailed
	case result.quotaNear:
		r.settingsNotice = r.labels.syncQuotaNear
	case result == (syncResult{}):
		r.settingsNotice = r.labels.syncEmpty
	default:
		r.settingsNotice = fmt.Sprintf(r.labels.syncResult, result.confirmed, result.pending, result.rejected)
	}
	return r.show(ctx, false)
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

func (r *reader) openSettings(ctx context.Context) {
	r.settings, r.settingsNotice = settingsReady, ""
	if r.bluetooth == nil && r.discoverBluetooth != nil {
		r.bluetooth = r.discoverBluetooth(ctx)
	}
}
