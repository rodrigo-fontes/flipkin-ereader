package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const readingNoteLimit = 1000

type readingNote struct {
	ID       string           `json:"id"`
	Range    readingHighlight `json:"trecho"`
	Text     string           `json:"texto"`
	Sync     *readingNoteSync `json:"sincronizacao,omitempty"`
	Deleted  bool             `json:"apagada,omitempty"`
	Citation bool             `json:"citacao,omitempty"`
}

type readingNoteForm struct {
	note           readingNote
	keys           keyboard
	originalText   string
	delivery       string
	syncAccount    string
	confirm        bool
	discard        bool
	accent         bool
	keyboardHidden bool
	page           int
	caret          int // Byte offset plus one. Zero follows the end of the note.
}

var (
	noteAccents  = image.Rect(margin, 1180, 354, 1292)
	noteKeyboard = image.Rect(770, 1180, right, 1292)
	notePrevious = image.Rect(margin, 1180, 354, 1292)
	noteNext     = image.Rect(492, 1180, 744, 1292)
	noteSave     = image.Rect(margin, 1308, 620, 1428)
	noteSyncSave = image.Rect(644, 1308, right, 1428)
	noteDelete   = image.Rect(right-348, footerActionY, right, footerActionY+actionHeight)
)

func notesPath(data string, b *book) string {
	return filepath.Join(data, "notas", b.key+".json")
}

func loadReadingNotes(data string, b *book) ([]readingNote, error) {
	raw, err := os.ReadFile(notesPath(data, b))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var notes []readingNote
	if err := json.Unmarshal(raw, &notes); err != nil {
		return nil, err
	}
	return notes, nil
}

func storeReadingNotes(data string, b *book, notes []readingNote) error {
	path := notesPath(data, b)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return writeAtomic(dir, path, func(file *os.File) error {
		return json.NewEncoder(file).Encode(notes)
	})
}

func (r *reader) openReadingNote(ctx context.Context) error {
	notes, err := loadReadingNotes(r.data, r.book)
	if err != nil {
		r.settingsNotice = r.pairingText("Não foi possível abrir as notas.", "Could not open the notes.", "No se pudieron abrir las notas.")
		return r.show(ctx, false)
	}
	selected := r.highlightDraft.value
	draft := readingNote{Range: selected}
	for _, note := range notes {
		if !note.Deleted && !note.Citation && note.Range == selected {
			if !r.canChangeReadingNote(note) {
				r.settingsNotice = r.annotationOwnerNotice()
				return r.show(ctx, false)
			}
			draft = note
			break
		}
	}
	r.notes, r.noteForm = notes, readingNoteForm{
		note: draft, originalText: draft.Text, keyboardHidden: draft.ID != "", syncAccount: r.readingNoteDestination(),
		delivery: r.annotationDelivery(draft, r.annotationQueue()),
	}
	r.settings, r.settingsNotice = settingsReadingNote, ""
	return r.show(ctx, false)
}

