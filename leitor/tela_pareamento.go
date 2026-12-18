package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"
)

const readerProductName = "FlipKin Reader"

var (
	pairVerify = image.Rect(margin, 910, right, 1020)
	pairBack   = image.Rect(margin, 1060, right, 1170)
)

type pairingForm struct {
	request pairingRequest
	expires time.Time
}

type wingPairResult struct {
	request  pairingRequest
	expires  time.Time
	exchange pairingExchange
	err      error
}

func (r *reader) pairingText(pt, en, es string) string { return shelfText(r.labels, pt, en, es) }

func (r *reader) pairCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	words := r.pairingText
	paintSettingsHeader(canvas, r.style, words("Conectar app", "Connect app", "Conectar aplicación"))
	paintSettingsText(canvas, r.style, words("No FlipKin, abra Ajustes e escolha Parear FlipKin Reader. Digite o código abaixo.", "In FlipKin, open Settings and choose Pair FlipKin Reader. Enter the code below.", "En FlipKin, abre Ajustes y elige Vincular FlipKin Reader. Introduce el código."), margin, 310, right-margin)
	form := r.pairing
	hasCode := len(form.request.Code) == 8
	if hasCode {
		code := form.request.Code[:4] + "  –  " + form.request.Code[4:]
		centeredText(canvas, r.style.shelfHeading, image.Rect(margin, 451, right, 604), code, 566, ink)
		centeredText(canvas, r.style.ui, image.Rect(margin, 620, right, 705), words("O código é válido por 10 minutos", "The code is valid for 10 minutes", "El código es válido por 10 minutos"), 672, muted)
		paintSettingsText(canvas, r.style, words("Depois de conferir o código, toque em Conectar no FlipKin.", "After checking the code, select Connect in FlipKin.", "Después de revisar el código, toca Conectar en FlipKin."), margin, 776, right-margin)
	}
	var label string
	switch {
	case r.pairingWork != nil && hasCode:
		label = words("Conectando…", "Connecting…", "Conectando…")
	case r.pairingWork != nil:
		label = words("Gerando código…", "Generating code…", "Generando código…")
	case hasCode:
		label = words("Já confirmei no app", "I confirmed in the app", "Ya confirmé en la aplicación")
	default:
		label = words("Gerar código", "Generate code", "Generar código")
	}
	centeredButton(canvas, r.style.action, pairVerify, label, pressed == pairVerify)
	centeredButton(canvas, r.style.action, pairBack, r.labels.cancel, false)
	paintSettingsText(canvas, r.style, r.settingsNotice, margin, 1260, right-margin)
	return canvas
}

func (r *reader) needsPairing() bool {
	return r.integrationSync != nil && r.integrationSync.device.Token == ""
}

func (r *reader) startWingPairing(ctx context.Context) error {
	r.cancelQuickProbe()
	r.pairingBack = r.settings
	r.settings = settingsPairing
	r.pairing = pairingForm{}
	return r.requestWingPairing(ctx, false)
}

func (r *reader) requestWingPairing(ctx context.Context, verify bool) error {
	if r.pairingWork != nil || !r.needsPairing() {
		return nil
	}
	form := r.pairing
	if verify && !time.Now().Before(form.expires) {
		r.pairing = pairingForm{}
		r.settingsNotice = r.pairingText("O código expirou. Gere outro.", "The code expired. Generate a new one.", "El código expiró. Genera uno nuevo.")
		return r.show(ctx, false)
	}
	api := r.integrationSync.api
	id := r.integrationSync.device.DeviceID
	background, cancel := context.WithCancel(ctx)
	results := make(chan wingPairResult, 1)
	r.pairingWork, r.pairingCancel = results, cancel
	r.settingsNotice = ""
	if err := r.show(ctx, false); err != nil {
		r.cancelWingPairing()
		return err
	}
	go func() {
		var result wingPairResult
		if verify {
			result.exchange, result.err = api.exchangePairing(background, id, form.request.WaitSecret)
		} else {
			started := time.Now()
			result.request, result.err = api.startPairing(background, id, readerProductName)
			if result.err == nil {
				result.expires = started.Add(result.request.Expires.Sub(result.request.ServerTime))
			}
		}
		results <- result
	}()
	return nil
}

func (r *reader) cancelWingPairing() {
	if r.pairingCancel != nil {
		r.pairingCancel()
	}
	r.pairingWork, r.pairingCancel = nil, nil
	r.pairing = pairingForm{}
}

