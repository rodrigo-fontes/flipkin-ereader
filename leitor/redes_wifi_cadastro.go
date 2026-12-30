package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"image"
	"image/color"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/vector"
)

type wifiSecurity uint8

const (
	wifiUnknown wifiSecurity = iota
	wifiOpen
	wifiWPA
	wifiWPA2
	wifiOther
)

func (s wifiSecurity) canJoin() bool {
	return s == wifiOpen || s == wifiWPA || s == wifiWPA2
}

func validWiFiPassword(password string) bool {
	if len(password) == 64 {
		_, err := hex.DecodeString(password)
		return err == nil
	}
	if len(password) < 8 || len(password) > 63 {
		return false
	}
	for _, char := range password {
		if char < ' ' || char > '~' {
			return false
		}
	}
	return true
}

type wifiJoinForm struct {
	network  wifiNetwork
	password []byte
	keyboard
	visible bool
}

type wifiJoinWords struct {
	title, password, open, connect, invalid, space, erase, connected, failed, saveFailed string
}

var wifiJoinTranslations = map[string]wifiJoinWords{
	"pt": {"Entrar na rede", "Senha do Wi-Fi", "Rede aberta", "Conectar", "Use de 8 a 63 caracteres ou uma chave de 64 dígitos hexadecimais.", "Espaço", "Apagar", "Conectado à rede %s", "Não foi possível conectar. Confira a senha e tente novamente.", "Conectado. O FlipKin Reader não conseguiu salvar a rede."},
	"en": {"Join network", "Wi-Fi password", "Open network", "Connect", "Use 8–63 characters or a 64-digit hexadecimal key.", "Space", "Delete", "Connected to %s", "Could not connect. Check the password and try again.", "Connected. FlipKin Reader could not save the network."},
	"es": {"Unirse a la red", "Contraseña de Wi-Fi", "Red abierta", "Conectar", "Usa de 8 a 63 caracteres o una clave hexadecimal de 64 dígitos.", "Espacio", "Borrar", "Conectado a %s", "No se pudo conectar. Revisa la contraseña e inténtalo de nuevo.", "Conectado. FlipKin Reader no pudo guardar la red."},
}

func (r *reader) wifiJoinWords() wifiJoinWords {
	if words, ok := wifiJoinTranslations[r.language]; ok {
		return words
	}
	return wifiJoinTranslations["pt"]
}

var (
	wifiForgetCancel  = image.Rect(margin, 1180, 596, 1308)
	wifiForgetConfirm = image.Rect(668, 1180, right, 1308)
	wifiPasswordEye   = image.Rect(1080, 336, right, 456)
	wifiJoinNotice    = image.Rect(margin, 460, right, 576)
)

func (f *wifiJoinForm) keyAt(point image.Point) (image.Rectangle, byte) {
	if f.network.saved {
		for _, area := range []image.Rectangle{wifiForgetCancel, wifiForgetConfirm} {
			if point.In(area) {
				return area, 0
			}
		}
		return image.Rectangle{}, 0
	}
	if point.In(keyboardSubmit) {
		return keyboardSubmit, 0
	}
	if f.network.security == wifiOpen {
		return image.Rectangle{}, 0
	}
	if point.In(wifiPasswordEye) {
		return wifiPasswordEye, 0
	}
	return f.keyboard.keyAt(point)
}

func paintWiFiEye(canvas *image.Gray, area image.Rectangle, visible bool, shade, background color.Gray) {
	bounds := image.Rect(0, 0, 48, 32).Add(image.Pt(area.Min.X+(area.Dx()-48)/2, area.Min.Y+(area.Dy()-32)/2))
	shape := vector.NewRasterizer(48, 32)
	shape.MoveTo(1, 16)
	shape.CubeTo(13, 0, 35, 0, 47, 16)
	shape.CubeTo(35, 33, 13, 33, 1, 16)
	shape.ClosePath()
	shape.Draw(canvas, bounds, image.NewUniform(shade), image.Point{})

	shape.Reset(48, 32)
	shape.MoveTo(7, 16)
	shape.CubeTo(17, 5, 31, 5, 41, 16)
	shape.CubeTo(31, 27, 17, 27, 7, 16)
	shape.ClosePath()
	shape.Draw(canvas, bounds, image.NewUniform(background), image.Point{})
	shape.Reset(48, 32)
	shape.MoveTo(30, 16)
	shape.CubeTo(30, 24, 18, 24, 18, 16)
	shape.CubeTo(18, 8, 30, 8, 30, 16)
	shape.ClosePath()
	shape.Draw(canvas, bounds, image.NewUniform(shade), image.Point{})
	if !visible {
		for i := -21; i <= 21; i++ {
			point := bounds.Min.Add(image.Pt(i+24, i+16))
			rect(canvas, image.Rect(-2, -2, 3, 3).Add(point), shade)
		}
	}
}

