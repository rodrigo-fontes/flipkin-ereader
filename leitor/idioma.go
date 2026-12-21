package main

import (
	"context"
	"image"
)

var readerLanguages = [...]struct{ code, title string }{
	{"pt", "Português"}, {"en", "English"}, {"es", "Español"},
}

var deviceLanguageWords = map[string][3]string{
	"pt": {"Idioma", "Escolha o idioma da interface do FlipKin Reader.", "Não foi possível salvar o idioma."},
	"en": {"Language", "Choose the language for the FlipKin Reader interface.", "Could not save the language."},
	"es": {"Idioma", "Elige el idioma de la interfaz de FlipKin Reader.", "No se pudo guardar el idioma."},
}

func (r *reader) languageWords() [3]string {
	if labels, ok := deviceLanguageWords[r.language]; ok {
		return labels
	}
	return deviceLanguageWords["pt"]
}

func (r *reader) paintLanguages(canvas *image.Gray, pressed image.Rectangle) {
	for i, language := range readerLanguages {
		area := settingsRow(i)
		selected := language.code == r.language
		shade := lightButtons.paint(canvas, area, buttonPressState(selected || area == pressed))
		centeredText(canvas, r.style.action, area, language.title, centeredBaseline(r.style.action, area), shade)
		if selected {
			y := area.Min.Y + (area.Dy()-56)/2
			paintControlIcon(canvas, image.Rect(right-88, y, right-32, y+56), iconCheck, shade)
		}
	}
	footer(canvas, r.style, r.labels.lighting.back, pressed == footerArea)
}

func (r *reader) touchLanguages(ctx context.Context, point image.Point) error {
	if point.In(footerArea) {
		return r.selectSettings(ctx, settingsReady, footerArea)
	}
	for i, language := range readerLanguages {
		if !point.In(settingsRow(i)) {
			continue
		}
		prefs := loadReaderPreferences(r.data)
		prefs.Language = language.code
		r.settingsNotice = ""
		if err := saveReaderPreferences(r.data, prefs); err != nil {
			r.settingsNotice = r.languageWords()[2]
		} else {
			r.language, r.labels = language.code, translations[language.code]
			if r.shelf != nil {
				r.labels.home = r.labels.library
			}
		}
		return r.show(ctx, false)
	}
	return nil
}
