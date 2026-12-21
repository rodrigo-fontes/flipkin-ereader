package main

import (
	"context"
	"errors"
	"image"
	"strings"
	"unicode/utf8"
)

var (
	interpretSelectionButton = image.Rect(386, 0, 774, bodyArea.Min.Y)
	errInterpretPair         = errors.New("pareamento necessário")
	errInterpretConsent      = errors.New("aceite de IA necessário")
	errInterpretQuota        = errors.New("cota de IA atingida")
	errInterpretLength       = errors.New("trecho muito longo")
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

func (r *reader) openInterpretation(ctx context.Context) error {
	selection := selectionText(r.book, r.highlightDraft.value)
	if selection == "" {
		return nil
	}
	r.dictionary = dictionaryView{interpretation: true}
	r.settings = settingsDictionary
	if utf8.RuneCountInString(selection) > highlightMaxChars {
		return r.finishDictionary(ctx, dictionaryResult{err: errInterpretLength}, true)
	}
	if r.integrationSync == nil {
		return r.finishDictionary(ctx, dictionaryResult{err: errInterpretPair}, true)
	}
	device, err := loadPairedDevice(r.integrationSync.statePath)
	if err != nil || device.Token == "" {
		return r.finishDictionary(ctx, dictionaryResult{err: errInterpretPair}, true)
	}
	background, cancel := context.WithCancel(ctx)
	result := make(chan dictionaryResult, 1)
	r.dictionaryWork, r.dictionaryCancel = result, cancel
	if err := r.show(ctx, true); err != nil {
		r.cancelDictionary()
		return err
	}
	api := r.integrationSync.api
	language := r.language
	if language != "es" && language != "en" {
		language = "pt"
	}
	go func() {
		line, err := api.interpretSelection(background, device.Token, selection, language)
		result <- dictionaryResult{definitions: []string{line}, err: err}
	}()
	return nil
}

func (api *deviceAPI) interpretSelection(ctx context.Context, token, selection, language string) (string, error) {
	var result struct {
		State string `json:"situacao"`
		Text  string `json:"explicacao"`
	}
	err := api.post(ctx, "leitura/interpretacao", token, map[string]string{"trecho": selection, "idioma": language}, &result)
	if err != nil {
		return "", err
	}
	switch result.State {
	case "aceite_ia":
		return "", errInterpretConsent
	case "cota":
		return "", errInterpretQuota
	case "ok":
		if text := strings.TrimSpace(result.Text); text != "" {
			return text, nil
		}
	}
	return "", errors.New("interpretação indisponível")
}

func (r *reader) interpretationError(err error) string {
	switch {
	case errors.Is(err, errInterpretPair):
		return r.pairingText("Pareie o Reader com o FlipKin para interpretar um trecho.", "Pair Reader with FlipKin to interpret a passage.", "Vincula el Reader con FlipKin para interpretar un fragmento.")
	case errors.Is(err, errInterpretConsent):
		return r.pairingText("No app FlipKin, abra Ajustes e ative a IA.", "Open Settings in FlipKin and enable AI.", "Abre Ajustes en FlipKin y activa la IA.")
	case errors.Is(err, errInterpretQuota):
		return r.pairingText("A cota gratuita terminou. Tente mais tarde.", "The free quota is used up. Try again later.", "Se agotó la cuota gratuita. Inténtalo más tarde.")
	case errors.Is(err, errInterpretLength):
		return r.pairingText("Use um trecho de até 280 caracteres.", "Use a passage of up to 280 characters.", "Usa un fragmento de hasta 280 caracteres.")
	default:
		return r.pairingText("A interpretação está indisponível. Confira a conexão e tente novamente.", "Interpretation is unavailable. Check your connection and try again.", "La interpretación no está disponible. Comprueba tu conexión e inténtalo de nuevo.")
	}
}
