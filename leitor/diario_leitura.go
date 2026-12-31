package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	resize "golang.org/x/image/draw"
)

const readingJournalFile = "meu-ano.json"

type journalData struct {
	Recording                  bool
	Days                       map[string]bool
	Completed                  map[string]int
	Postcards                  []time.Time
	ShareAccount, SharePairing string
	DayAccounts, BookAccounts  map[string]string
	PostcardShares             map[string]journalPostcardShare
}

type readingJournal struct {
	data                 journalData
	selected, year, page int
	annual, loaded       bool
	readErr, writeErr    error
	sharing              bool
	shareNotice          string
	shareWork            chan error
	shareCancel          context.CancelFunc
}

var (
	suggestionsPostcards = image.Rect(margin, 1250, 422, 1370)
	suggestionsYear      = image.Rect(442, 1250, 822, 1370)
	journalAction        = image.Rect(margin, 1300, right, 1420)
)

func (j *readingJournal) load(dir string) {
	if j.loaded || dir == "" {
		return
	}
	j.loaded = true
	file, err := os.Open(filepath.Join(dir, readingJournalFile))
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err == nil {
		defer file.Close()
		err = json.NewDecoder(io.LimitReader(file, 8<<20)).Decode(&j.data)
	}
	j.readErr = err
}

func (j *readingJournal) recording() bool {
	return j.readErr == nil && j.data.Recording
}

func (j *readingJournal) save(dir string) error {
	if j.readErr != nil {
		return j.readErr
	}
	j.writeErr = writeAtomic(dir, filepath.Join(dir, readingJournalFile), func(file *os.File) error {
		return json.NewEncoder(file).Encode(j.data)
	})
	return j.writeErr
}

func (r *reader) recordReadingDay(end time.Time) {
	j := &r.readingJournal
	day := end.Format(time.DateOnly)
	if !j.recording() || j.data.Days[day] {
		return
	}
	if j.data.Days == nil {
		j.data.Days = make(map[string]bool)
	}
	j.data.Days[day] = true
	if account := r.journalShareAccount(); account != "" {
		if j.data.DayAccounts == nil {
			j.data.DayAccounts = make(map[string]string)
		}
		j.data.DayAccounts[day] = account
	}
	if err := j.save(r.data); err != nil {
		delete(j.data.Days, day)
		delete(j.data.DayAccounts, day)
		log.Print("não foi possível guardar o dia de leitura")
	}
}

func (r *reader) recordJournalCompletion(when time.Time) {
	j := &r.readingJournal
	if !j.recording() || r.book == nil {
		return
	}
	if j.data.Completed == nil {
		j.data.Completed = make(map[string]int)
	}
	key := fmt.Sprintf("%d/%s", when.Year(), r.book.key)
	if _, exists := j.data.Completed[key]; exists {
		return
	}
	j.data.Completed[key] = when.Year()
	if account := r.journalShareAccount(); account != "" {
		if j.data.BookAccounts == nil {
			j.data.BookAccounts = make(map[string]string)
		}
		j.data.BookAccounts[key] = account
	}
	if err := j.save(r.data); err != nil {
		delete(j.data.Completed, key)
		delete(j.data.BookAccounts, key)
		log.Print("não foi possível guardar o livro no ano em leituras")
	}
}

func (r *reader) openReadingJournal(ctx context.Context, annual bool) error {
	j := &r.readingJournal
	j.load(r.data)
	j.sharing, j.shareNotice = false, ""
	j.selected, j.page, j.year, j.annual = -1, 0, time.Now().Year(), annual
	r.settings = settingsReadingJournal
	return r.show(ctx, true)
}

func (r *reader) postcardCandidate() time.Time {
	last := r.session.last
	if last.Account != "" && (r.integrationSync == nil || last.Account != r.integrationSync.device.Account) {
		return time.Time{}
	}
	for _, existing := range r.readingJournal.data.Postcards {
		if existing.Equal(last.Ended) {
			return time.Time{}
		}
	}
	return last.Ended
}

