package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
)

type wifiNetwork struct {
	name             string
	saved, connected bool
	security         wifiSecurity
}

type wifiResult struct {
	radioUpdate         *deviceNetwork
	networks            []wifiNetwork
	connecting          bool
	disconnecting       bool
	observingConnection bool
	target              string
	err                 error
}

type wifiWords struct {
	title, enable, scan, scanning, connecting, connected, saved, newNetwork, setup, empty, scanFailed, connectFailed string
	disconnecting, disconnectFailed                                                                                  string
}

var wifiTranslations = map[string]wifiWords{
	"pt": {"Redes Wi-Fi", "Ligue o Wi-Fi para buscar redes.", "Buscar novamente", "Buscando redes…", "Conectando…", "Conectada", "Salva", "Nova rede", "O FlipKin Reader ainda não oferece cadastro para este tipo de rede.", "Nenhuma rede encontrada.", "Não foi possível buscar redes. Tente novamente.", "Não foi possível conectar a esta rede. Tente novamente.", "Desconectando…", "Não foi possível desconectar da rede atual."},
	"en": {"Wi-Fi networks", "Turn on Wi-Fi to find networks.", "Scan again", "Scanning for networks…", "Connecting…", "Connected", "Saved", "New network", "FlipKin Reader does not yet support adding this type of network.", "No networks found.", "Could not scan for networks. Try again.", "Could not connect to this network. Try again.", "Disconnecting…", "Could not disconnect from the current network."},
	"es": {"Redes Wi-Fi", "Activa el Wi-Fi para buscar redes.", "Buscar de nuevo", "Buscando redes…", "Conectando…", "Conectada", "Guardada", "Nueva red", "FlipKin Reader todavía no admite agregar este tipo de red.", "No se encontraron redes.", "No se pudo buscar redes. Inténtalo de nuevo.", "No se pudo conectar a esta red. Inténtalo de nuevo.", "Desconectando…", "No se pudo desconectar de la red actual."},
}

var (
	wifiPageBack = image.Rect(margin, 1368, margin+320, 1488)
	wifiPageNext = image.Rect(right-320, 1368, right, 1488)
)

func (r *reader) wifiWords() wifiWords {
	if words, ok := wifiTranslations[r.language]; ok {
		return words
	}
	return wifiTranslations["pt"]
}

const wifiRows = 6

var wifiAgain = image.Rect(margin, 1230, right, 1330)

func wifiRow(row int) image.Rectangle {
	y := 222 + row*149
	return image.Rect(margin, y, right, y+142)
}

func (r *reader) wifiNetworksCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	style, labels := r.style, r.wifiWords()
	paintSettingsHeader(canvas, style, labels.title)
	first := r.wifiPage * wifiRows
	end := min(first+wifiRows, len(r.wifiNetworks))
	for position, network := range r.wifiNetworks[first:end] {
		detail := labels.newNetwork
		if network.saved {
			detail = labels.saved
		}
		if network.connected {
			detail = labels.connected
		}
		title := ellipsis(style.ui, network.name, right-margin-220)
		paintSettingsEntry(canvas, style, wifiRow(position), title, detail, iconWiFi, pressed)
	}
	statusY := 1176
	if len(r.wifiNetworks) == 0 {
		statusY = 286
	}
	paintSettingsText(canvas, style, r.settingsNotice, margin, statusY, right-margin)
	if r.wifiWork == nil {
		centeredButton(canvas, style.ui, wifiAgain, labels.scan, pressed == wifiAgain)
		if totalPages := (len(r.wifiNetworks) + wifiRows - 1) / wifiRows; totalPages > 1 {
			paintPageStatus(canvas, style, fmt.Sprintf("%d / %d", r.wifiPage+1, totalPages), muted)
			paintNavigationButton(canvas, style, wifiPageBack, r.labels.previousPage, true, first > 0, pressed == wifiPageBack)
			paintNavigationButton(canvas, style, wifiPageNext, r.labels.nextPage, false, end < len(r.wifiNetworks), pressed == wifiPageNext)
		}
	}
	footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
	return canvas
}

func (r *reader) runWiFiWork(ctx context.Context, notice string, work func(context.Context) wifiResult) error {
	r.cancelWiFiWork()
	background, cancel := context.WithCancel(ctx)
	results := make(chan wifiResult, 1)
	r.wifiWork, r.wifiCancel = results, cancel
	r.settingsNotice = notice
	if err := r.show(ctx, false); err != nil {
		r.cancelWiFiWork()
		return err
	}
	go func() { results <- work(background) }()
	return nil
}

func (r *reader) cancelWiFiWork() {
	if r.wifiCancel != nil {
		r.wifiCancel()
	}
	r.wifiCancel, r.wifiWork = nil, nil
	r.wifiDisconnecting, r.wifiRadioBusy = false, false
}

