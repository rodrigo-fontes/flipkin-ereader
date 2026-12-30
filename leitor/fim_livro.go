package main

import (
	"context"
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/image/font"
)

var (
	finishConfirm   = image.Rect(212, 1364, width-212, 1488)
	finishReturn    = image.Rect(212, 1512, width-212, 1632)
	finishCoverSize = image.Pt(366, 462)
)

type bookFinish struct {
	confirmed bool
	notice    string
	cover     *image.Gray
}

func (r *reader) quickFinishArea() image.Rectangle {
	if !r.reading || r.book == nil || r.current < 0 || r.current >= len(r.pages) ||
		r.pages[r.current].progress < 9*fullReadingProgress/10 {
		return image.Rectangle{}
	}
	y := quickRotation.Max.Y + 20 + r.quickVolumeOffset()
	return image.Rect(margin, y, right, y+120)
}

func (r *reader) completionPath() string {
	return filepath.Join(r.data, r.book.key+".terminado")
}

func (r *reader) openBookFinish(ctx context.Context) error {
	source := sleepCoverSource{r.bookPath, r.book.coverPath}
	cover, ready := r.idleSleepCover.get(source)
	if ready && cover != nil {
		cover = fitShelfCover(cover, finishCoverSize)
	} else {
		cover = loadCoverContext(ctx, source.path, source.ref, finishCoverSize)
	}
	r.finishBook = bookFinish{confirmed: r.bookCompletionSaved(), cover: cover}
	r.settings = settingsBookFinish
	return r.show(ctx, true)
}

func (r *reader) finishConfirmLabel() string {
	return r.pairingText("Terminei este livro", "I finished this book", "Terminé este libro")
}

func (r *reader) bookFinishCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style := blank(), r.style
	paintMarkAt(canvas, style, image.Pt(width/2, 115), 388)
	rect(canvas, image.Rect(212, 184, width-212, 187), rule)

	headline := r.pairingText("Fim do livro", "End of book", "Fin del libro")
	action := r.finishConfirmLabel()
	if r.finishBook.confirmed {
		headline = r.pairingText("Você terminou", "You finished", "Terminaste")
		action = r.pairingText("Escolher o próximo", "Choose the next one", "Elegir el siguiente")
	}
	centeredText(canvas, style.finishTitle, canvas.Bounds(), headline, 312, ink)

	linked := r.sessionBookLinked()
	var pet *petPresentation
	var art *image.Gray
	var key string
	if r.finishBook.confirmed && linked && r.deviceOptions.restMode() == restPet {
		cache, classic, activeKey := r.integrationSync.restPet(r.bookPath, true)
		if classic != nil && cache.Presentation != nil {
			pet, art, key = cache.Presentation, classic, activeKey
			if pose := r.integrationSync.cachedPetArt(pet, "feliz", "parado"); pose != nil {
				art = pose
			}
		}
	}
	source := image.Rectangle{}
	if art != nil {
		source = petRestArt(art)
	}
	if source.Empty() {
		r.paintFinishCover(canvas)
	} else {
		paintRestSprite(canvas, art, source, image.Rect(248, 372, width-248, 722))
		if message := sessionVoices[r.language][pet.Species]["fim"]; message != "" {
			// A fala tem sua própria faixa. Uma ou duas linhas ocupam o
			// mesmo espaço entre a arte e o título, no eixo da tela.
			speech := image.Rect(208, 774, width-208, 898)
			lines := finishSpeechLines(style.detail, message, speech.Dx())
			const lineHeight = 48
			baseline := centeredBaseline(style.detail, speech) - (len(lines)-1)*lineHeight/2
			for i, line := range lines {
				centeredText(canvas, style.detail, speech, line, baseline+i*lineHeight, ink)
			}
		}
	}

	title := clippedLines(style.finishBook, r.book.title, width-224)
	for i, line := range title {
		centeredText(canvas, style.finishBook, canvas.Bounds(), line, 974+i*72, ink)
	}
	if r.book.author != "" {
		y := 974 + max(1, len(title))*72
		centeredText(canvas, style.detail, canvas.Bounds(), ellipsis(style.detail, r.book.author, width-224), y, ink)
	}

	if pet != nil && key != "" && key == pet.BookKey {
		r.paintFinishStats(canvas, pet.Book)
	}
	status := r.finishBook.notice
	if status == "" && !linked {
		status = r.pairingText("Vincule o livro no FlipKin para contar nas estatísticas.", "Link the book in FlipKin to count it in your stats.", "Vincula el libro en FlipKin para que cuente en tus estadísticas.")
	} else if status == "" && r.finishBook.confirmed {
		status = r.pairingText("Término salvo neste Reader.", "Finish saved on this Reader.", "Final guardado en este Reader.")
	}
	lines := clippedLines(style.detail, status, width-240)
	for i, line := range lines {
		centeredText(canvas, style.detail, canvas.Bounds(), line, 1308-(len(lines)-1-i)*46, ink)
	}
	primaryButton(canvas, style.action, finishConfirm, action, pressed == finishConfirm)
	shade := plainAction(canvas, finishReturn, pressed == finishReturn)
	centeredText(canvas, style.ui, finishReturn, r.pairingText("Voltar ao livro", "Back to the book", "Volver al libro"), centeredBaseline(style.ui, finishReturn), shade)
	if r.touchLocked {
		centeredText(canvas, style.detail, canvas.Bounds(), r.finishTouchLockedInstruction(), 1658, muted)
	}
	return canvas
}

