package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	note    readingNote
	keys    keyboard
	confirm bool
	accent  bool
}

var (
	noteInput    = image.Rect(margin, 288, right, 553)
	noteAccents  = image.Rect(margin, 1184, right, 1250)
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
	r.notes, r.noteForm = notes, readingNoteForm{note: draft}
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
	if form.confirm {
		question := r.pairingText("Apagar esta nota do Reader?", "Delete this note from the Reader?", "¿Borrar esta nota del Reader?")
		if form.note.Sync != nil {
			question = r.pairingText("Apagar esta nota do Reader e do FlipKin?", "Delete this note from the Reader and FlipKin?", "¿Borrar esta nota del Reader y de FlipKin?")
		}
		paintSettingsText(canvas, style, question, margin, 460, right-margin)
		primaryButton(canvas, style.action, noteConfirm, r.pairingText("Apagar nota", "Delete note", "Borrar nota"), false)
		return canvas
	}
	excerpt := strings.Join(strings.Fields(selectionText(r.book, form.note.Range)), " ")
	rect(canvas, image.Rect(margin, 214, margin+6, 262), ink)
	write(canvas, style.detail, margin+28, 251, ellipsis(style.detail, excerpt, right-margin-28), muted)
	roundedAction(canvas, noteInput, 8, ink)
	roundedAction(canvas, noteInput.Inset(3), 5, white)
	text := form.note.Text
	if text == "" {
		write(canvas, style.detail, margin+24, noteInput.Min.Y+60, r.pairingText("Digite sua nota", "Write your note", "Escribe tu nota"), muted)
	}
	lines := wrap(style.detail, text, noteInput.Dx()-48)
	if len(lines) > 4 {
		lines = lines[len(lines)-4:]
	}
	for i, line := range lines {
		write(canvas, style.detail, margin+24, noteInput.Min.Y+60+i*57, line.text, ink)
	}
	if !form.accent {
		form.keys.paint(canvas, style, r.wifiJoinWords().space, pressed)
	}
	centeredButton(canvas, style.settingsDetail, noteAccents, r.pairingText("Acentos", "Accents", "Acentos"), form.accent)
	if form.accent {
		for i, letter := range []rune("áãâàéêíóõôúçüñ") {
			area := noteAccentArea(i)
			centeredButton(canvas, style.action, area, string(letter), false)
		}
	}
	if form.note.Sync != nil {
		primaryButton(canvas, style.action, noteSave.Union(noteSyncSave), r.pairingText("Salvar e sincronizar alterações", "Save and sync changes", "Guardar y sincronizar cambios"), false)
	} else if r.canSyncReadingNote() {
		primaryButton(canvas, style.ui, noteSave, r.pairingText("Salvar só no Reader", "Save on Reader only", "Guardar solo en el Reader"), false)
		centeredButton(canvas, style.ui, noteSyncSave, r.pairingText("Salvar e sincronizar", "Save and sync", "Guardar y sincronizar"), false)
	} else {
		primaryButton(canvas, style.action, noteSave.Union(noteSyncSave), r.pairingText("Salvar no Reader", "Save on Reader", "Guardar en el Reader"), false)
	}
	if form.note.ID != "" {
		centeredButton(canvas, style.ui, noteDelete, r.pairingText("Apagar nota", "Delete note", "Borrar nota"), false)
	}
	paintSettingsText(canvas, style, r.settingsNotice, margin, 1450, right-margin)
	return canvas
}

func noteAccentArea(i int) image.Rectangle {
	x := margin + i*81
	return image.Rect(x, 1092, x+75, 1172)
}

func (r *reader) touchReadingNote(ctx context.Context, point image.Point) error {
	form := &r.noteForm
	hadNotice := r.settingsNotice != ""
	r.settingsNotice = ""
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
		r.settings, r.noteForm = settingsHighlight, readingNoteForm{}
		return r.show(ctx, false)
	case point.In(noteDelete) && form.note.ID != "":
		form.confirm = true
		return r.show(ctx, true)
	case point.In(noteSave.Union(noteSyncSave)):
		send := point.In(noteSyncSave) && form.note.Sync == nil && r.canSyncReadingNote()
		return r.saveReadingNote(ctx, false, send)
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
		return r.redrawArea(ctx, noteInput)
	}
	return nil
}

func (form *readingNoteForm) appendRune(ch rune) {
	if utf8.RuneCountInString(form.note.Text) < readingNoteLimit {
		form.note.Text += string(ch)
	}
}

func (r *reader) canSyncReadingNote() bool {
	if r.integrationSync == nil || r.progressCapture == nil {
		return false
	}
	device, err := loadPairedDevice(r.integrationSync.statePath)
	return err == nil && device.Token != "" && deviceAccount.MatchString(device.Account)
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