func (r *reader) readingNoteCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style := blank(), r.style
	form := r.noteForm
	title := r.pairingText("Anotar", "Add a note", "Añadir nota")
	if form.note.ID != "" {
		title = r.pairingText("Editar nota", "Edit note", "Editar nota")
	}
	paintSettingsHeader(canvas, style, title)
	if form.discard || form.confirm {
		r.paintNoteConfirmation(canvas, pressed)
		return canvas
	}
	footer(canvas, style, r.labels.lighting.back, pressed == footerArea)
	layout := r.readingNoteLayout()
	r.paintNoteText(canvas, layout)
	r.paintNoteKeyboard(canvas, layout, pressed)
	if form.note.Sync != nil {
		label := r.pairingText("Salvar alterações", "Save changes", "Guardar cambios")
		if r.canSyncReadingNote() && form.note.Sync.Account == r.integrationSync.device.Account {
			label = r.pairingText("Salvar para o app", "Save for the app", "Guardar para la app")
		}
		primaryButton(canvas, style.action, noteSave.Union(noteSyncSave), label, false)
	} else if form.syncAccount != "" {
		primaryButton(canvas, style.ui, noteSave, r.pairingText("Salvar só no Reader", "Save on Reader only", "Guardar solo en el Reader"), false)
		state := buttonReady
		if form.syncAccount != r.readingNoteDestination() {
			state = buttonDisabled
		}
		label := r.pairingText("Salvar para o app", "Save for the app", "Guardar para la app")
		if state == buttonDisabled {
			centeredButtonState(canvas, style.ui, noteSyncSave, label, state)
		} else {
			paintIconAction(canvas, style, noteSyncSave, label, iconUpload, false)
		}
	} else {
		primaryButton(canvas, style.action, noteSave.Union(noteSyncSave), r.pairingText("Salvar no Reader", "Save on Reader", "Guardar en el Reader"), false)
	}
	if form.note.ID != "" {
		centeredButton(canvas, style.ui, noteDelete, r.pairingText("Apagar nota", "Delete note", "Borrar nota"), false)
	}
	notice := r.settingsNotice
	if notice == "" && utf8.RuneCountInString(form.note.Text) >= readingNoteLimit {
		notice = r.pairingText("Limite de 1.000 caracteres. Apague parte do texto para continuar.", "1,000-character limit reached. Delete some text to continue.", "Límite de 1.000 caracteres. Borra parte del texto para continuar.")
	}
	if notice == "" {
		if form.note.ID != "" {
			notice = form.delivery
		} else if form.syncAccount != "" {
			notice = r.pairingText("Se escolher o app, a nota vai na próxima sincronização.", "If you choose the app, the note is sent at the next sync.", "Si eliges la app, la nota se enviará en la próxima sincronización.")
		} else if r.accountDevice().Token == "" {
			notice = r.pairingText("Para enviar notas, abra Conta FlipKin em Ajustes e pareie o Reader.", "To send notes, open FlipKin account in Settings and pair the Reader.", "Para enviar notas, abre Cuenta FlipKin en Ajustes y empareja el Reader.")
		}
	}
	for i, row := range wrap(style.settingsDetail, notice, right-margin) {
		write(canvas, style.settingsDetail, margin, 1469+i*38, row.text, muted)
	}
	return canvas
}

func (r *reader) noteConfirmationLayout() ([]line, image.Rectangle, image.Rectangle) {
	rows := wrap(r.style.detail, strings.Join(strings.Fields(r.noteForm.note.Text), " "), right-margin-52)
	if len(rows) > 4 {
		rows = rows[:4]
		rows[3].text = ellipsis(r.style.detail, rows[3].text+"…", right-margin-52)
	}
	y := 674 + 52*max(0, len(rows)-1)
	return rows, image.Rect(margin, y, 616, y+120), image.Rect(648, y, right, y+120)
}

func (r *reader) paintNoteConfirmation(canvas *image.Gray, pressed image.Rectangle) {
	style, word := r.style, r.pairingText
	question := word("Descartar as alterações?", "Discard changes?", "¿Descartar los cambios?")
	detail := word("As alterações ainda não foram salvas.", "Your changes haven’t been saved yet.", "Los cambios aún no se han guardado.")
	confirm := word("Descartar alterações", "Discard changes", "Descartar cambios")
	keep := word("Continuar editando", "Keep editing", "Seguir editando")
	if r.noteForm.confirm {
		question = word("Apagar esta nota?", "Delete this note?", "¿Borrar esta nota?")
		detail = word("A nota será apagada deste Reader.", "This note will be deleted from this Reader.", "La nota se borrará de este Reader.")
		if r.noteForm.note.Sync != nil {
			detail = word("A nota será apagada do Reader e do app.", "The note will be deleted from Reader and app.", "La nota se borrará del Reader y de la app.")
		}
		confirm = word("Apagar nota", "Delete note", "Borrar nota")
		keep = word("Manter nota", "Keep note", "Conservar nota")
	}
	write(canvas, style.shelfHeading, margin, 388, question, ink)
	write(canvas, style.detail, margin, 460, detail, muted)
	rows, discardArea, keepArea := r.noteConfirmationLayout()
	if len(rows) != 0 {
		rect(canvas, image.Rect(margin, 530, margin+6, 594+52*(len(rows)-1)), ink)
		for i, row := range rows {
			write(canvas, style.detail, margin+32, 575+i*52, row.text, ink)
		}
	}
	centeredButton(canvas, style.action, discardArea, confirm, pressed == discardArea)
	primaryButton(canvas, style.action, keepArea, keep, pressed == keepArea)
}

