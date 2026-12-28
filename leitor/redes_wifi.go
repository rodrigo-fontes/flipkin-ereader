package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"slices"
)

type wifiNetwork struct {
	name             string
	saved, connected bool
	security         wifiSecurity
	signalDBm        int
	store            *wifiProfileStore
}

type wifiResult struct {
	radioUpdate         *deviceNetwork
	networks            []wifiNetwork
	connecting          bool
	disconnecting       bool
	forgetting          bool
	afterForget         string
	observingConnection bool
	target              string
	err                 error
}

type wifiProfileStore struct {
	dir           string
	deleteProfile func(context.Context, string) error
}

// Inclua também redes fora de alcance. A lista nunca precisa da chave local.
func (store *wifiProfileStore) includeSaved(networks []wifiNetwork, profiles map[string]wifiNetwork) []wifiNetwork {
	entries, _ := os.ReadDir(store.dir)
	for _, entry := range entries {
		if !entry.Type().IsRegular() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		path := filepath.Join(store.dir, entry.Name())
		var info struct {
			Name     string       `json:"ssid"`
			Security wifiSecurity `json:"security"`
		}
		raw, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(raw, &info) != nil || !validWiFiName(info.Name) || path != wifiProfilePath(store.dir, info.Name) {
			continue
		}
		if _, ok := profiles[info.Name]; !ok {
			profiles[info.Name] = wifiNetwork{name: info.Name, security: info.Security}
		}
	}
	var missing []string
	for i, n := range networks {
		if _, found := profiles[n.name]; found || n.saved {
			networks[i].saved, networks[i].store = true, store
			delete(profiles, n.name)
		}
	}
	for name := range profiles {
		if validWiFiName(name) {
			missing = append(missing, name)
		}
	}
	slices.Sort(missing)
	for _, name := range missing {
		n := profiles[name]
		n.name, n.saved, n.store = name, true, store
		networks = append(networks, n)
	}
	return networks
}

var errWiFiDisconnectUnknown = errors.New("desconexão não confirmada")
var errWiFiNowActive = errors.New("a rede passou a ser a ativa")

func (n wifiNetwork) forget(ctx context.Context, d deviceNetwork) wifiResult {
	result := wifiResult{forgetting: true, target: n.name, err: errors.New("perfil não removido")}
	if !n.saved || !validWiFiName(n.name) || n.store == nil || n.store.deleteProfile == nil || d.association == nil {
		return result
	}
	current, connected, err := d.association(ctx)
	if err != nil || connected && !validWiFiName(current) {
		return result
	}
	if connected && current == n.name && !n.connected {
		result.err = errWiFiNowActive
		return result
	}
	// A recusa do Kindle preserva o cache. Não repasse erros brutos ao log.
	if ctx.Err() != nil || n.store.deleteProfile(ctx, n.name) != nil {
		return result
	}
	if err := os.Remove(wifiProfilePath(n.store.dir, n.name)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return result
	}
	// O rádio pode ter mudado de rede enquanto o perfil era removido.
	current, connected, err = d.association(ctx)
	if n.connected && err == nil && connected && current == n.name && d.disconnect != nil {
		_ = d.disconnect(ctx)
		current, connected, err = d.association(ctx)
	}
	result.err = nil
	if err != nil || connected && !validWiFiName(current) {
		result.err = errWiFiDisconnectUnknown
	} else if connected {
		result.afterForget = current
	}
	return result
}

func wifiForgetArea(row image.Rectangle) image.Rectangle {
	return image.Rect(right-254, row.Min.Y+14, right, row.Max.Y-14)
}

func (r *reader) wifiForgetLabel() string { return r.pairingText("Esquecer", "Forget", "Olvidar") }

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
	wifiPageBack = image.Rect(712, 1216, 862, 1336)
	wifiPageNext = image.Rect(1050, 1216, right, 1336)
)

func (r *reader) wifiWords() wifiWords {
	if words, ok := wifiTranslations[r.language]; ok {
		return words
	}
	return wifiTranslations["pt"]
}

const wifiRows = 6

var wifiAgain = image.Rect(margin, 1216, 584, 1336)

func (n wifiNetwork) group() int {
	if n.connected {
		return 0
	}
	if n.saved {
		return 1
	}
	return 2
}

func (r *reader) wifiRow(row int) image.Rectangle {
	first := r.wifiPage * wifiRows
	y := 240 + 128*row
	for i := first + 1; i <= first+row; i++ {
		if r.wifiNetworks[i].group() != r.wifiNetworks[i-1].group() {
			y += 60
		}
	}
	return image.Rect(margin, y, right, y+128)
}