func (r *reader) readingJournalCanvas(pressed image.Rectangle) *image.Gray {
	if r.readingJournal.sharing && readerFeatureJournalShare {
		return r.journalShareCanvas(pressed)
	}
	canvas, style := blank(), r.listTypography()
	j, text := &r.readingJournal, r.pairingText
	if j.annual {
		paintSettingsHeader(canvas, style, text("Meu ano em leituras", "My year in books", "Mi año de lecturas"))
		r.paintReadingYear(canvas)
	} else {
		paintSettingsHeader(canvas, style, text("Postais do pet", "Pet postcards", "Postales de la mascota"))
		r.paintReadingPostcards(canvas)
	}
	if j.readErr != nil || j.writeErr != nil {
		write(canvas, style.settingsDetail, margin, 1255, text("Não foi possível abrir ou salvar o registro local.", "Couldn't open or save the local record.", "No se pudo abrir o guardar el registro local."), ink)
	}
	back := text("Sugestões", "Suggestions", "Sugerencias")
	if j.selected >= 0 {
		back = text("Voltar aos postais", "Back to postcards", "Volver a las postales")
	}
	if readerFeatureJournalShare && j.selected < 0 && j.readErr == nil {
		centeredButton(canvas, style.ui, journalShareEntry, text("Envio privado ao app", "Private sync to the app", "Envío privado a la app"), pressed == journalShareEntry)
	}
	footer(canvas, style, back, pressed == footerArea)
	return canvas
}

func (r *reader) paintReadingPostcards(canvas *image.Gray) {
	j, text, style := &r.readingJournal, r.pairingText, r.listTypography()
	if j.selected >= 0 && j.selected < len(j.data.Postcards) {
		area := image.Rect(margin, 285, right, 1150)
		petRestPanel(canvas, area)
		if art := r.style.sleepArt; art != nil {
			target := fitEPUBPicture(art.Bounds().Size(), area.Inset(88))
			resize.BiLinear.Scale(canvas, target, art, art.Bounds(), draw.Over, nil)
		}
		centeredText(canvas, style.shelfHeading, canvas.Bounds(), text("Mais uma pausa para ler", "Another moment to read", "Otro rato para leer"), 1210, ink)
		centeredText(canvas, style.ui, canvas.Bounds(), j.data.Postcards[j.selected].Local().Format("02/01/2006"), 1330, muted)
		return
	}
	if len(j.data.Postcards) == 0 {
		write(canvas, style.ui, margin, 278, text("Guarde um postal depois de uma sessão de leitura.", "Keep a postcard after a reading session.", "Guarda una postal tras una sesión de lectura."), ink)
	}
	for i := range r.chaptersPerPage() {
		index := len(j.data.Postcards) - 1 - j.page*r.chaptersPerPage() - i
		if index < 0 {
			break
		}
		paintSettingsEntry(canvas, style, r.chapterListRow(i), j.data.Postcards[index].Local().Format("02/01/2006 · 15:04"), "", iconCover, image.Rectangle{})
	}
	if j.page > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, false)
	}
	if (j.page+1)*r.chaptersPerPage() < len(j.data.Postcards) {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, false)
	}
	if j.readErr == nil && !r.postcardCandidate().IsZero() {
		primaryButton(canvas, style.ui, journalAction, text("Guardar postal desta leitura", "Keep this reading postcard", "Guardar postal de esta lectura"), false)
	}
}

