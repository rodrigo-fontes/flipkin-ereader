package main

import (
	"context"
	"errors"
	"image"
	"net/http"
	"strings"
	"unicode/utf8"
)

var (
	confirmSelectionAI       = image.Rect(margin, 665, right, 785)
	interpretSelectionButton = image.Rect(320, 0, 576, bodyArea.Min.Y)
	errInterpretPair         = errors.New("pareamento necessário")
	errInterpretUnavailable  = errors.New("interpretação indisponível")
	errInterpretConsent      = errors.New("aceite de IA necessário")
	errInterpretQuota        = errors.New("cota de IA atingida")
	errInterpretLength       = errors.New("trecho muito longo")
	errInterpretNetwork      = errors.New("Wi-Fi indisponível")
)

func selectionText(b *book, selection readingHighlight) string {
	if b == nil || !selection.validFor(b) {
		return ""
	}
	for _, section := range b.chapters {
		if section.href != selection.Start.Chapter {
			continue
		}
		var parts []string
		for i := selection.Start.Paragraph; i <= selection.End.Paragraph; i++ {
			text := section.paragraphs[i]
			if i == selection.End.Paragraph {
				text = text[:selection.End.Byte]
			}
			if i == selection.Start.Paragraph {
				text = text[selection.Start.Byte:]
			}
			parts = append(parts, text)
		}
		return strings.TrimSpace(strings.Join(parts, "\n"))
	}
	return ""
}

func (r *reader) canInterpretSelection() bool {
	return r.interpretationBlock() == ""
}

func (r *reader) interpretationBlock() string {
	text := r.pairingText
	switch {
	case r.integrationSync == nil || r.integrationSync.api == nil:
		return text("Serviço indisponível", "Service unavailable", "Servicio no disponible")
	case r.updateRequired:
		return text("Atualize o Reader", "Update Reader", "Actualiza el Reader")
	case r.integrationSync.device.Token == "":
		return text("Pareie com o app", "Pair with the app", "Empareja con la app")
	case r.airplane():
		return text("Desative o modo avião", "Turn off airplane mode", "Desactiva modo avión")
	case r.onlineBlock() != "":
		return text("Conecte-se ao Wi-Fi", "Connect to Wi-Fi", "Conéctate a Wi-Fi")
	}
	selected := selectionText(r.book, r.highlightDraft.value)
	if selected == "" {
		return text("Selecione um trecho", "Select a passage", "Selecciona un fragmento")
	}
	if utf8.RuneCountInString(selected) > highlightMaxChars {
		return text("Seleção longa demais", "Selection too long", "Selección demasiado larga")
	}
	return ""
}

func (r *reader) selectionAINotice() string {
	return r.pairingText(
		"O trecho vai ao Gemini gratuito, do Google, e pode sair do Brasil. O Google pode usá-lo para melhorar seus produtos, com revisão humana. Não envie dados pessoais ou sensíveis. Só para maiores de 18 anos.",
		"This passage goes to Google’s free Gemini service and may leave Brazil. Google may use it to improve its products, with human review. Do not send personal or sensitive data. For people 18 or older only.",
		"El fragmento va al Gemini gratuito, de Google, y puede salir de Brasil. Google puede usarlo para mejorar sus productos, con revisión humana. No envíes datos personales o sensibles. Solo para mayores de 18 años.",
	)
}

func (r *reader) openInterpretation(ctx context.Context) error {
	return r.openSelectionAI(ctx, false)
}

func (r *reader) openSelectionAI(ctx context.Context, translation bool) error {
	if !r.canInterpretSelection() {
		return nil
	}
	r.dictionary = dictionaryView{selectionAI: true, checkingSelectionAI: true, translation: translation}
	device, err := loadPairedDevice(r.integrationSync.statePath)
	if err != nil || device.Token == "" || !device.samePairing(r.integrationSync.device) {
		r.settings = settingsDictionary
		return r.finishDictionary(ctx, dictionaryResult{err: errInterpretPair}, true)
	}
	r.dictionary.selectionAIPair = device
	api, route := r.integrationSync.api, selectionAIRoute(translation)
	return r.startLocalLookup(ctx, func(ctx context.Context) dictionaryResult {
		return dictionaryResult{err: api.checkSelectionAI(ctx, route, device.Token)}
	})
}

