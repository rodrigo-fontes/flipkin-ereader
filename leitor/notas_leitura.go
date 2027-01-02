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
	Account  string           `json:"conta,omitempty"`
	Sync     *readingNoteSync `json:"sincronizacao,omitempty"`
	Deleted  bool             `json:"apagada,omitempty"`
	Hidden   bool             `json:"oculta_no_reader,omitempty"`
	Citation bool             `json:"citacao,omitempty"`
}

func (note readingNote) ownerAccount() string {
	if note.Sync != nil && note.Sync.Account != "" {
		return note.Sync.Account
	}
	return note.Account
}

func (note readingNote) visible() bool {
	return !note.Deleted && !note.Hidden
}

// A nota com dono (sincronizada ou salva só no Reader com conta pareada) só
// aparece com ela conectada; a nota sem conta só aparece sem conta pareada
// (até ser adotada pela primeira conta que parear o Reader, falhando fechado
// enquanto a adoção não concluir ou para qualquer conta subsequente).
func (note readingNote) visibleFor(account string) bool {
	if account == unreadableAnnotationViewer || !note.visible() {
		return false
	}
	owner := note.ownerAccount()
	if account == "" {
		return owner == ""
	}
	return owner == account
}

// Se a conta da nota em edição deixou de ser a pareada (revogação ou troca
// no meio do formulário), o texto não pode continuar na tela: o formulário
// fecha sem gravar nada e a nota original fica intacta.
func (r *reader) closeExposedReadingNote() bool {
	account, failed := r.readingNotePairing()
	owner := r.noteForm.note.ownerAccount()
	if owner == "" || failed || owner == account {
		return false
	}
	r.closeReadingNote()
	r.settingsNotice = r.pairingText("A conta mudou. A nota fechou sem alterações.", "The account changed. The note closed without changes.", "La cuenta cambió. La nota se cerró sin cambios.")
	return true
}

type readingNoteForm struct {
	note           readingNote
	keys           keyboard
	originalText   string
	syncAccount    string
	deleteAccount  string
	confirm        bool
	discard        bool
	accent         bool
	keyboardHidden bool
	page           int
	caret          int // Byte offset plus one. Zero follows the end of the note.
}

var (
	noteAccents  = image.Rect(margin, 1174, 354, 1266)
	noteKeyboard = image.Rect(770, 1174, right, 1266)
	notePrevious = image.Rect(margin, 1174, 354, 1266)
	noteNext     = image.Rect(492, 1174, 744, 1266)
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
	selected.Account = ""
	draft := readingNote{Range: selected}
	viewer := r.annotationViewerAccount()
	account := r.readingNoteDestination()
	for _, note := range notes {
		if !note.visibleFor(viewer) || note.Citation || !note.Range.sameRange(selected) {
			continue
		}
		if note.Sync != nil && note.Sync.Account == account {
			draft = note
			break
		}
		if account != "" && note.Account == account {
			draft = note
			continue
		}
		if draft.ID == "" || (draft.Sync != nil && note.Sync == nil && draft.Account == "") {
			draft = note
		}
	}
	r.notes, r.noteForm = notes, readingNoteForm{
		note: draft, originalText: draft.Text, keyboardHidden: draft.ID != "", syncAccount: account,
	}
	r.settings, r.settingsNotice = settingsReadingNote, ""
	return r.show(ctx, false)
}