func (r *reader) paintReadingYear(canvas *image.Gray) {
	j, text, style := &r.readingJournal, r.pairingText, r.listTypography()
	centeredText(canvas, style.shelfHeading, canvas.Bounds(), fmt.Sprint(j.year), 320, ink)
	var days, books, cards int
	months := [12]int{}
	for day := range j.data.Days {
		date, err := time.Parse(time.DateOnly, day)
		if err == nil && date.Year() == j.year {
			days++
			months[date.Month()-1]++
		}
	}
	for _, year := range j.data.Completed {
		if year == j.year {
			books++
		}
	}
	for _, date := range j.data.Postcards {
		if date.Local().Year() == j.year {
			cards++
		}
	}
	for i, card := range []restCard{
		{text("Dias de leitura", "Reading days", "Días de lectura"), fmt.Sprint(days)},
		{text("Livros concluídos", "Books finished", "Libros terminados"), fmt.Sprint(books)},
		{text("Postais", "Postcards", "Postales"), fmt.Sprint(cards)},
	} {
		x := margin + i*382
		petRestPanel(canvas, image.Rect(x, 400, x+360, 595))
		write(canvas, style.settingsDetail, x+20, 467, ellipsis(style.settingsDetail, card.title, 320), ink)
		write(canvas, style.shelfHeading, x+20, 553, card.value, ink)
	}
	monthNames := strings.Fields(text("Jan Fev Mar Abr Mai Jun Jul Ago Set Out Nov Dez", "Jan Feb Mar Apr May Jun Jul Aug Sep Oct Nov Dec", "Ene Feb Mar Abr May Jun Jul Ago Sep Oct Nov Dic"))
	for i, count := range months {
		x, y := margin+(i%4)*286, 642+(i/4)*150
		area := image.Rect(x, y, x+264, y+126)
		petRestPanel(canvas, area)
		centeredText(canvas, style.ui, area, monthNames[i], y+55, ink)
		centeredText(canvas, style.settingsDetail, area, fmt.Sprint(count), y+104, muted)
	}
	hint := text("O registro fica neste Reader e começa quando você ativar.", "Records stay on this Reader and start when you turn tracking on.", "El registro queda en este Reader y empieza cuando lo activas.")
	label := text("Ativar registro", "Start tracking", "Activar registro")
	if j.recording() {
		hint = text("O registro local funciona sem internet.", "Local tracking works without an internet connection.", "El registro local funciona sin internet.")
		label = text("Pausar registro", "Pause tracking", "Pausar registro")
	}
	for i, line := range clippedLines(style.settingsDetail, hint, right-margin) {
		write(canvas, style.settingsDetail, margin, 1150+i*41, line, ink)
	}
	if j.readErr == nil {
		centeredButton(canvas, style.ui, journalAction, label, false)
	}
	if j.year > j.firstRecordedYear() {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, false)
	}
	if j.year < time.Now().Year() {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, false)
	}
}

func (r *reader) touchReadingJournal(ctx context.Context, point image.Point) error {
	j := &r.readingJournal
	if j.sharing {
		return r.touchJournalShare(ctx, point)
	}
	switch {
	case readerFeatureJournalShare && j.selected < 0 && j.readErr == nil && point.In(journalShareEntry):
		j.sharing, j.shareNotice = true, ""
	case point.In(footerArea):
		if j.selected >= 0 {
			j.selected = -1
		} else {
			r.settings = settingsReadingSuggestions
		}
	case j.annual:
		switch {
		case point.In(journalAction) && j.readErr == nil:
			j.data.Recording = !j.data.Recording
			if j.save(r.data) != nil {
				j.data.Recording = !j.data.Recording
			}
		case point.In(chaptersPrevious) && j.year > j.firstRecordedYear():
			j.year--
		case point.In(chaptersNext) && j.year < time.Now().Year():
			j.year++
		default:
			return nil
		}
	case j.selected >= 0:
		return nil
	case point.In(journalAction) && j.readErr == nil:
		if id := r.postcardCandidate(); !id.IsZero() {
			j.data.Postcards = append(j.data.Postcards, id)
			key := id.UTC().Format(time.RFC3339Nano)
			if account := r.journalShareAccount(); account != "" {
				if j.data.PostcardShares == nil {
					j.data.PostcardShares = make(map[string]journalPostcardShare)
				}
				j.data.PostcardShares[key] = newJournalPostcardShare(account, id)
			}
			if j.save(r.data) == nil {
				j.selected = len(j.data.Postcards) - 1
			} else {
				j.data.Postcards = j.data.Postcards[:len(j.data.Postcards)-1]
				delete(j.data.PostcardShares, key)
			}
		}
	case point.In(chaptersPrevious) && j.page > 0:
		j.page--
	case point.In(chaptersNext) && (j.page+1)*r.chaptersPerPage() < len(j.data.Postcards):
		j.page++
	default:
		for i := range r.chaptersPerPage() {
			index := len(j.data.Postcards) - 1 - j.page*r.chaptersPerPage() - i
			if index >= 0 && point.In(r.chapterListRow(i)) {
				j.selected = index
				return r.show(ctx, false)
			}
		}
		return nil
	}
	return r.show(ctx, false)
}

func (j *readingJournal) firstRecordedYear() int {
	earliest := time.Now().Year()
	for day := range j.data.Days {
		if date, err := time.Parse(time.DateOnly, day); err == nil {
			earliest = min(earliest, date.Year())
		}
	}
	for _, year := range j.data.Completed {
		earliest = min(earliest, year)
	}
	for _, date := range j.data.Postcards {
		earliest = min(earliest, date.Local().Year())
	}
	return earliest
}