type readingNoteLayout struct {
	input       image.Rectangle
	excerpt     []line
	text        []line
	page, pages int
	caretRow    int
}

const noteTextTop, noteTextStep = 52, 55

func (r *reader) readingNoteLayout() readingNoteLayout {
	form, style := r.noteForm, r.style
	excerpt := strings.Join(strings.Fields(selectionText(r.book, form.note.Range)), " ")
	lines := wrap(style.settingsDetail, excerpt, right-margin-28)
	limit, bottom := 2, 553
	if form.keyboardHidden {
		limit, bottom = 10, 1158
	}
	lines = lines[:min(len(lines), limit)]
	input := image.Rect(margin, 214+len(lines)*42+24, right, bottom)
	var text []line
	at, caretRow, offset := form.caretByte(), 0, 0
	for _, paragraph := range strings.Split(form.note.Text, "\n") {
		rows := wrap(style.detail, paragraph, input.Dx()-48)
		if len(rows) == 0 {
			rows = []line{{}}
		}
		for _, row := range rows {
			row.at.Byte += offset
			row.sourceEnd += offset
			if row.at.Byte <= at {
				caretRow = len(text)
			}
			text = append(text, row)
		}
		offset += len(paragraph) + 1
	}
	count := max(1, (input.Dy()-28)/noteTextStep)
	if !form.keyboardHidden {
		start := min(max(0, len(text)-count), caretRow)
		if caretRow >= start+count {
			start = caretRow - count + 1
		}
		return readingNoteLayout{input: input, excerpt: lines, text: text[start:min(start+count, len(text))], pages: 1, caretRow: caretRow - start}
	}
	pages := max(1, (len(text)+count-1)/count)
	page := min(max(0, form.page), pages-1)
	start := page * count
	return readingNoteLayout{input: input, excerpt: lines, text: text[start:min(start+count, len(text))], page: page, pages: pages, caretRow: -1}
}

func (r *reader) paintNoteText(canvas *image.Gray, layout readingNoteLayout) {
	style := r.style
	if len(layout.excerpt) != 0 {
		rect(canvas, image.Rect(margin, 214, margin+6, 214+42*len(layout.excerpt)), ink)
		for i, row := range layout.excerpt {
			write(canvas, style.settingsDetail, margin+28, 246+i*42, row.text, muted)
		}
	}
	input := layout.input
	roundedAction(canvas, input, 8, ink)
	roundedAction(canvas, input.Inset(3), 5, white)
	if r.noteForm.note.Text == "" {
		write(canvas, style.detail, margin+24, input.Min.Y+52, r.pairingText("Digite sua nota", "Write your note", "Escribe tu nota"), muted)
	}
	for i, row := range layout.text {
		y := input.Min.Y + noteTextTop + i*noteTextStep
		write(canvas, style.detail, margin+24, y, row.text, ink)
		if i == layout.caretRow && r.noteForm.note.Text != "" {
			at := min(row.sourceEnd, r.noteForm.caretByte())
			x := margin + 24 + measure(style.detail, row.text[:textByteAt(row, r.noteForm.note.Text, at)])
			rect(canvas, image.Rect(x, y-style.detail.Metrics().Ascent.Ceil()+5, x+3, y+6), ink)
		}
	}
}