func (r *reader) startWiFiScan(ctx context.Context) error {
	r.cancelQuickProbe()
	r.settings, r.wifiPage, r.wifiNetworks = settingsWiFiNetworks, 0, nil
	scan := r.network.scan
	return r.runWiFiWork(ctx, r.wifiWords().scanning, func(ctx context.Context) wifiResult {
		networks, err := scan(ctx)
		return wifiResult{networks: networks, err: err}
	})
}

func (r *reader) finishWiFiWork(ctx context.Context, result wifiResult, redraw bool) error {
	r.cancelWiFiWork()
	if result.radioUpdate != nil {
		r.network = result.radioUpdate
		if result.err != nil {
			r.settingsNotice = r.labels.network.failed
		}
		if redraw {
			if r.settings == settingsNetwork {
				return r.showNetwork(ctx)
			}
			if r.settings == settingsQuick {
				return r.show(ctx, false)
			}
		}
		return nil
	}
	if result.disconnecting && r.settings == settingsNetwork {
		r.settingsNotice = ""
		if result.err == nil {
			r.network.connected = 0
		} else {
			r.settingsNotice = r.wifiWords().disconnectFailed
		}
		if redraw {
			return r.show(ctx, false)
		}
		return nil
	}
	if result.observingConnection {
		if result.err == nil && r.settings == settingsNetwork && r.network != nil && r.network.state == [2]int{1, 1} {
			r.network.connected = 1
			if redraw {
				return r.show(ctx, false)
			}
		}
		return nil
	}
	if r.settings != settingsWiFiNetworks && r.settings != settingsWiFiJoin {
		return nil
	}
	labels := r.wifiWords()
	notSaved := result.connecting && errors.Is(result.err, errWiFiNotSaved)
	switch {
	case result.err != nil && !notSaved:
		// Log only the operation and its error, never the network or the raw response.
		log.Printf("operação Wi-Fi não confirmada: %v", result.err)
		r.settingsNotice = labels.scanFailed
		if result.connecting {
			r.settingsNotice = labels.connectFailed
			if r.wifiJoin != nil && r.wifiJoin.network.security != wifiOpen {
				r.settingsNotice = r.wifiJoinWords().failed
			}
		}
	case result.connecting:
		r.network.connected = 1
		r.clearWiFiJoin()
		r.settings, r.settingsNotice = settingsNetwork, r.wifiConnectedNotice(result.target)
		if notSaved {
			r.settingsNotice = r.wifiJoinWords().saveFailed
		}
	default:
		r.wifiNetworks, r.settingsNotice = result.networks, ""
		for _, network := range result.networks {
			if network.connected {
				r.network.connected = 1
				break
			}
		}
		if len(result.networks) == 0 {
			r.settingsNotice = labels.empty
		}
	}
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}

func (r *reader) touchWiFiNetworks(ctx context.Context, point image.Point) error {
	if point.In(footerArea) {
		r.cancelWiFiWork()
		r.settings, r.settingsNotice = settingsNetwork, ""
		return r.showNetwork(ctx)
	}
	if r.wifiWork != nil {
		return nil
	}
	switch {
	case point.In(wifiAgain):
		return r.startWiFiScan(ctx)
	case point.In(wifiPageBack) && r.wifiPage > 0:
		if err := r.confirmSetting(ctx, wifiPageBack); err != nil {
			return err
		}
		r.wifiPage--
		return r.show(ctx, false)
	case point.In(wifiPageNext) && (r.wifiPage+1)*wifiRows < len(r.wifiNetworks):
		if err := r.confirmSetting(ctx, wifiPageNext); err != nil {
			return err
		}
		r.wifiPage++
		return r.show(ctx, false)
	}
	first := r.wifiPage * wifiRows
	for i, network := range r.wifiNetworks[first:min(first+wifiRows, len(r.wifiNetworks))] {
		if !point.In(wifiRow(i)) {
			continue
		}
		if network.connected {
			r.settings, r.settingsNotice = settingsNetwork, r.wifiConnectedNotice(network.name)
			return r.show(ctx, false)
		}
		if !network.saved && r.network.join != nil && network.security.canJoin() {
			if err := r.confirmSetting(ctx, wifiRow(i)); err != nil {
				return err
			}
			r.wifiJoin = &wifiJoinForm{network: network}
			r.settings, r.settingsNotice = settingsWiFiJoin, ""
			return r.show(ctx, false)
		}
		if !network.saved {
			r.settingsNotice = r.wifiWords().setup
			return r.show(ctx, false)
		}
		if r.network.connect == nil {
			r.settingsNotice = r.wifiWords().connectFailed
			return r.show(ctx, false)
		}
		connect := r.network.connect
		return r.runWiFiWork(ctx, r.wifiWords().connecting, func(ctx context.Context) wifiResult {
			return wifiResult{connecting: true, target: network.name, err: connect(ctx, network.name)}
		})
	}
	return nil
}