func (r *reader) touchWingPairing(ctx context.Context, point image.Point) error {
	if point.In(pairBack) {
		r.cancelWingPairing()
		r.settings, r.settingsNotice = r.pairingBack, ""
		return r.show(ctx, false)
	}
	if point.In(pairVerify) && r.pairingWork == nil {
		if err := r.confirmSetting(ctx, pairVerify); err != nil {
			return err
		}
		return r.requestWingPairing(ctx, r.pairing.request.Code != "")
	}
	return nil
}

func (r *reader) completeWingPairing(ctx context.Context, result wingPairResult, redraw bool) error {
	if r.pairingCancel != nil {
		r.pairingCancel()
	}
	r.pairingWork, r.pairingCancel = nil, nil
	if r.settings != settingsPairing {
		return nil
	}
	words := r.pairingText
	r.settingsNotice = ""
	switch {
	case errors.Is(result.err, errUpdateReader):
		return r.showUpdate(ctx, redraw)
	case result.err != nil:
		stage := "gerar código"
		if r.pairing.request.Code != "" {
			stage = "verificar conexão"
		}
		r.recordProof("pareamento do FlipKin Reader (%s): falha", stage)
		var status deviceHTTPError
		if errors.As(result.err, &status) {
			r.settingsNotice = fmt.Sprintf(words("O servidor do FlipKin respondeu com erro %d. Tente de novo.", "The FlipKin server returned error %d. Try again.", "El servidor de FlipKin devolvió el error %d. Inténtalo de nuevo."), status)
		} else {
			r.settingsNotice = words("Não foi possível concluir a comunicação com o FlipKin. Verifique o Wi-Fi e tente de novo.", "Could not complete the connection to FlipKin. Check Wi-Fi and try again.", "No se pudo completar la conexión con FlipKin. Comprueba el Wi-Fi e inténtalo de nuevo.")
		}
	case result.request.Code != "":
		r.recordProof("pareamento do FlipKin Reader: pedido recebido")
		r.pairing = pairingForm{request: result.request, expires: result.expires}
	case result.exchange.Status == "pareado":
		if err := r.installWingPairing(result.exchange); err != nil {
			r.settingsNotice = words("Não foi possível salvar a conexão.", "Could not save the connection.", "No se pudo guardar la conexión.")
			r.pairing = pairingForm{}
		} else {
			r.cancelWingPairing()
			r.settings = r.pairingBack
			if r.settings == settingsAutoSync {
				r.startAccountProfile(ctx)
			}
			r.settingsNotice = words("Aparelho conectado. Toque em Sincronizar.", "Device connected. Tap Sync.", "Dispositivo conectado. Toca Sincronizar.")
		}
	case result.exchange.Status == "aguardando":
		r.recordProof("pareamento do FlipKin Reader: API confirmou pedido aguardando o app")
		r.settingsNotice = words("Falta tocar em Conectar na tela com o nome do FlipKin Reader. Seu código continua válido.", "Select Connect on the screen that shows the FlipKin Reader name. Your code is still valid.", "Toca Conectar en la pantalla que muestra el nombre del FlipKin Reader. Tu código sigue activo.")
	case result.exchange.Status == "bloqueado":
		r.pairing = pairingForm{}
		r.settingsNotice = fmt.Sprintf(words("Tente novamente em %d segundos.", "Try again in %d seconds.", "Vuelve a intentarlo en %d segundos."), result.exchange.RetryAfter)
	default:
		r.recordProof("pareamento do FlipKin Reader: API não confirmou um pedido ativo")
		r.pairing = pairingForm{}
		r.settingsNotice = words("O código expirou ou já foi usado. Gere outro.", "The code expired or was used. Generate a new one.", "El código expiró o ya se usó. Genera uno nuevo.")
	}
	if redraw {
		return r.show(ctx, false)
	}
	return nil
}

func (r *reader) installWingPairing(result pairingExchange) error {
	client := r.integrationSync
	unlock, err := lockOfflineQueue(filepath.Dir(client.statePath))
	if err != nil {
		return err
	}
	defer unlock()
	current, err := loadPairedDevice(client.statePath)
	if err != nil {
		return err
	}
	if current.DeviceID != client.device.DeviceID || strings.TrimSpace(current.Token) != "" {
		return errors.New("pareamento local mudou")
	}
	clock := current.deviceClock
	current = result.pairedDevice(current.DeviceID, readerProductName)
	current.deviceClock = clock
	if err := storePairedDevice(client.statePath, current); err != nil {
		return err
	}
	client.device = current
	client.quotaUntil = time.Time{}
	return nil
}