func (r *reader) moveNoteCaret(point image.Point, layout readingNoteLayout) {
	index := min(max(0, (point.Y-layout.input.Min.Y-12)/noteTextStep), len(layout.text)-1)
	row := layout.text[index]
	text := r.noteForm.note.Text
	x := point.X - layout.input.Min.X - 24
	at := row.at.Byte
	for at < row.sourceEnd {
		_, size := utf8.DecodeRuneInString(text[at:row.sourceEnd])
		left := measure(r.style.detail, row.text[:textByteAt(row, text, at)])
		right := measure(r.style.detail, row.text[:textByteAt(row, text, at+size)])
		if x < (left+right)/2 {
			break
		}
		at += size
	}
	r.noteForm.caret = at + 1
}

func (r *reader) paintNoteKeyboard(canvas *image.Gray, layout readingNoteLayout, pressed image.Rectangle) {
	form, style := r.noteForm, r.style
	if form.keyboardHidden {
		centeredButton(canvas, style.ui, noteKeyboard, r.pairingText("Mostrar teclado", "Show keyboard", "Mostrar teclado"), false)
		if layout.pages > 1 {
			if layout.page > 0 {
				centeredButton(canvas, style.ui, notePrevious, r.labels.previousPage, false)
			}
			if layout.page+1 < layout.pages {
				centeredButton(canvas, style.ui, noteNext, r.labels.nextPage, false)
			}
			area := image.Rect(notePrevious.Max.X, notePrevious.Min.Y, noteNext.Min.X, noteNext.Max.Y)
			centeredText(canvas, style.settingsDetail, area, fmt.Sprintf("%d/%d", layout.page+1, layout.pages), centeredBaseline(style.settingsDetail, area), muted)
		}
		return
	}
	centeredButton(canvas, style.ui, noteKeyboard, r.pairingText("Recolher teclado", "Hide keyboard", "Ocultar teclado"), false)
	centeredButton(canvas, style.ui, noteAccents, r.pairingText("Acentos", "Accents", "Acentos"), form.accent)
	if !form.accent {
		form.keys.paint(canvas, style, r.wifiJoinWords().space, pressed)
		return
	}
	for i, letter := range []rune("áãâàéêíóõôúçüñ") {
		centeredButton(canvas, style.action, noteAccentArea(i), string(letter), false)
	}
}

func noteAccentArea(i int) image.Rectangle {
	const columns = 7
	step := (right - margin) / columns
	x, y := margin+(i%columns)*step, 940+(i/columns)*120
	return image.Rect(x, y, x+step-8, y+112)
}

