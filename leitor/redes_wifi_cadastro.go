package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"strconv"
	"strings"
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

func (r *reader) wifiJoinCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style, labels := blank(), r.style, r.wifiJoinWords()
	paintSettingsHeader(canvas, style, labels.title)
	form := r.wifiJoin
	write(canvas, style.shelfHeading, margin, 312, ellipsis(style.shelfHeading, form.network.name, right-margin), ink)
	if form.network.security == wifiOpen {
		paintSettingsText(canvas, style, labels.open, margin, 405, right-margin)
	} else {
		paintSettingsText(canvas, style, labels.password, margin, 423, right-margin)
		mask := strings.Repeat("•", len(form.password))
		centeredButton(canvas, style.ui, wifiPasswordField, mask, false)
		if r.wifiWork == nil {
			form.keys(func(key string, area image.Rectangle) { centeredButton(canvas, style.ui, area, key, area == pressed) })
			centeredButton(canvas, style.ui, wifiJoinShift, "ABC", form.upper && !form.symbols)
			symbols := "#+="
			if form.symbols {
				symbols = "ABC"
			}
			centeredButton(canvas, style.ui, wifiJoinSymbols, symbols, false)
			centeredButton(canvas, style.ui, wifiJoinSpace, labels.space, pressed == wifiJoinSpace)
			centeredButton(canvas, style.ui, wifiJoinErase, labels.erase, pressed == wifiJoinErase)
		}
	}
	if r.wifiWork == nil {
		centeredButton(canvas, style.ui, wifiJoinSubmit, labels.connect, pressed == wifiJoinSubmit)
	}
	paintSettingsText(canvas, style, r.settingsNotice, margin, 1440, right-margin)
	footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
	return canvas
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
	r.settingsNotice = ""
	switch {
	case point.In(footerArea):
		r.clearWiFiJoin()
		r.settings = settingsWiFiNetworks
		return r.show(ctx, false)
	case point.In(wifiJoinSubmit):
		password := string(form.password)
		if form.network.security != wifiOpen && !validWiFiPassword(password) {
			r.settingsNotice = r.wifiJoinWords().invalid
			return r.show(ctx, false)
		}
		network, join := form.network, r.network.join
		return r.runWiFiWork(ctx, r.wifiWords().connecting, func(ctx context.Context) wifiResult {
			return wifiResult{connecting: true, target: network.name, err: join(ctx, network, password)}
		})
	case form.network.security == wifiOpen:
		return nil
	case point.In(wifiJoinShift):
		form.upper, form.symbols = !form.upper, false
	case point.In(wifiJoinSymbols):
		form.symbols = !form.symbols
	case point.In(wifiJoinSpace) && len(form.password) < 64:
		form.password = append(form.password, ' ')
	case point.In(wifiJoinErase) && len(form.password) > 0:
		form.password[len(form.password)-1] = 0
		form.password = form.password[:len(form.password)-1]
	default:
		form.keys(func(key string, area image.Rectangle) {
			if point.In(area) && len(form.password) < 64 {
				form.password = append(form.password, key[0])
			}
		})
	}
	return r.show(ctx, false)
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
