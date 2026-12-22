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
	syncAccount    string
	confirm        bool
	discard        bool
	accent         bool
	keyboardHidden bool
	page           int
}

var (
	noteAccents  = image.Rect(margin, 1178, 354, 1258)
	noteKeyboard = image.Rect(770, 1178, right, 1258)
	notePrevious = image.Rect(margin, 1184, 354, 1250)
	noteNext     = image.Rect(492, 1184, 744, 1250)
	noteSave     = image.Rect(margin, 1270, 580, 1390)
	noteSyncSave = image.Rect(604, 1270, right, 1390)
	noteDelete   = image.Rect(right-348, footerActionY, right, footerActionY+actionHeight)
	noteConfirm  = image.Rect(margin, 640, right, 760)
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
			draft = note
			break
		}
	}
	r.notes, r.noteForm = notes, readingNoteForm{
		note: draft, originalText: draft.Text, keyboardHidden: draft.ID != "", syncAccount: r.readingNoteDestination(),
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
	footer(canvas, style, r.labels.lighting.back, false)
	if form.discard {
		paintSettingsText(canvas, style, r.pairingText("Descartar alterações nesta nota?", "Discard changes to this note?", "¿Descartar los cambios en esta nota?"), margin, 460, right-margin)
		centeredButton(canvas, style.action, noteConfirm, r.pairingText("Descartar alterações", "Discard changes", "Descartar cambios"), false)
		footer(canvas, style, r.pairingText("Continuar editando", "Keep editing", "Seguir editando"), false)
		return canvas
	}
	if form.confirm {
		question := r.pairingText("Apagar esta nota do Reader?", "Delete this note from the Reader?", "¿Borrar esta nota del Reader?")
		if form.note.Sync != nil {
			question = r.pairingText("Apagar esta nota do Reader e do FlipKin?", "Delete this note from the Reader and FlipKin?", "¿Borrar esta nota del Reader y de FlipKin?")
		}
		paintSettingsText(canvas, style, question, margin, 460, right-margin)
		primaryButton(canvas, style.action, noteConfirm, r.pairingText("Apagar nota", "Delete note", "Borrar nota"), false)
		return canvas
	}
	layout := r.readingNoteLayout()
	r.paintNoteText(canvas, layout)
	r.paintNoteKeyboard(canvas, layout, pressed)
	if form.note.Sync != nil {
		label := r.pairingText("Salvar alterações", "Save changes", "Guardar cambios")
		if r.canSyncReadingNote() && form.note.Sync.Account == r.integrationSync.device.Account {
			label = r.pairingText("Salvar para sincronizar", "Save for sync", "Guardar para sincronizar")
		}
		primaryButton(canvas, style.action, noteSave.Union(noteSyncSave), label, false)
	} else if form.syncAccount != "" {
		primaryButton(canvas, style.ui, noteSave, r.pairingText("Salvar só no Reader", "Save on Reader only", "Guardar solo en el Reader"), false)
		state := buttonReady
		if form.syncAccount != r.readingNoteDestination() {
			state = buttonDisabled
		}
		centeredButtonState(canvas, style.ui, noteSyncSave, r.pairingText("Salvar para sincronizar", "Save for sync", "Guardar para sincronizar"), state)
	} else {
		primaryButton(canvas, style.action, noteSave.Union(noteSyncSave), r.pairingText("Salvar no Reader", "Save on Reader", "Guardar en el Reader"), false)
	}
	if form.note.ID != "" {
		centeredButton(canvas, style.ui, noteDelete, r.pairingText("Apagar nota", "Delete note", "Borrar nota"), false)
	}
	paintSettingsText(canvas, style, r.settingsNotice, margin, 1450, right-margin)
	return canvas
}

type readingNoteLayout struct {
	input       image.Rectangle
	excerpt     []line
	text        []line
	page, pages int
}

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
	for _, paragraph := range strings.Split(form.note.Text, "\n") {
		if paragraph == "" && form.note.Text != "" {
			text = append(text, line{})
			continue
		}
		text = append(text, wrap(style.detail, paragraph, input.Dx()-48)...)
	}
	count := max(1, (input.Dy()-28)/55)
	if !form.keyboardHidden {
		return readingNoteLayout{input: input, excerpt: lines, text: text[max(0, len(text)-count):], pages: 1}
	}
	pages := max(1, (len(text)+count-1)/count)
	page := min(max(0, form.page), pages-1)
	start := page * count
	return readingNoteLayout{input: input, excerpt: lines, text: text[start:min(start+count, len(text))], page: page, pages: pages}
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
		write(canvas, style.detail, margin+24, input.Min.Y+52+i*55, row.text, ink)
	}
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
	centeredButton(canvas, style.settingsDetail, noteAccents, r.pairingText("Acentos", "Accents", "Acentos"), form.accent)
	if !form.accent {
		form.keys.paint(canvas, style, r.wifiJoinWords().space, pressed)
		return
	}
	for i, letter := range []rune("áãâàéêíóõôúçüñ") {
		centeredButton(canvas, style.action, noteAccentArea(i), string(letter), false)
	}
}

func noteAccentArea(i int) image.Rectangle {
	x := margin + i*81
	return image.Rect(x, 1092, x+75, 1172)
}

func (r *reader) touchReadingNote(ctx context.Context, point image.Point) error {
	form := &r.noteForm
	hadNotice := r.settingsNotice != ""
	r.settingsNotice = ""
	if form.discard {
		switch {
		case point.In(footerArea):
			form.discard = false
		case point.In(noteConfirm):
			r.closeReadingNote()
		default:
			return nil
		}
		return r.show(ctx, false)
	}
	if form.confirm {
		switch {
		case point.In(footerArea):
			form.confirm = false
		case point.In(noteConfirm):
			return r.saveReadingNote(ctx, true, false)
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
	case point.In(noteSave.Union(noteSyncSave)):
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
	case form.keyboardHidden:
		layout := r.readingNoteLayout()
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
	switch key {
	case keyShift:
		form.keys.upper = !form.keys.upper
		return r.show(ctx, false)
	case keySymbols:
		form.keys.symbols = !form.keys.symbols
		return r.show(ctx, false)
	case keyErase:
		_, size := utf8.DecodeLastRuneInString(form.note.Text)
		form.note.Text = form.note.Text[:len(form.note.Text)-size]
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
		return r.redrawArea(ctx, r.readingNoteLayout().input)
	}
	return nil
}

func (form *readingNoteForm) appendRune(ch rune) {
	if utf8.RuneCountInString(form.note.Text) < readingNoteLimit {
		form.note.Text += string(ch)
	}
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
	if r.integrationSync == nil || r.progressCapture == nil {
		return ""
	}
	device, err := loadPairedDevice(r.integrationSync.statePath)
	if err != nil || device.Token == "" || !deviceAccount.MatchString(device.Account) || !deviceSecret.MatchString(device.BookSecret) {
		return ""
	}
	return device.Account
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
	r.readingWarning = r.pairingText("Nota salva no Reader.", "Note saved on Reader.", "Nota guardada en el Reader.")
	if remove {
		r.readingWarning = r.pairingText("Nota removida.", "Note removed.", "Nota eliminada.")
	} else if send {
		r.readingWarning = r.pairingText("Nota salva. Sincronização pendente.", "Note saved. Sync pending.", "Nota guardada. Sincronización pendiente.")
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