func (r *reader) wifiNetworksCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	style, labels, word := r.style, r.wifiWords(), r.pairingText
	paintSettingsHeader(canvas, style, labels.title)
	first := r.wifiPage * wifiRows
	end := min(first+wifiRows, len(r.wifiNetworks))
	groups := []string{word("CONECTADA", "CONNECTED", "CONECTADA"), word("SALVAS", "SAVED", "GUARDADAS"), word("OUTRAS REDES", "OTHER NETWORKS", "OTRAS REDES")}
	for pos, n := range r.wifiNetworks[first:end] {
		area := r.wifiRow(pos)
		if pos == 0 || n.group() != r.wifiNetworks[first+pos-1].group() {
			write(canvas, style.groupLabel, margin, area.Min.Y-14, groups[n.group()], muted)
		}
		r.paintNetworkRow(canvas, area, n, area == pressed)
	}
	statusY := 1400
	if len(r.wifiNetworks) == 0 {
		statusY = 286
	}
	paintSettingsText(canvas, style, r.settingsNotice, margin, statusY, right-margin)
	if r.wifiWork == nil {
		paintIconAction(canvas, style, wifiAgain, labels.scan, iconScanAgain, pressed == wifiAgain)
		if total := (len(r.wifiNetworks) + wifiRows - 1) / wifiRows; total > 1 {
			centeredText(canvas, style.ui, image.Rect(862, 1216, 1050, 1336), fmt.Sprintf("%d / %d", r.wifiPage+1, total), 1289, muted)
			for _, area := range []image.Rectangle{wifiPageBack, wifiPageNext} {
				state := buttonPressState(pressed == area)
				if area == wifiPageBack && first == 0 || area == wifiPageNext && end == len(r.wifiNetworks) {
					state = buttonDisabled
				}
				shade := lightButtons.paint(canvas, area, state)
				arrow(canvas, area.Min.X+57, 1266, area == wifiPageBack, shade, 4)
			}
		}
	}
	footer(canvas, style, r.labels.network.title, pressed == footerArea)
	return canvas
}

func (r *reader) paintNetworkRow(canvas *image.Gray, area image.Rectangle, n wifiNetwork, pressed bool) {
	style, labels, word := r.style, r.wifiWords(), r.pairingText
	y := area.Min.Y
	detail := labels.newNetwork
	protected := n.security != wifiOpen && n.security != wifiUnknown
	switch n.security {
	case wifiOpen:
		detail = word("Aberta", "Open", "Abierta")
	case wifiWPA, wifiWPA2:
		detail = word("Protegida", "Secured", "Protegida")
	}
	supported := n.saved || n.security.canJoin() && r.network != nil && r.network.join != nil
	switch {
	case n.connected:
		detail = labels.connected
	case n.saved:
		if n.security == wifiUnknown || n.security == wifiOther {
			detail = labels.saved
		} else {
			detail = labels.saved + " · " + detail
		}
	case !supported:
		detail = word("Tipo de segurança não suportado", "Security type not supported", "Tipo de seguridad no compatible")
	}
	shade := plainAction(canvas, area, pressed)
	sub := muted
	if pressed {
		sub = white
	} else if !supported && !n.connected {
		shade = muted
	}
	if n.signalDBm < 0 {
		bars := 1
		for _, level := range []int{-80, -70, -60} {
			if n.signalDBm >= level {
				bars++
			}
		}
		for i := 0; i < 4; i++ {
			x := 80 + i*14
			bar := image.Rect(x, y+76-12*(i+1), x+10, y+76)
			rect(canvas, bar, shade)
			if i >= bars && !pressed {
				rect(canvas, bar.Inset(2), white)
			}
		}
	} else {
		paintControlIcon(canvas, image.Rect(76, y+32, 140, y+96), iconWiFi, shade)
	}
	edge, lockX := right, 1030
	if n.saved {
		button := wifiForgetArea(area)
		centeredButton(canvas, style.ui, button, r.wifiForgetLabel(), false)
		edge = button.Min.X - 24
		lockX = edge - 130
	}
	limit := min(780, lockX-172-16)
	write(canvas, style.ui, 172, y+52, ellipsis(style.ui, n.name, limit), shade)
	write(canvas, style.settingsDetail, 172, y+97, detail, sub)
	if protected {
		paintControlIcon(canvas, image.Rect(lockX, y+42, lockX+44, y+86), iconLock, shade)
	}
	if n.connected {
		paintControlIcon(canvas, image.Rect(edge-48, y+40, edge, y+88), iconCheck, shade)
	} else if supported {
		arrow(canvas, edge-44, y+52, false, shade, 3)
	}
	paintSettingsRowRule(canvas, area)
}