func (r *reader) paintWiFiJoinControls(canvas *image.Gray, pressed image.Rectangle) {
	form, style, labels := r.wifiJoin, r.style, r.wifiJoinWords()
	if form.network.saved {
		if r.wifiWork == nil {
			centeredButton(canvas, style.action, wifiForgetCancel, r.pairingText("Cancelar", "Cancel", "Cancelar"), pressed == wifiForgetCancel)
			primaryButton(canvas, style.action, wifiForgetConfirm, r.wifiForgetLabel(), pressed == wifiForgetConfirm)
		}
		return
	}
	if form.network.security != wifiOpen && keyboardInput.Overlaps(canvas.Bounds()) {
		border := 3
		if r.settingsNotice != "" && r.wifiWork == nil {
			border = 6
		}
		roundedAction(canvas, keyboardInput, 8, ink)
		roundedAction(canvas, keyboardInput.Inset(border), 5, white)
		text := strings.Repeat("•", len(form.password))
		if form.visible {
			text = string(form.password)
		}
		limit := wifiPasswordEye.Min.X - keyboardInput.Min.X - 43
		if measure(style.action, text) > limit {
			for measure(style.action, "…"+text) > limit {
				_, size := utf8.DecodeRuneInString(text)
				text = text[size:]
			}
			text = "…" + text
		}
		paintInputValue(canvas, style, text, 88)
		shade, background := ink, white
		if pressed == wifiPasswordEye {
			shade, background = white, ink
		}
		rect(canvas, wifiPasswordEye.Inset(border), background)
		rect(canvas, image.Rect(1080, 336, 1083, 456), ink)
		paintWiFiEye(canvas, wifiPasswordEye, form.visible, shade, background)
	}
	if r.wifiWork != nil {
		return
	}
	if keyboardSubmit.Overlaps(canvas.Bounds()) {
		primaryButton(canvas, style.action, keyboardSubmit, labels.connect, pressed == keyboardSubmit)
	}
	if form.network.security == wifiOpen || !keyboardArea.Overlaps(canvas.Bounds()) {
		return
	}
	form.keyboard.paint(canvas, style, labels.space, pressed)
}

func (r *reader) paintJoinNotice(canvas *image.Gray) {
	text := r.settingsNotice
	shade := ink
	if text == "" && r.wifiJoin.network.security != wifiOpen {
		text = r.pairingText("De 8 a 63 caracteres.", "8 to 63 characters.", "De 8 a 63 caracteres.")
		shade = muted
	}
	x := margin
	if r.settingsNotice != "" && r.wifiWork == nil {
		paintControlIcon(canvas, image.Rect(64, 474, 108, 518), iconAlert, ink)
		x = 124
	}
	for i, line := range wrap(r.style.settingsDetail, text, right-x) {
		write(canvas, r.style.settingsDetail, x, 501+i*38, line.text, shade)
	}
}

func (r *reader) wifiJoinCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style, labels := blank(), r.style, r.wifiJoinWords()
	form := r.wifiJoin
	if form.network.saved {
		paintSettingsHeader(canvas, style, r.pairingText("Esquecer rede Wi-Fi?", "Forget Wi-Fi network?", "¿Olvidar la red Wi-Fi?"))
		for i, line := range wrap(style.shelfHeading, form.network.name, right-margin) {
			write(canvas, style.shelfHeading, margin, 252+i*66, line.text, ink)
		}
		text := r.pairingText("O Kindle vai apagar esta rede salva.", "Your Kindle will remove this saved network.", "El Kindle eliminará esta red guardada.")
		if form.network.connected {
			text = r.pairingText("O Kindle vai se desconectar desta rede e apagar o perfil salvo.", "Your Kindle will disconnect from this network and remove its saved profile.", "El Kindle se desconectará de esta red y eliminará el perfil guardado.")
		}
		paintSettingsText(canvas, style, text, margin, 444, right-margin)
		paintSettingsText(canvas, style, r.settingsNotice, margin, 590, right-margin)
		r.paintWiFiJoinControls(canvas, pressed)
		if r.wifiWork == nil {
			footer(canvas, style, r.wifiWords().title, pressed == footerArea)
		}
		return canvas
	}
	paintSettingsHeader(canvas, style, labels.title)
	x := margin
	if form.network.security != wifiOpen {
		paintControlIcon(canvas, image.Rect(64, 214, 112, 262), iconLock, ink)
		x = 128
	}
	write(canvas, style.shelfHeading, x, 252, ellipsis(style.shelfHeading, form.network.name, right-x), ink)
	if form.network.security == wifiOpen {
		paintSettingsText(canvas, style, labels.open, margin, 405, right-margin)
	} else {
		write(canvas, style.settingsDetail, margin, 320, labels.password, muted)
	}
	r.paintWiFiJoinControls(canvas, pressed)
	r.paintJoinNotice(canvas)
	footer(canvas, style, r.wifiWords().title, pressed == footerArea)
	return canvas
}