func (r *reader) sendSelectionAI(ctx context.Context) error {
	if !r.dictionary.confirmSelectionAI || (r.dictionary.translation && r.dictionary.translationLanguage == "") {
		return nil
	}
	r.dictionary.confirmSelectionAI = false
	if !r.canInterpretSelection() {
		r.dictionary.notice = r.interpretationBlock()
		return r.show(ctx, false)
	}
	selection := selectionText(r.book, r.highlightDraft.value)
	device, err := loadPairedDevice(r.integrationSync.statePath)
	if err != nil || device.Token == "" || (!device.samePairing(r.integrationSync.device) || !device.samePairing(r.dictionary.selectionAIPair)) {
		return r.finishDictionary(ctx, dictionaryResult{err: errInterpretPair}, true)
	}
	background, cancel := context.WithCancel(ctx)
	result := make(chan dictionaryResult, 1)
	r.dictionaryWork, r.dictionaryCancel = result, cancel
	if err := r.show(ctx, false); err != nil {
		r.cancelDictionary()
		return err
	}
	api := r.integrationSync.api
	network, labels := *r.network, r.labels
	translation := r.dictionary.translation
	language := r.language
	if language != "es" && language != "en" {
		language = "pt"
	}
	if translation {
		language = r.dictionary.translationLanguage
	}
	go func() {
		network.refresh(background)
		if background.Err() != nil || network.wifiBlock(labels) != "" {
			result <- dictionaryResult{err: errInterpretNetwork}
			return
		}
		line, err := api.requestSelectionAI(background, selectionAIRoute(translation), device.Token, selection, language)
		result <- dictionaryResult{definitions: []string{line}, err: err}
	}()
	return nil
}

func selectionAIRoute(translation bool) string {
	if translation {
		return "leitura/traducao"
	}
	return "leitura/interpretacao"
}

func (api *deviceAPI) checkSelectionAI(ctx context.Context, route, token string) error {
	var allowed struct {
		State string `json:"situacao"`
	}
	if err := api.request(ctx, http.MethodGet, route, token, nil, &allowed); err != nil {
		return err
	}
	switch allowed.State {
	case "aceite_ia":
		return errInterpretConsent
	case "cota":
		return errInterpretQuota
	case "disponivel":
		return nil
	default:
		return errInterpretUnavailable
	}
}

func (api *deviceAPI) requestSelectionAI(ctx context.Context, route, token, selection, language string) (string, error) {
	translation := route == selectionAIRoute(true)

	var result struct {
		State       string `json:"situacao"`
		Explanation string `json:"explicacao"`
		Translation string `json:"traducao"`
	}
	payload := map[string]any{"trecho": selection, "idioma": language, "aceite_gemini_gratuito": true}
	if translation {
		payload["finalidade"] = "traducao"
	}
	err := api.post(ctx, route, token, payload, &result)
	if err != nil {
		return "", err
	}
	switch result.State {
	case "aceite_ia":
		return "", errInterpretConsent
	case "cota":
		return "", errInterpretQuota
	case "ok":
		text := result.Explanation
		if translation {
			text = result.Translation
		}
		if text := strings.TrimSpace(text); text != "" {
			return text, nil
		}
	}
	return "", errInterpretUnavailable
}

func (r *reader) interpretationError(err error) string {
	switch {
	case errors.Is(err, errInterpretPair), errors.Is(err, deviceHTTPError(http.StatusUnauthorized)):
		if r.dictionary.translation {
			return r.pairingText("Pareie o Reader com o FlipKin para traduzir um trecho.", "Pair Reader with FlipKin to translate a passage.", "Vincula el Reader con FlipKin para traducir un fragmento.")
		}
		return r.pairingText("Pareie o Reader com o FlipKin para interpretar um trecho.", "Pair Reader with FlipKin to interpret a passage.", "Vincula el Reader con FlipKin para interpretar un fragmento.")
	case errors.Is(err, errInterpretConsent):
		return r.pairingText("No app FlipKin, abra Ajustes e ative a IA.", "Open Settings in FlipKin and enable AI.", "Abre Ajustes en FlipKin y activa la IA.")
	case errors.Is(err, errInterpretQuota):
		return r.pairingText("A cota gratuita terminou. Tente mais tarde.", "The free quota is used up. Try again later.", "Se agotó la cuota gratuita. Inténtalo más tarde.")
	case errors.Is(err, errInterpretLength):
		return r.pairingText("Use um trecho de até 280 caracteres.", "Use a passage of up to 280 characters.", "Usa un fragmento de hasta 280 caracteres.")
	case errors.Is(err, deviceHTTPError(http.StatusUpgradeRequired)):
		return r.updateMessage()
	case errors.Is(err, errInterpretNetwork):
		return r.labels.controls.connectNeeded
	default:
		if r.dictionary.translation {
			return r.pairingText("A tradução está indisponível no FlipKin.", "Translation is unavailable on FlipKin.", "La traducción no está disponible en FlipKin.")
		}
		return r.pairingText("A interpretação está indisponível no FlipKin.", "Interpretation is unavailable on FlipKin.", "La interpretación no está disponible en FlipKin.")
	}
}
