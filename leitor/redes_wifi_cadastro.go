package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"strconv"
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
	upper    bool
	symbols  bool
	visible  bool
}

type wifiJoinWords struct {
	title, password, open, connect, invalid, space, erase, connected, failed string
}

var wifiJoinTranslations = map[string]wifiJoinWords{
	"pt": {"Adicionar rede", "Senha do Wi-Fi", "Rede aberta", "Conectar", "Use de 8 a 63 caracteres ou uma chave de 64 dígitos hexadecimais.", "Espaço", "Apagar", "Conectado à rede %s", "Não foi possível conectar. Confira a senha e tente novamente."},
	"en": {"Add network", "Wi-Fi password", "Open network", "Connect", "Use 8–63 characters or a 64-digit hexadecimal key.", "Space", "Delete", "Connected to %s", "Could not connect. Check the password and try again."},
	"es": {"Agregar red", "Contraseña de Wi-Fi", "Red abierta", "Conectar", "Usa de 8 a 63 caracteres o una clave hexadecimal de 64 dígitos.", "Espacio", "Borrar", "Conectado a %s", "No se pudo conectar. Revisa la contraseña e inténtalo de nuevo."},
}

func (r *reader) wifiJoinWords() wifiJoinWords {
	if words, ok := wifiJoinTranslations[r.language]; ok {
		return words
	}
	return wifiJoinTranslations["pt"]
}

var (
	wifiPasswordField = image.Rect(margin, 454, right, 558)
	wifiPasswordEye   = image.Rect(right-106, 462, right-8, 550)
	wifiJoinKeyboard  = image.Rect(margin, 650, right, 1202)
	wifiJoinNotice    = image.Rect(margin, 1392, right, footerTop)
	wifiJoinSubmit    = image.Rect(margin, 1286, right, 1392)
	wifiJoinShift     = image.Rect(margin, 1100, margin+166, 1202)
	wifiJoinSymbols   = image.Rect(margin+180, 1100, margin+346, 1202)
	wifiJoinSpace     = image.Rect(margin+360, 1100, right-206, 1202)
	wifiJoinErase     = image.Rect(right-192, 1100, right, 1202)
)

func (f *wifiJoinForm) keys(visit func(string, image.Rectangle)) {
	rows := []string{"1234567890", "qwertyuiop", "asdfghjkl", "zxcvbnm"}
	if f.symbols {
		rows = []string{"1234567890", "!@#$%^&*()", "-_=+[]{}\\|", ";:'\",.<>/?`~"}
	}
	for i, row := range rows {
		if f.upper && !f.symbols {
			row = strings.ToUpper(row)
		}
		keyWidth := (right - margin - 8*(len(row)-1)) / max(len(row), 10)
		left := (width - (keyWidth*len(row) + 8*(len(row)-1))) / 2
		for j, key := range row {
			x, y := left+j*(keyWidth+8), 650+i*110
			visit(string(key), image.Rect(x, y, x+keyWidth, y+97))
		}
	}
}

func (f *wifiJoinForm) keyAt(point image.Point) (image.Rectangle, byte) {
	for _, area := range []image.Rectangle{wifiJoinSubmit, wifiPasswordEye, wifiJoinShift, wifiJoinSymbols, wifiJoinSpace, wifiJoinErase} {
		if point.In(area) && (f.network.security != wifiOpen || area == wifiJoinSubmit) {
			return area, 0
		}
	}
	if f.network.security == wifiOpen {
		return image.Rectangle{}, 0
	}
	var hit image.Rectangle
	var char byte
	f.keys(func(key string, area image.Rectangle) {
		if point.In(area) {
			hit, char = area, key[0]
		}
	})
	return hit, char
}