func (r *reader) touchReadingNote(ctx context.Context, point image.Point) error {
	form := &r.noteForm
	hadNotice := r.settingsNotice != ""
	r.settingsNotice = ""
	if form.discard || form.confirm {
		_, confirm, keep := r.noteConfirmationLayout()
		switch {
		case point.In(keep):
			form.discard, form.confirm = false, false
		case point.In(confirm):
			if form.confirm {
				return r.saveReadingNote(ctx, true, false)
			}
			r.closeReadingNote()
		default:
			return nil
		}
		return r.show(ctx, false)
	}
	switch {
	case point.In(footerArea):
		if form.note.Text != form.originalText {
			form.discard = true
			return r.show(ctx, false)
		}
		r.closeReadingNote()
		return r.show(ctx, false)
	case point.In(noteDelete) && form.note.ID != "":
		form.confirm = true
		return r.show(ctx, true)
	case point.In(noteSave), point.In(noteSyncSave), (form.note.Sync != nil || form.syncAccount == "") && point.In(noteSave.Union(noteSyncSave)):
		if form.note.Sync != nil || form.syncAccount == "" || point.In(noteSave) {
			return r.saveReadingNote(ctx, false, false)
		}
		if point.In(noteSyncSave) {
			if form.syncAccount == r.readingNoteDestination() {
				return r.saveReadingNote(ctx, false, true)
			}
			r.settingsNotice = r.pairingText("A conta mudou. Você ainda pode salvar só no Reader.", "The account changed. You can still save on the Reader.", "La cuenta cambió. Aún puedes guardar solo en el Reader.")
			return r.show(ctx, false)
		}
		return nil
	case point.In(noteKeyboard):
		form.keyboardHidden, form.accent, form.page = !form.keyboardHidden, false, 0
		return r.show(ctx, false)
	}
	layout := r.readingNoteLayout()
	switch {
	case point.In(layout.input):
		r.moveNoteCaret(point, layout)
		if form.keyboardHidden {
			form.keyboardHidden, form.accent = false, false
			return r.show(ctx, false)
		}
		return r.redrawArea(ctx, layout.input)
	case form.keyboardHidden:
		switch {
		case point.In(notePrevious) && layout.page > 0:
			form.page = layout.page - 1
		case point.In(noteNext) && layout.page+1 < layout.pages:
			form.page = layout.page + 1
		default:
			return nil
		}
		return r.show(ctx, false)
	case point.In(noteAccents):
		form.accent = !form.accent
		return r.show(ctx, false)
	}
	if form.accent {
		for i, letter := range []rune("áãâàéêíóõôúçüñ") {
			if point.In(noteAccentArea(i)) {
				if form.keys.upper {
					letter = unicode.ToUpper(letter)
				}
				form.appendRune(letter)
				form.accent = false
				return r.show(ctx, false)
			}
		}
		return nil
	}
	key, char := form.keys.keyAt(point)
	oldText := form.note.Text
	wasFull := utf8.RuneCountInString(oldText) >= readingNoteLimit
	switch key {
	case keyShift:
		form.keys.upper = !form.keys.upper
		return r.show(ctx, false)
	case keySymbols:
		form.keys.symbols = !form.keys.symbols
		return r.show(ctx, false)
	case keyErase:
		form.eraseRune()
	case keySpace:
		form.appendRune(' ')
	default:
		if char == 0 {
			return nil
		}
		form.appendRune(rune(char))
	}
	if hadNotice {
		return r.show(ctx, false)
	}
	if form.note.Text != oldText {
		if wasFull != (utf8.RuneCountInString(form.note.Text) >= readingNoteLimit) {
			return r.show(ctx, false)
		}
		return r.redrawArea(ctx, layout.input)
	}
	return nil
}

func (form *readingNoteForm) caretByte() int {
	if form.caret == 0 {
		return len(form.note.Text)
	}
	return form.caret - 1
}

func (form *readingNoteForm) appendRune(ch rune) {
	if utf8.RuneCountInString(form.note.Text) >= readingNoteLimit {
		return
	}
	at, inserted := form.caretByte(), string(ch)
	form.note.Text = form.note.Text[:at] + inserted + form.note.Text[at:]
	form.caret = at + len(inserted) + 1
}

func (form *readingNoteForm) eraseRune() {
	at := form.caretByte()
	if at == 0 {
		return
	}
	_, size := utf8.DecodeLastRuneInString(form.note.Text[:at])
	form.note.Text = form.note.Text[:at-size] + form.note.Text[at:]
	form.caret = at - size + 1
}

func (r *reader) closeReadingNote() {
	r.noteForm = readingNoteForm{}
	if r.reading {
		r.settings = settingsHighlight
		return
	}
	r.settings, r.highlightDraft = settingsClosed, highlightSelection{}
}

func (r *reader) canSyncReadingNote() bool {
	return r.readingNoteDestination() != ""
}