func (r *reader) redrawWiFiJoin(ctx context.Context, pressed image.Rectangle, areas ...image.Rectangle) error {
	panel, ok := r.panel.(regionDisplay)
	if !ok {
		return r.present(ctx, r.wifiJoinCanvas(pressed), false)
	}
	if pressed.Empty() && r.refreshes+len(areas) > partialRefreshLimit {
		return r.present(ctx, r.wifiJoinCanvas(pressed), true)
	}
	for _, area := range areas {
		canvas := image.NewGray(area)
		rect(canvas, area, white)
		r.paintWiFiJoinControls(canvas, pressed)
		if area == wifiJoinNotice {
			r.paintJoinNotice(canvas)
		}
		if err := r.presentRegion(ctx, panel, canvas, area); err != nil {
			return err
		}
	}
	return nil
}

func (r *reader) pressWiFiJoinKey(ctx context.Context, point image.Point) (image.Rectangle, error) {
	if r.settings != settingsWiFiJoin || r.wifiWork != nil {
		return image.Rectangle{}, nil
	}
	area, _ := r.wifiJoin.keyAt(point)
	if area.Empty() {
		return area, nil
	}
	return area, r.redrawWiFiJoin(ctx, area, area)
}

func (r *reader) clearWiFiJoin() {
	if r.wifiJoin != nil {
		clear(r.wifiJoin.password)
		r.wifiJoin = nil
	}
}

func (r *reader) touchWiFiJoin(ctx context.Context, point image.Point) error {
	forgetting := r.wifiJoin.network.saved
	if forgetting && r.wifiWork != nil {
		return nil
	}
	if point.In(footerArea) || forgetting && point.In(wifiForgetCancel) {
		r.cancelWiFiWork()
		r.clearWiFiJoin()
		r.settings, r.settingsNotice = settingsWiFiNetworks, ""
		return r.show(ctx, false)
	}
	if r.wifiWork != nil {
		return nil
	}
	form := r.wifiJoin
	key, char := form.keyAt(point)
	if key.Empty() {
		return nil
	}
	hadNotice := r.settingsNotice != ""
	r.settingsNotice = ""
	areas := []image.Rectangle{key, keyboardInput}
	switch {
	case forgetting && key == wifiForgetConfirm:
		if r.network == nil {
			return nil
		}
		n, device := form.network, *r.network
		return r.runWiFiWork(ctx, r.pairingText("Esquecendo rede…", "Forgetting network…", "Olvidando la red…"), func(ctx context.Context) wifiResult {
			return n.forget(ctx, device)
		})
	case key == keyboardSubmit:
		password := string(form.password)
		if form.network.security != wifiOpen && !validWiFiPassword(password) {
			r.settingsNotice = r.wifiJoinWords().invalid
			return r.redrawWiFiJoin(ctx, image.Rectangle{}, keyboardSubmit, wifiJoinNotice, keyboardInput)
		}
		form.visible = false
		network, join := form.network, r.network.join
		return r.runWiFiWork(ctx, r.wifiWords().connecting, func(ctx context.Context) wifiResult {
			return wifiResult{connecting: true, target: network.name, err: join(ctx, network, password)}
		})
	case key == wifiPasswordEye:
		form.visible = !form.visible
		if !form.visible {
			return r.show(ctx, true)
		}
		areas = []image.Rectangle{keyboardInput}
	case key == keyShift:
		form.upper, form.symbols = !form.upper, false
		areas = []image.Rectangle{keyboardArea}
	case key == keySymbols:
		form.symbols = !form.symbols
		areas = []image.Rectangle{keyboardArea}
	case key == keyErase:
		if len(form.password) > 0 {
			form.password[len(form.password)-1] = 0
			form.password = form.password[:len(form.password)-1]
		}
	case len(form.password) == 64:
		areas = []image.Rectangle{key}
	case key == keySpace:
		form.password = append(form.password, ' ')
	case char != 0:
		form.password = append(form.password, char)
	default:
		return nil
	}
	if hadNotice {
		areas = append(areas, wifiJoinNotice)
		if key == keyShift || key == keySymbols {
			areas = append(areas, keyboardInput)
		}
	}
	return r.redrawWiFiJoin(ctx, image.Rectangle{}, areas...)
}

func (r *reader) wifiConnectedNotice(name string) string {
	return fmt.Sprintf(r.wifiJoinWords().connected, name)
}
