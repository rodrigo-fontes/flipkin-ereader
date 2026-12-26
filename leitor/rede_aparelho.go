package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"log"
	"time"
)

var errWiFiNotConfirmed = errors.New("conexão Wi-Fi não confirmada")

type networkRadio uint8

const (
	wirelessRadio networkRadio = iota
	wifiRadio
)

type deviceNetwork struct {
	read          func(context.Context, networkRadio) (int, error)
	write         func(context.Context, networkRadio, int) error
	state         [2]int
	connection    func(context.Context) (bool, error)
	association   func(context.Context) (string, bool, error)
	connectedName string
	disconnect    func(context.Context) error
	connected     int
	scan          func(context.Context) ([]wifiNetwork, error)
	connect       func(context.Context, string) error
	join          func(context.Context, wifiNetwork, string) error
}

func (d *deviceNetwork) refresh(ctx context.Context) {
	for _, radio := range []networkRadio{wirelessRadio, wifiRadio} {
		d.state[radio] = d.readRadio(ctx, radio)
	}
	d.refreshConnection(ctx)
}

func (d *deviceNetwork) readRadio(ctx context.Context, radio networkRadio) int {
	if d.read == nil {
		return -1
	}
	value, err := d.read(ctx, radio)
	if err != nil || value < 0 || value > 1 {
		return -1
	}
	return value
}

func (d *deviceNetwork) wifiBlock(labels words) string {
	switch {
	case d == nil:
		return labels.controls.connectNeeded
	case d.state[wirelessRadio] == 0:
		return labels.controls.airplaneFirst
	case d.state[wifiRadio] == 0:
		return labels.controls.wifiNeeded
	case d.state != [2]int{1, 1} || d.connected != 1:
		return labels.controls.connectNeeded
	}
	return ""
}

func (d *deviceNetwork) verifyWiFi(ctx context.Context, labels words) error {
	if d != nil {
		d.refresh(ctx)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.wifiBlock(labels) != "" {
		return errWiFiNotConfirmed
	}
	return nil
}

func (r *reader) onlineBlock() string {
	if r.updateRequired {
		return r.updateMessage()
	}
	if d := r.network; d != nil && d.state[wirelessRadio] != 0 && d.state[wifiRadio] != 0 &&
		(d.state != [2]int{1, 1} || d.connected < 0) && (r.quickProbe != nil || r.wifiWork != nil) {
		return r.pairingText("Verificando conexão…", "Checking connection…", "Comprobando conexión…")
	}
	return r.network.wifiBlock(r.labels)
}

func (r *reader) onlineActionState(pressed bool) buttonState {
	if r.onlineBlock() != "" {
		return buttonDisabled
	}
	return buttonPressState(pressed)
}

func (d *deviceNetwork) refreshConnection(ctx context.Context) {
	d.connected, d.connectedName = -1, ""
	if d.state[wifiRadio] == 1 && d.state[wirelessRadio] == 1 && d.connection != nil {
		connection := d.connection
		if d.association != nil {
			connection = func(ctx context.Context) (bool, error) {
				name, connected, err := d.association(ctx)
				if err == nil && connected {
					d.connectedName = name
				}
				return connected, err
			}
		}
		if connected, err := connection(ctx); err == nil {
			d.connected = 0
			if connected {
				d.connected = 1
			}
		}
	}
}

func waitForSettingState(ctx context.Context, value int, read func(context.Context) int) int {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	ticker := time.NewTicker(120 * time.Millisecond)
	defer ticker.Stop()
	last := -1
	for {
		if observed := read(ctx); observed >= 0 {
			last = observed
		}
		if last == value {
			return last
		}
		select {
		case <-ctx.Done():
			return last
		case <-ticker.C:
		}
	}
}

func waitForWiFiConnection(ctx context.Context, connection func(context.Context) (bool, error), want bool, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if connected, err := connection(ctx); err == nil && connected == want {
				return nil
			}
		}
	}
}

func (r *reader) showNetwork(ctx context.Context) error {
	d := r.network
	if d == nil || d.connection == nil || d.connected == 1 || d.state != [2]int{1, 1} {
		return r.show(ctx, false)
	}
	connection := d.connection
	return r.runWiFiWork(ctx, r.settingsNotice, func(ctx context.Context) wifiResult {
		return wifiResult{observingConnection: true, err: waitForWiFiConnection(ctx, connection, true, 15*time.Second)}
	})
}

type networkWords struct {
	title, wifi, airplane, wifiInAirplane, failed string
}

var (
	networkAirplane   = settingsRow(0)
	networkWiFi       = settingsRow(1)
	networkDisconnect = image.Rect(margin, 908, right, 1024)
	networkBrowse     = image.Rect(margin, 717, right, 837)
)

func (r *reader) airplane() bool {
	return r.network != nil && r.network.state[wirelessRadio] == 0
}

func (r *reader) wifiLabel() string {
	labels := r.labels
	switch {
	case r.network == nil:
		return labels.lighting.unavailable
	case r.airplane():
		return labels.network.wifiInAirplane
	case r.network.state[wifiRadio] == 0:
		return labels.lighting.disabled
	case r.network.connected == 1:
		if r.network.connectedName != "" {
			return r.network.connectedName
		}
		return labels.controls.wifiConnected
	case r.network.connected == 0:
		return labels.controls.wifiDisconnected
	default:
		return r.settingState(r.network.state[wifiRadio] >= 0, r.network.state[wifiRadio] == 1)
	}
}

