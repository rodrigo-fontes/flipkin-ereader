package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"time"
)

var finishConfirm = image.Rect(margin, 1352, right, 1472)
var finishReturn = image.Rect(margin, 1504, margin+552, 1624)

type bookFinish struct {
	confirmed bool
	notice    string
}

func (r *reader) quickFinishArea() image.Rectangle {
	if !r.reading || r.book == nil || r.current < 0 || r.current >= len(r.pages) ||
		r.pages[r.current].progress < 9*fullReadingProgress/10 {
		return image.Rectangle{}
	}
	y := 800 + r.quickVolumeOffset()
	if r.bluetooth != nil {
		y += 156
	}
	return image.Rect(margin, y, right, y+120)
}

func (r *reader) completionPath() string {
	return filepath.Join(r.data, r.book.key+".terminado")
}

func (r *reader) openBookFinish(ctx context.Context) error {
	_, err := os.Stat(r.completionPath())
	r.finishBook = bookFinish{confirmed: err == nil}
	r.settings = settingsBookFinish
	return r.show(ctx, true)
}

func (r *reader) finishConfirmLabel() string {
	return r.pairingText("Terminei este livro", "I finished this book", "Terminé este libro")
}

func (r *reader) bookFinishCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style := blank(), r.style
	paintMark(canvas, style)
	rect(canvas, image.Rect(margin, deviceHeaderRuleY, right, deviceHeaderRuleY+2), rule)
	activePet, linked := false, r.sessionBookLinked()
	if r.finishBook.confirmed && linked && r.deviceOptions.restMode() == restPet {
		if cache, canvasPet, key := r.integrationSync.restPet(r.bookPath, true); canvasPet != nil && cache.Presentation != nil {
			activePet = r.paintFinishPet(canvas, cache.Presentation, canvasPet, key)
		}
	}
	if !activePet {
		paintControlIcon(canvas, image.Rect(420, 436, 844, 860), iconReading, ink)
		bubble := image.Rect(margin, 264, right, 400)
		petRestPanel(canvas, bubble)
		message := r.pairingText("Você chegou ao fim. Quer marcar este livro como terminado?",
			"You reached the end. Mark this book as finished?", "Llegaste al final. ¿Quieres marcar este libro como terminado?")
		if r.finishBook.confirmed {
			message = r.pairingText("Livro marcado como terminado.", "Book marked as finished.", "Libro marcado como terminado.")
		}
		for i, line := range clippedLines(style.detail, message, bubble.Dx()-72) {
			centeredText(canvas, style.detail, bubble, line, 322+i*44, ink)
		}
	}
	headline := r.pairingText("Fim do livro", "End of book", "Fin del libro")
	if r.finishBook.confirmed {
		headline = r.pairingText("Você terminou", "You finished", "Terminaste")
	}
	centeredText(canvas, style.shelfHeading, canvas.Bounds(), headline, 952, ink)
	for i, line := range clippedLines(style.action, r.book.title, right-margin) {
		centeredText(canvas, style.action, canvas.Bounds(), line, 1020+i*48, ink)
	}
	centeredText(canvas, style.detail, canvas.Bounds(), ellipsis(style.detail, r.book.author, right-margin), 1128, muted)

	action := r.finishConfirmLabel()
	if r.finishBook.confirmed {
		action = r.pairingText("Escolher o próximo", "Choose the next one", "Elegir el siguiente")
	}
	status := r.finishBook.notice
	if status == "" && !linked {
		status = r.pairingText("Para contar nas estatísticas, vincule o livro no FlipKin.", "Link the book in FlipKin to count it in your stats.", "Vincula el libro en FlipKin para que cuente en tus estadísticas.")
	} else if status == "" && r.finishBook.confirmed {
		status = r.pairingText("Término salvo no Reader.", "Finish saved on the Reader.", "Final guardado en el Reader.")
	}
	if status != "" {
		centeredText(canvas, style.detail, canvas.Bounds(), ellipsis(style.detail, status, right-margin), 1335, muted)
	}
	primaryButton(canvas, style.action, finishConfirm, action, pressed == finishConfirm)
	centeredButton(canvas, style.ui, finishReturn, r.pairingText("Voltar ao livro", "Back to the book", "Volver al libro"), pressed == finishReturn)
	return canvas
}

func (r *reader) paintFinishPet(canvas *image.Gray, pet *petPresentation, art *image.Gray, key string) bool {
	style := r.style
	bubble := image.Rect(margin, 264, right, 400)
	petRestPanel(canvas, bubble)
	message := r.pairingText("Mais uma história completa!", "Another story finished!", "¡Otra historia terminada!")
	if speech := sessionVoices[r.language][pet.Species]["fim"]; speech != "" {
		message = speech
	}
	centeredText(canvas, style.label, canvas.Bounds(), r.pairingText("PRATO LIMPO", "CLEAN PLATE", "PLATO LIMPIO"), 232, ink)
	for i, line := range clippedLines(style.detail, message, bubble.Dx()-72) {
		centeredText(canvas, style.detail, bubble, line, 322+i*44, ink)
	}
	if pose := r.integrationSync.cachedPetArt(pet, "feliz", "parado"); pose != nil {
		art = pose
	}
	paintRestSprite(canvas, art, petRestArt(art), image.Rect(240, 432, 1024, 880))
	stats := []restCard{
		{r.pairingText("DIAS", "DAYS", "DÍAS"), "—"},
		{r.pairingText("HORAS", "HOURS", "HORAS"), "—"},
		{r.pairingText("PÁGINAS", "PAGES", "PÁGINAS"), "—"},
	}
	if key != "" && key == pet.BookKey {
		if pet.Book.Days != nil && *pet.Book.Days >= 0 {
			stats[0].value = fmt.Sprint(*pet.Book.Days)
		}
		if pet.Book.Minutes != nil && *pet.Book.Minutes >= 0 {
			stats[1].value = fmt.Sprintf("%.1f h", float64(*pet.Book.Minutes)/60)
		}
	}
	for i, card := range stats {
		x := margin + i*380
		petRestPanel(canvas, image.Rect(x, 1160, x+358, 1288))
		write(canvas, style.label, x+24, 1218, card.title, ink)
		write(canvas, style.shelfHeading, x+24, 1268, card.value, ink)
	}
	return true
}

func (r *reader) touchBookFinish(ctx context.Context, point image.Point) error {
	switch {
	case point.In(finishReturn):
		if err := r.confirmSetting(ctx, finishReturn); err != nil {
			return err
		}
		r.settings = settingsClosed
		return r.show(ctx, true)
	case point.In(finishConfirm):
		if err := r.confirmSetting(ctx, finishConfirm); err != nil {
			return err
		}
		if r.finishBook.confirmed {
			r.settings = settingsClosed
			return r.openHome(ctx, time.Time{}, true)
		}
		if err := writeAtomic(r.data, r.completionPath(), func(file *os.File) error {
			_, err := file.WriteString("1\n")
			return err
		}); err != nil {
			r.finishBook.notice = r.pairingText("Não foi possível salvar. Tente novamente.", "Couldn't save. Try again.", "No se pudo guardar. Inténtalo de nuevo.")
			return r.show(ctx, false)
		}
		r.finishBook = bookFinish{confirmed: true}
		r.finishReadingSession(time.Now())
		return r.show(ctx, true)
	}
	return nil
}
