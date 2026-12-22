package main

import "image"

var (
	translateSelectionButton = image.Rect(576, 0, 832, bodyArea.Min.Y)
	confirmTranslation       = image.Rect(margin, 875, right, 995)
	translationLanguages     = []struct {
		code, label string
		button      image.Rectangle
	}{
		{"pt", "Português", image.Rect(margin, 720, 370, 820)},
		{"en", "English", image.Rect(386, 720, 774, 820)},
		{"es", "Español", image.Rect(790, 720, right, 820)},
	}
)

func (r *reader) paintTranslationConsent(canvas *image.Gray) {
	style := r.style
	paintSettingsHeader(canvas, style, r.pairingText("Tradução", "Translation", "Traducción"))
	message := r.pairingText(
		"Para traduzir, o trecho selecionado será enviado ao Gemini gratuito. O Google pode usar esse conteúdo para melhorar seus produtos, inclusive com revisão humana. Evite enviar dados pessoais ou sensíveis.",
		"To translate, the selected passage will be sent to Gemini’s free service. Google may use this content to improve its products, including through human review. Avoid sending personal or sensitive information.",
		"Para traducir, el fragmento seleccionado se enviará al servicio gratuito de Gemini. Google puede usar ese contenido para mejorar sus productos, incluida la revisión humana. Evita enviar datos personales o sensibles.",
	)
	for i, row := range wrap(style.detail, message, right-margin) {
		write(canvas, style.detail, margin, 330+i*58, row.text, ink)
	}
	write(canvas, style.ui, margin, 680, r.pairingText("Traduzir para", "Translate into", "Traducir a"), ink)
	for _, language := range translationLanguages {
		if language.code == r.dictionary.translationLanguage {
			selectedButton(canvas, style.ui, language.button, language.label, false)
		} else {
			centeredButton(canvas, style.ui, language.button, language.label, false)
		}
	}
	label := r.pairingText("Aceito e quero traduzir", "Agree and translate", "Acepto y quiero traducir")
	if r.dictionary.translationLanguage == "" {
		shade := lightButtons.paint(canvas, confirmTranslation, buttonDisabled)
		centeredText(canvas, style.action, confirmTranslation, label, centeredBaseline(style.action, confirmTranslation), shade)
	} else {
		primaryButton(canvas, style.action, confirmTranslation, label, false)
	}
	footer(canvas, style, r.labels.cancel, false)
}