func paintWiFiEye(canvas *image.Gray, area image.Rectangle, visible bool, shade, background color.Gray) {
	bounds := image.Rect(0, 0, 48, 32).Add(image.Pt(area.Min.X+(area.Dx()-48)/2, area.Min.Y+(area.Dy()-32)/2))
	shape := vector.NewRasterizer(48, 32)
	shape.MoveTo(1, 16)
	if visible {
		shape.CubeTo(13, 0, 35, 0, 47, 16)
	} else {
		shape.CubeTo(13, 27, 35, 27, 47, 16)
	}
	shape.CubeTo(35, 33, 13, 33, 1, 16)
	shape.ClosePath()
	shape.Draw(canvas, bounds, image.NewUniform(shade), image.Point{})
	if !visible {
		return
	}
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
}

func (r *reader) paintWiFiJoinControls(canvas *image.Gray, pressed image.Rectangle) {
	form, style, labels := r.wifiJoin, r.style, r.wifiJoinWords()
	if form.network.security != wifiOpen && wifiPasswordField.Overlaps(canvas.Bounds()) {
		lightButtons.paint(canvas, wifiPasswordField, buttonReady)
		text := strings.Repeat("•", len(form.password))
		if form.visible {
			text = string(form.password)
		}
		limit := wifiPasswordEye.Min.X - wifiPasswordField.Min.X - 43
		if measure(style.ui, text) > limit {
			for measure(style.ui, "…"+text) > limit {
				_, size := utf8.DecodeRuneInString(text)
				text = text[size:]
			}
			text = "…" + text
		}
		write(canvas, style.ui, wifiPasswordField.Min.X+24, centeredBaseline(style.ui, wifiPasswordField), text, ink)
		shade, background := ink, white
		if pressed == wifiPasswordEye {
			shade, background = white, ink
		}
		rect(canvas, wifiPasswordEye, background)
		paintWiFiEye(canvas, wifiPasswordEye, form.visible, shade, background)
	}
	if r.wifiWork != nil {
		return
	}
	if wifiJoinSubmit.Overlaps(canvas.Bounds()) {
		centeredButton(canvas, style.ui, wifiJoinSubmit, labels.connect, pressed == wifiJoinSubmit)
	}
	if form.network.security == wifiOpen || !wifiJoinKeyboard.Overlaps(canvas.Bounds()) {
		return
	}
	form.keys(func(key string, area image.Rectangle) {
		if area.Overlaps(canvas.Bounds()) {
			centeredButton(canvas, style.ui, area, key, area == pressed)
		}
	})
	symbols := "#+="
	if form.symbols {
		symbols = "ABC"
	}
	for _, key := range []struct {
		area  image.Rectangle
		label string
	}{{wifiJoinShift, "ABC"}, {wifiJoinSymbols, symbols}, {wifiJoinSpace, labels.space}, {wifiJoinErase, labels.erase}} {
		if key.area.Overlaps(canvas.Bounds()) {
			active := key.area == wifiJoinShift && form.upper && !form.symbols
			centeredButton(canvas, style.ui, key.area, key.label, (key.area == pressed) != active)
		}
	}
}

func (r *reader) wifiJoinCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style, labels := blank(), r.style, r.wifiJoinWords()
	paintSettingsHeader(canvas, style, labels.title)
	form := r.wifiJoin
	write(canvas, style.shelfHeading, margin, 312, ellipsis(style.shelfHeading, form.network.name, right-margin), ink)
	if form.network.security == wifiOpen {
		paintSettingsText(canvas, style, labels.open, margin, 405, right-margin)
	} else {
		paintSettingsText(canvas, style, labels.password, margin, 423, right-margin)
	}
	r.paintWiFiJoinControls(canvas, pressed)
	paintSettingsText(canvas, style, r.settingsNotice, margin, 1440, right-margin)
	footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
	return canvas
}