func (r *reader) runWiFiWork(ctx context.Context, notice string, work func(context.Context) wifiResult) error {
	return r.runWiFiWorkState(ctx, notice, work, false, wirelessRadio)
}

func (r *reader) runWiFiRadioWork(ctx context.Context, notice string, radio networkRadio, work func(context.Context) wifiResult) error {
	return r.runWiFiWorkState(ctx, notice, work, true, radio)
}

func (r *reader) runWiFiWorkState(ctx context.Context, notice string, work func(context.Context) wifiResult, radioBusy bool, radioAdjusting networkRadio) error {
	r.cancelWiFiWork()
	background, cancel := context.WithCancel(ctx)
	results := make(chan wifiResult, 1)
	r.wifiWork, r.wifiCancel = results, cancel
	r.wifiRadioBusy = radioBusy
	r.wifiRadioAdjusting = radioAdjusting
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
	r.wifiRadioAdjusting = wirelessRadio
}

func (r *reader) startWiFiScan(ctx context.Context) error {
	if r.wifiRadioBusy {
		return nil
	}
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
	case result.forgetting:
		r.finishForget(result)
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
		r.network.connectedName = result.target
		r.clearWiFiJoin()
		r.settings, r.settingsNotice = settingsNetwork, r.wifiConnectedNotice(result.target)
		if notSaved {
			r.settingsNotice = r.wifiJoinWords().saveFailed
		}
	default:
		slices.SortStableFunc(result.networks, func(a, b wifiNetwork) int { return a.group() - b.group() })
		r.wifiPage = 0
		r.wifiNetworks, r.settingsNotice = result.networks, ""
		for _, network := range result.networks {
			if network.connected {
				r.network.connected, r.network.connectedName = 1, network.name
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

func (r *reader) finishForget(result wifiResult) {
	if r.wifiJoin == nil || r.wifiJoin.network.name != result.target {
		return
	}
	if errors.Is(result.err, errWiFiNowActive) {
		r.wifiJoin.network.connected = true
		r.settingsNotice = ""
		return
	}
	unknown := errors.Is(result.err, errWiFiDisconnectUnknown)
	if result.err != nil && !unknown {
		r.settingsNotice = r.pairingText("Não foi possível esquecer a rede. Tente novamente.", "Could not forget the network. Try again.", "No se pudo olvidar la red. Inténtalo de nuevo.")
		return
	}
	r.clearWiFiJoin()
	r.settings, r.settingsNotice = settingsWiFiNetworks, ""
	r.network.connected, r.network.connectedName = 0, result.afterForget
	if unknown {
		r.network.connected = -1
		r.settingsNotice = r.wifiWords().disconnectFailed
	} else if result.afterForget != "" {
		r.network.connected = 1
		if result.afterForget == result.target {
			r.settingsNotice = r.wifiWords().disconnectFailed
		}
	}
	r.wifiNetworks = slices.DeleteFunc(r.wifiNetworks, func(n wifiNetwork) bool { return n.name == result.target })
	for i, n := range r.wifiNetworks {
		r.wifiNetworks[i].connected = n.name == result.afterForget
	}
	slices.SortStableFunc(r.wifiNetworks, func(a, b wifiNetwork) int { return a.group() - b.group() })
	r.wifiPage = min(r.wifiPage, max(0, (len(r.wifiNetworks)-1)/wifiRows))
	if len(r.wifiNetworks) == 0 && r.settingsNotice == "" {
		r.settingsNotice = r.wifiWords().empty
	}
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
		if !point.In(r.wifiRow(i)) {
			continue
		}
		if network.saved && point.In(wifiForgetArea(r.wifiRow(i))) {
			network.connected = network.connected || r.network != nil && r.network.connected == 1 && r.network.connectedName == network.name
			r.wifiJoin = &wifiJoinForm{network: network}
			r.settings, r.settingsNotice = settingsWiFiJoin, ""
			return r.show(ctx, false)
		}
		if network.connected {
			r.settings, r.settingsNotice = settingsNetwork, r.wifiConnectedNotice(network.name)
			return r.show(ctx, false)
		}
		if !network.saved && r.network != nil && r.network.join != nil && network.security.canJoin() {
			if err := r.confirmSetting(ctx, r.wifiRow(i)); err != nil {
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