func (r *reader) readingNoteDestination() string {
	if !isSyncEPUB(r.bookPath) || r.integrationSync == nil || r.progressCapture == nil {
		return ""
	}
	device, err := loadPairedDevice(r.integrationSync.statePath)
	if err != nil || !device.samePairing(r.integrationSync.device) || device.Token == "" || !deviceAccount.MatchString(device.Account) || !deviceSecret.MatchString(device.BookSecret) {
		return ""
	}
	return device.Account
}

func (r *reader) canChangeReadingNote(note readingNote) bool {
	return note.Sync == nil || note.Sync.Account != "" && note.Sync.Account == r.readingNoteDestination()
}

func (r *reader) annotationOwnerNotice() string {
	return r.pairingText("Pareie com a conta original para alterar este item.", "Pair with the original account to change this item.", "Vincula la cuenta original para modificar este elemento.")
}

func (r *reader) saveReadingNote(ctx context.Context, remove, send bool) error {
	form := &r.noteForm
	note := form.note
	note.Text = strings.TrimSpace(note.Text)
	if !remove && note.Text == "" {
		r.settingsNotice = r.pairingText("Escreva algo antes de salvar.", "Write something before saving.", "Escribe algo antes de guardar.")
		return r.show(ctx, false)
	}
	notes, err := loadReadingNotes(r.data, r.book)
	if !r.canChangeReadingNote(note) || slices.ContainsFunc(notes, func(saved readingNote) bool {
		return saved.ID == note.ID && !r.canChangeReadingNote(saved)
	}) {
		r.settingsNotice = r.annotationOwnerNotice()
		form.confirm = false
		return r.show(ctx, false)
	}
	if err == nil && send {
		note.Sync, err = r.currentAnnotationSync(note.Range.Start)
		if err == nil && note.Sync.Account != form.syncAccount {
			err = errDeviceStateChanged
		}
	}
	if err == nil {
		notes, err = changeReadingNote(notes, r.book, note, remove)
	}
	if err == nil {
		err = storeReadingNotes(r.data, r.book, notes)
	}
	if err != nil {
		r.settingsNotice = r.pairingText("Não foi possível salvar a alteração.", "Could not save the change.", "No se pudo guardar el cambio.")
		form.confirm = false
		return r.show(ctx, false)
	}
	if note.Sync != nil && r.integrationSync != nil {
		r.stageReadingAnnotations()
	}
	r.notes, r.noteForm = notes, readingNoteForm{}
	r.readingNoteWarning = readingNote{}
	r.readingWarning = r.pairingText("Nota salva no Reader.", "Note saved on Reader.", "Nota guardada en el Reader.")
	if remove {
		r.readingWarning = r.pairingText("Nota removida.", "Note removed.", "Nota eliminada.")
	} else if note.Sync != nil {
		r.readingNoteWarning = note
		r.readingWarning = r.pendingNoteWarning()
	}
	r.settings, r.highlightDraft = settingsClosed, highlightSelection{}
	return r.show(ctx, false)
}

func changeReadingNote(notes []readingNote, b *book, note readingNote, remove bool) ([]readingNote, error) {
	index := slices.IndexFunc(notes, func(current readingNote) bool { return current.ID == note.ID })
	if remove {
		if index < 0 {
			return nil, errors.New("nota não encontrada")
		}
		if note.Sync == nil {
			return slices.Delete(notes, index, index+1), nil
		}
		note.Deleted = true
		note.Text = ""
	}
	if !note.Range.validFor(b) || !remove && (note.Text == "" || utf8.RuneCountInString(note.Text) > readingNoteLimit) {
		return nil, errors.New("nota inválida")
	}
	if index >= 0 {
		if previous := notes[index].Sync; previous != nil {
			next := *previous
			next.Version++
			next.Changed = time.Now().UTC()
			note.Sync = &next
		}
		notes[index] = note
		return notes, nil
	}
	if note.ID != "" {
		return nil, errors.New("nota não encontrada")
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return nil, err
	}
	note.ID = hex.EncodeToString(id[:])
	return append(notes, note), nil
}