func (r *reader) readingNoteCanvas(pressed image.Rectangle) *image.Gray {
	if r.closeExposedReadingNote() {
		return r.screenCanvas()
	}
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
	account, failed := r.readingNotePairing()
	if failed && form.note.ownerAccount() != "" {
		paintSettingsText(canvas, style, r.pairingText(
			"Não foi possível ler o pareamento. O texto da nota fica guardado no aparelho, sem alterações, até a leitura voltar.",
			"Could not read pairing. The note text stays stored on the device, unchanged, until it can be read again.",
			"No se pudo leer el emparejamiento. El texto de la nota queda guardado en el dispositivo, sin cambios, hasta que la lectura vuelva."), margin, 460, right-margin)
		return canvas
	}
	if form.confirm {
		question := r.pairingText("Apagar esta nota do Reader?", "Delete this note from the Reader?", "¿Borrar esta nota del Reader?")
		if form.deleteAccount != "" && form.deleteAccount == account {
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
		if form.note.Sync.Account == account && form.syncAccount == account {
			label = r.pairingText("Salvar para sincronizar", "Save for sync", "Guardar para sincronizar")
		} else {
			label = r.pairingText("Salvar cópia no Reader", "Save a copy on Reader", "Guardar copia en el Reader")
		}
		primaryButton(canvas, style.action, noteSave.Union(noteSyncSave), label, false)
	} else if form.syncAccount != "" {
		primaryButton(canvas, style.ui, noteSave, r.pairingText("Salvar só no Reader", "Save on Reader only", "Guardar solo en el Reader"), false)
		state := buttonReady
		if form.syncAccount != account {
			state = buttonDisabled
		}
		centeredButtonState(canvas, style.ui, noteSyncSave, r.pairingText("Salvar para sincronizar", "Save for sync", "Guardar para sincronizar"), state)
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
	paintSettingsText(canvas, style, notice, margin, 1450, right-margin)
	return canvas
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
	const columns = 7
	step := (right - margin) / columns
	x, y := margin+(i%columns)*step, 940+(i/columns)*120
	return image.Rect(x, y, x+step-8, y+112)
}

func (r *reader) touchReadingNote(ctx context.Context, point image.Point) error {
	if r.closeExposedReadingNote() {
		return r.show(ctx, false)
	}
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
	if _, failed := r.readingNotePairing(); failed && form.note.ownerAccount() != "" {
		if !point.In(footerArea) {
			return nil
		}
		if form.note.Text != form.originalText {
			form.discard = true
		} else {
			r.closeReadingNote()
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
		form.confirm, form.deleteAccount = true, ""
		if form.note.Sync != nil && form.note.Sync.Account == form.syncAccount &&
			form.syncAccount == r.readingNoteDestination() {
			form.deleteAccount = form.syncAccount
		}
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
	account, _ := r.readingNotePairing()
	return account
}

// annotationViewerAccount distingue "sem pareamento" ("") de "estado ilegível"
// (unreadableAnnotationViewer), falhando fechado para não exibir nem itens com
// dono nem itens sem dono quando estado.json está corrompido ou ilegível.
// O mesmo vale sem pareamento enquanto a adoção não concluiu (ou não pôde ser
// conferida): os itens sem conta já são da conta pendente.
func (r *reader) annotationViewerAccount() string {
	account, failed := r.readingNotePairing()
	if failed {
		return unreadableAnnotationViewer
	}
	if account == "" {
		adoption, err := loadAnnotationAdoptionState(r.statePathForWipe())
		if err != nil || adoption.PendingAccount != "" {
			return unreadableAnnotationViewer
		}
	}
	return account
}

// failed é verdade só quando o estado de pareamento existe mas não pôde ser
// lido: uma falha de leitura não é troca nem revogação de conta. O despareamento
// regrava o arquivo com o token vazio, então o arquivo ilegível nunca é o
// desfecho legítimo de uma revogação.
func (r *reader) readingNotePairing() (account string, failed bool) {
	if r.integrationSync == nil || r.progressCapture == nil {
		return "", r.unopenedPairingUnknown()
	}
	device, err := loadPairedDevice(r.integrationSync.statePath)
	if errors.Is(err, os.ErrNotExist) {
		return "", false
	}
	if err != nil {
		return "", true
	}
	if device.Token == "" || !deviceAccount.MatchString(device.Account) || !deviceSecret.MatchString(device.BookSecret) {
		return "", false
	}
	return device.Account, false
}

// unopenedPairingUnknown cobre o Reader sem integração: se o estado existe mas
// está ilegível, ou guarda um token que a integração não abriu, não se sabe de
// quem é a tela. Estado ausente ou sem token é o Reader sem conta.
func (r *reader) unopenedPairingUnknown() bool {
	if r.pairingStatePath == "" {
		return false
	}
	paths := []string{r.pairingStatePath}
	if r.data != "" {
		// Estado antigo no USB que a migração para o armazenamento interno recusou.
		paths = append(paths, filepath.Join(r.data, "integracao", integrationState))
	}
	for _, path := range paths {
		device, err := loadPairedDevice(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || device.Token != "" {
			return true
		}
	}
	return false
}

func (r *reader) saveReadingNote(ctx context.Context, remove, send bool) error {
	form := &r.noteForm
	note := form.note
	note.Range.Account = ""
	note.Text = strings.TrimSpace(note.Text)
	if !remove && note.Text == "" {
		r.settingsNotice = r.pairingText("Escreva algo antes de salvar.", "Write something before saving.", "Escribe algo antes de guardar.")
		return r.show(ctx, false)
	}
	notes, err := loadReadingNotes(r.data, r.book)
	account, failed := r.readingNotePairing()
	if err == nil && failed {
		err = errDeviceStateChanged
	}
	if err == nil && send {
		note.Sync, err = r.currentAnnotationSync(note.Range.Start)
		if err == nil && (note.Sync.Account != form.syncAccount || note.Sync.Account != account) {
			err = errDeviceStateChanged
		}
		if err == nil {
			note.Account = note.Sync.Account
		}
	}
	if err == nil {
		targetAccount := account
		if targetAccount != form.syncAccount {
			targetAccount = ""
		}
		if remove {
			if note.Sync != nil && account != form.deleteAccount {
				targetAccount = ""
			} else if note.Sync == nil && note.Account != "" && account != note.Account {
				targetAccount = ""
			}
		}
		notes, note, err = changeReadingNoteForAccount(notes, r.book, note, remove, targetAccount)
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

func changeReadingNoteForAccount(notes []readingNote, b *book, note readingNote, remove bool, account string) ([]readingNote, readingNote, error) {
	note.Range.Account = ""
	index := slices.IndexFunc(notes, func(current readingNote) bool { return current.ID == note.ID })
	if index >= 0 {
		original := notes[index]
		owner := original.ownerAccount()
		if owner != "" && owner != account {
			if remove {
				return nil, readingNote{}, errors.New("nota de outra conta")
			}
			note.ID, note.Sync, note.Account = "", nil, account
		} else if !remove && note.Sync == nil && account != "" {
			note.Account = account
		}
	} else if !remove && note.Sync == nil && account != "" {
		note.Account = account
	}
	updated, err := changeReadingNote(notes, b, note, remove)
	return updated, note, err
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