func (r *reader) redrawWiFiJoin(ctx context.Context, pressed image.Rectangle, areas ...image.Rectangle) error {
	panel, ok := r.panel.(regionDisplay)
	if !ok {
		return r.panel.show(ctx, r.displayFrame(r.wifiJoinCanvas(pressed)), false)
	}
	for _, area := range areas {
		canvas := image.NewGray(area)
		rect(canvas, area, white)
		r.paintWiFiJoinControls(canvas, pressed)
		if area == wifiJoinNotice {
			paintSettingsText(canvas, r.style, r.settingsNotice, margin, 1440, right-margin)
		}
		if err := panel.showRegion(ctx, r.displayFrame(canvas), area); err != nil {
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
	if r.wifiWork != nil {
		return nil
	}
	form := r.wifiJoin
	key, char := form.keyAt(point)
	if key.Empty() && !point.In(footerArea) {
		return nil
	}
	hadNotice := r.settingsNotice != ""
	r.settingsNotice = ""
	areas := []image.Rectangle{key, wifiPasswordField}
	switch {
	case point.In(footerArea):
		r.clearWiFiJoin()
		r.settings = settingsWiFiNetworks
		return r.show(ctx, false)
	case key == wifiJoinSubmit:
		password := string(form.password)
		if form.network.security != wifiOpen && !validWiFiPassword(password) {
			r.settingsNotice = r.wifiJoinWords().invalid
			return r.redrawWiFiJoin(ctx, image.Rectangle{}, wifiJoinSubmit, wifiJoinNotice)
		}
		form.visible = false
		network, join := form.network, r.network.join
		return r.runWiFiWork(ctx, r.wifiWords().connecting, func(ctx context.Context) wifiResult {
			return wifiResult{connecting: true, target: network.name, err: join(ctx, network, password)}
		})
	case key == wifiPasswordEye:
		form.visible = !form.visible
		areas = []image.Rectangle{wifiPasswordField}
	case key == wifiJoinShift:
		form.upper, form.symbols = !form.upper, false
		areas = []image.Rectangle{wifiJoinKeyboard}
	case key == wifiJoinSymbols:
		form.symbols = !form.symbols
		areas = []image.Rectangle{wifiJoinKeyboard}
	case key == wifiJoinErase:
		if len(form.password) > 0 {
			form.password[len(form.password)-1] = 0
			form.password = form.password[:len(form.password)-1]
		}
	case len(form.password) == 64:
		areas = []image.Rectangle{key}
	case key == wifiJoinSpace:
		form.password = append(form.password, ' ')
	case char != 0:
		form.password = append(form.password, char)
	default:
		return nil
	}
	if hadNotice {
		areas = append(areas, wifiJoinNotice)
	}
	return r.redrawWiFiJoin(ctx, image.Rectangle{}, areas...)
}

func (r *reader) wifiConnectedNotice(name string) string {
	return fmt.Sprintf(r.wifiJoinWords().connected, name)
}

func oasisWiFiProfile(network wifiNetwork, password string) (string, error) {
	if !validWiFiName(network.name) || !network.security.canJoin() {
		return "", errors.New("tipo de rede indisponível")
	}
	name := strconv.Quote(network.name)
	if network.security == wifiOpen {
		return fmt.Sprintf("{essid=%s, smethod=\"open\", secured=\"no\", store_nw_user_pref=(0)}\n", name), nil
	}
	if !validWiFiPassword(password) {
		return "", errors.New("senha incompatível com WPA")
	}
	key := password
	if len(password) != 64 {
		derived, err := pbkdf2.Key(sha1.New, password, []byte(network.name), 4096, 32)
		if err != nil {
			return "", errors.New("não foi possível preparar a chave Wi-Fi")
		}
		key = hex.EncodeToString(derived)
		clear(derived)
	}
	method := "wpa2"
	if network.security == wifiWPA {
		method = "wpa"
	}
	return fmt.Sprintf("{essid=%s, smethod=%q, secured=\"yes\", psk=%q, store_nw_user_pref=(0)}\n", name, method, key), nil
}