func (r *reader) finishTouchLockedInstruction() string {
	return r.pairingText(
		"Toque bloqueado: bloqueie e acorde o aparelho para liberar.",
		"Touch locked: sleep and wake the device to unlock.",
		"Toque bloqueado: bloquea y despierta el Reader para liberarlo.")
}

func finishSpeechLines(face font.Face, message string, limit int) []string {
	lines := clippedLines(face, message, limit)
	if len(lines) != 2 {
		return lines
	}
	words := strings.Fields(message)
	best := limit
	for i := 1; i < len(words); i++ {
		first, second := strings.Join(words[:i], " "), strings.Join(words[i:], " ")
		a, b := measure(face, first), measure(face, second)
		widest := max(a, b)
		gap := widest - min(a, b)
		if widest <= limit && gap < best {
			lines[0], lines[1], best = first, second, gap
		}
	}
	return lines
}

func (r *reader) paintFinishCover(canvas *image.Gray) {
	if cover := r.finishBook.cover; cover != nil {
		const centerY = 628
		bottom := centerY + cover.Bounds().Dy()/2
		paintShelfCover(canvas, r.style, r.book.title, cover, image.Rect(0, 350, width, bottom), r.deviceOptions.Dark)
		return
	}
	// Livro fechado em tinta sólida, com lombada e corte das páginas.
	const x, y, w, h = 456, 460, 350, 360
	roundedAction(canvas, image.Rect(x, y, x+w, y+h), 17, ink)
	roundedAction(canvas, image.Rect(x+26, y+17, x+w-15, y+h-53), 8, white)
	rect(canvas, image.Rect(x+48, y+17, x+57, y+h-53), ink)
	rect(canvas, image.Rect(x+82, y+87, x+w-50, y+96), ink)
	rect(canvas, image.Rect(x+82, y+111, x+w-88, y+118), ink)
	rect(canvas, image.Rect(x+26, y+h-39, x+w-15, y+h-13), white)
	rect(canvas, image.Rect(x+40, y+h-28, x+w-24, y+h-24), rule)
}

func (r *reader) paintFinishStats(canvas *image.Gray, stats petReadingStats) {
	var values []string
	if stats.Days != nil && *stats.Days >= 0 {
		label := r.pairingText("%d dias", "%d days", "%d días")
		if *stats.Days == 1 {
			label = r.pairingText("%d dia", "%d day", "%d día")
		}
		values = append(values, fmt.Sprintf(label, *stats.Days))
	}
	if stats.Minutes != nil && *stats.Minutes >= 0 {
		values = append(values, fmt.Sprintf("%d min", *stats.Minutes))
	}
	if len(values) != 0 {
		centeredText(canvas, r.style.ui, canvas.Bounds(), strings.Join(values, "  ·  "), 1198, ink)
	}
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
		now := time.Now()
		if err := r.saveBookCompletion(now); err != nil {
			r.finishBook.notice = r.pairingText("Não foi possível salvar. Tente novamente.", "Couldn't save. Try again.", "No se pudo guardar. Inténtalo de nuevo.")
			return r.show(ctx, false)
		}
		r.finishBook.confirmed, r.finishBook.notice = true, ""
		r.finishReadingSession(now)
		r.recordJournalCompletion(now)
		return r.show(ctx, true)
	}
	return nil
}