func (r *reader) paintNetwork(canvas *image.Gray, pressed image.Rectangle) {
	labels, style := r.labels.network, r.style
	airKnown := r.network != nil && r.network.state[wirelessRadio] >= 0
	wifiKnown := airKnown && !r.airplane() && r.network.state[wifiRadio] >= 0
	airplaneDetail, wifiDetail := "", ""
	if r.wifiRadioBusy {
		if r.wifiRadioAdjusting == wirelessRadio {
			airplaneDetail = r.adjustingText()
		} else {
			wifiDetail = r.adjustingText()
		}
	}
	paintSettingsSwitchDetail(canvas, style, networkAirplane, labels.airplane, iconAirplane, r.airplane(), airKnown && !r.wifiRadioBusy, pressed, airplaneDetail)
	paintSettingsSwitchDetail(canvas, style, networkWiFi, labels.wifi, iconWiFi, wifiKnown && r.network.state[wifiRadio] == 1, wifiKnown && !r.wifiRadioBusy, pressed, wifiDetail)
	paintSettingsText(canvas, style, r.wifiLabel(), margin+12, 639, right-margin-24)
	if wifiKnown && r.network.connected == 1 && r.network.disconnect != nil {
		centeredButton(canvas, style.ui, networkDisconnect, r.labels.controls.wifiDisconnect, pressed == networkDisconnect)
	}
	if r.network != nil && r.network.scan != nil {
		if wifiKnown && r.network.state[wifiRadio] == 1 {
			paintSettingsEntry(canvas, style, networkBrowse, r.wifiWords().title, "", iconWiFi, pressed)
		} else {
			paintSettingsText(canvas, style, r.wifiWords().enable, margin+12, 790, right-margin-24)
		}
	}
	footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
}

func (r *reader) touchNetwork(ctx context.Context, point image.Point) error {
	switch {
	case point.In(footerArea):
		return r.selectSettings(ctx, settingsReady, footerArea)
	case r.wifiDisconnecting || r.wifiRadioBusy:
		return nil
	case point.In(networkAirplane):
		return r.changeRadio(ctx, networkAirplane, wirelessRadio)
	case point.In(networkWiFi):
		return r.changeRadio(ctx, networkWiFi, wifiRadio)
	case point.In(networkBrowse) && r.network != nil && r.network.state == [2]int{1, 1} && r.network.scan != nil:
		return r.startWiFiScan(ctx)
	case point.In(networkDisconnect) && r.network != nil && !r.airplane() && r.network.connected == 1 && r.network.disconnect != nil && r.network.connection != nil:
		return r.selectSettings(ctx, settingsDisconnectWiFi, networkDisconnect)
	}
	return nil
}

func (r *reader) disconnectWiFiWarning() string {
	return r.pairingText(
		"Sem Wi-Fi, o Reader não sincroniza; os livros continuam no aparelho.",
		"Without Wi-Fi, the Reader stops syncing; books stay on the device.",
		"Sin Wi-Fi, el Reader no sincroniza; los libros siguen en el dispositivo.")
}

func (r *reader) disconnectWiFi(ctx context.Context) error {
	if r.network == nil || r.network.disconnect == nil || r.network.connection == nil {
		return r.selectSettings(ctx, settingsNetwork, footerArea)
	}
	disconnect, connection := r.network.disconnect, r.network.connection
	r.settings = settingsNetwork
	err := r.runWiFiWork(ctx, r.wifiWords().disconnecting, func(ctx context.Context) wifiResult {
		commandErr := disconnect(ctx)
		confirmErr := waitForWiFiConnection(ctx, connection, false, 4*time.Second)
		if confirmErr != nil {
			log.Printf("desconectar Wi-Fi: comando %v, confirmação %v", commandErr, confirmErr)
		}
		return wifiResult{disconnecting: true, err: confirmErr}
	})
	r.wifiDisconnecting = err == nil
	return err
}

func (r *reader) changeRadio(ctx context.Context, area image.Rectangle, radio networkRadio) error {
	d := r.network
	if d == nil || r.wifiRadioBusy || d.state[radio] < 0 || radio == wifiRadio && d.state[wirelessRadio] != 1 {
		return nil
	}
	r.cancelQuickProbe()
	r.cancelWiFiWork()
	if _, native := r.panel.(regionDisplay); native && r.bluetooth == nil && r.volume == nil {
		copy := *d
		value := 1 - copy.state[radio]
		return r.runWiFiRadioWork(ctx, "", radio, func(ctx context.Context) wifiResult {
			err := copy.setRadio(ctx, radio, value)
			return wifiResult{radioUpdate: &copy, err: err}
		})
	}
	if err := r.confirmSetting(ctx, area); err != nil {
		return err
	}
	r.settingsNotice = ""
	value := 1 - d.state[radio]
	err := d.setRadio(ctx, radio, value)
	if r.bluetooth != nil && radio == wirelessRadio {
		r.bluetooth.refresh(ctx)
	}
	if d.state[radio] != value {
		log.Printf("ajustar rádio %d para %d: estado %d, erro %v", radio, value, d.state[radio], err)
		r.settingsNotice = r.labels.network.failed
	}
	if radio == wirelessRadio {
		r.refreshVolume(ctx)
	}
	if r.settings == settingsNetwork {
		return r.showNetwork(ctx)
	}
	return r.show(ctx, false)
}

func (d *deviceNetwork) setRadio(ctx context.Context, radio networkRadio, value int) error {
	err := d.write(ctx, radio, value)
	// Firmware can acknowledge the write asynchronously. The observed radio state confirms the change.
	d.state[radio] = waitForSettingState(ctx, value, func(ctx context.Context) int { return d.readRadio(ctx, radio) })
	other := wirelessRadio
	if radio == wirelessRadio {
		other = wifiRadio
	}
	d.state[other] = d.readRadio(ctx, other)
	d.refreshConnection(ctx)
	if d.state[radio] != value {
		return fmt.Errorf("ajustar rádio %d para %d: estado %d, erro %v", radio, value, d.state[radio], err)
	}
	return nil
}
