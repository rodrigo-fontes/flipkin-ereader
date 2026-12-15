package main

import (
	"context"
	"image"
	"log"
)

type wifiNetwork struct {
	name             string
	saved, connected bool
}

type wifiResult struct {
	networks   []wifiNetwork
	connecting bool
	err        error
}

type wifiWords struct {
	title, enable, scan, scanning, connecting, connected, saved, newNetwork, setup, empty, scanFailed, connectFailed string
}

var wifiTranslations = map[string]wifiWords{
	"pt": {"Redes Wi-Fi", "Ligue o Wi-Fi para buscar redes.", "Buscar novamente", "Buscando redes…", "Conectando…", "Conectada", "Salva", "Nova rede", "Cadastre a rede nos ajustes de Wi-Fi do Kindle.", "Nenhuma rede encontrada.", "Não foi possível buscar redes. Tente novamente.", "A rede não conectou. Confira nos ajustes do Kindle."},
	"en": {"Wi-Fi networks", "Turn on Wi-Fi to find networks.", "Scan again", "Scanning for networks…", "Connecting…", "Connected", "Saved", "New network", "Add the network in the Kindle Wi-Fi settings.", "No networks found.", "Could not scan for networks. Try again.", "The network did not connect. Check Kindle settings."},
	"es": {"Redes Wi-Fi", "Activa el Wi-Fi para buscar redes.", "Buscar de nuevo", "Buscando redes…", "Conectando…", "Conectada", "Guardada", "Nueva red", "Agrega la red en los ajustes Wi-Fi del Kindle.", "No se encontraron redes.", "No se pudo buscar redes. Inténtalo de nuevo.", "La red no se conectó. Revisa los ajustes del Kindle."},
}

func (r *reader) wifiWords() wifiWords {
	if words, ok := wifiTranslations[r.language]; ok {
		return words
	}
	return wifiTranslations["pt"]
}

const wifiRows = 6

var (
	wifiAgain = image.Rect(margin, 1230, right, 1330)
	wifiPrev  = image.Rect(margin, 1350, 438, 1450)
	wifiNext  = image.Rect(right-344, 1350, right, 1450)
)

func wifiRow(row int) image.Rectangle {
	y := 222 + row*149
	return image.Rect(margin, y, right, y+142)
}

func (r *reader) wifiNetworksCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	style, labels := r.style, r.wifiWords()
	paintMark(canvas, style)
	write(canvas, style.ui, right-measure(style.ui, labels.title), 138, labels.title, ink)
	rect(canvas, image.Rect(margin, 177, right, 180), rule)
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
		centeredButton(canvas, style.ui, wifiAgain, labels.scan, 1295, pressed == wifiAgain)
		if first > 0 {
			centeredButton(canvas, style.ui, wifiPrev, r.labels.previousPage, 1415, pressed == wifiPrev)
		}
		if end < len(r.wifiNetworks) {
			centeredButton(canvas, style.ui, wifiNext, r.labels.nextPage, 1415, pressed == wifiNext)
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
	if r.settings != settingsWiFiNetworks {
		return nil
	}
	labels := r.wifiWords()
	switch {
	case result.err != nil:
		// Log only the operation and its error, never the network or the raw response.
		log.Printf("operação Wi-Fi não confirmada: %v", result.err)
		r.settingsNotice = labels.scanFailed
		if result.connecting {
			r.settingsNotice = labels.connectFailed
		}
	case result.connecting:
		r.network.connected = 1
		r.settings, r.settingsNotice = settingsNetwork, ""
	default:
		r.wifiNetworks, r.settingsNotice = result.networks, ""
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
		return r.show(ctx, false)
	}
	if r.wifiWork != nil {
		return nil
	}
	switch {
	case point.In(wifiAgain):
		return r.startWiFiScan(ctx)
	case point.In(wifiPrev) && r.wifiPage > 0:
		r.wifiPage--
		return r.show(ctx, false)
	case point.In(wifiNext) && (r.wifiPage+1)*wifiRows < len(r.wifiNetworks):
		r.wifiPage++
		return r.show(ctx, false)
	}
	first := r.wifiPage * wifiRows
	for i, network := range r.wifiNetworks[first:min(first+wifiRows, len(r.wifiNetworks))] {
		if !point.In(wifiRow(i)) {
			continue
		}
		if network.connected {
			r.settings, r.settingsNotice = settingsNetwork, ""
			return r.show(ctx, false)
		}
		if !network.saved || r.network.connect == nil {
			r.settingsNotice = r.wifiWords().setup
			return r.show(ctx, false)
		}
		connect := r.network.connect
		return r.runWiFiWork(ctx, r.wifiWords().connecting, func(ctx context.Context) wifiResult {
			return wifiResult{connecting: true, err: connect(ctx, network.name)}
		})
	}
	return nil
}
