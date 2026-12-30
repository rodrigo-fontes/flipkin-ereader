package main

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type readingReminder struct {
	text           string
	keys           keyboard
	prompt, failed bool
}

const reminderMaxLength = 160

var reminderDismiss = image.Rect(margin, 1378, width/2-12, 1492)
var reminderContinue = image.Rect(width/2+12, 1378, right, 1492)

func (r *reader) reminderLabel() string {
	return r.pairingText("Lembrete", "Reading reminder", "Recordatorio")
}

func (r *reader) reminderPath() string {
	return filepath.Join(r.data, r.book.key+".lembrete.json")
}

func (r *reader) loadReminder() (string, error) {
	if r.book == nil || r.data == "" {
		return "", nil
	}
	file, err := os.Open(r.reminderPath())
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	var value string
	err = json.NewDecoder(io.LimitReader(file, 2048)).Decode(&value)
	if len(value) > reminderMaxLength {
		return "", errors.New("lembrete excede o tamanho máximo")
	}
	return value, err
}

// Toda abertura do livro passa pelo aviso, inclusive pela busca e na retomada.
func (r *reader) promptReadingReminder() {
	if reminder, err := r.loadReminder(); err == nil && reminder != "" {
		r.readingReminder = readingReminder{text: reminder, prompt: true}
		r.settings = settingsReadingReminder
	}
}

// Só avisa quando a retomada vai direto à página, sem passar pela estante.
func (r *reader) promptResumedReminder() {
	if r.reading && !r.positionRecovery {
		r.promptReadingReminder()
	}
}

func (r *reader) openReminder(ctx context.Context) error {
	text, err := r.loadReminder()
	r.readingReminder = readingReminder{text: text, failed: err != nil}
	r.settings = settingsReadingReminder
	return r.show(ctx, false)
}

func (r *reader) reminderCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style, reminder := blank(), r.listTypography(), r.readingReminder
	text := r.pairingText
	paintSettingsHeader(canvas, style, r.reminderLabel())
	hint := text("Para a próxima vez que abrir este livro.", "For the next time you open this book.", "Para la próxima vez que abras este libro.")
	if reminder.failed {
		hint = text("Não foi possível carregar ou salvar. Tente de novo.", "Couldn't load or save. Try again.", "No se pudo cargar o guardar. Inténtalo de nuevo.")
	}
	write(canvas, style.ui, margin, 246, hint, ink)
	var area = image.Rect(margin, 292, right, 550)
	if reminder.prompt {
		area.Max.Y = 1030
	}
	rect(canvas, area, rule)
	rect(canvas, area.Inset(2), white)
	rows := wrap(style.settingsDetail, reminder.text, area.Dx()-56)
	if !reminder.prompt && len(rows) > 5 {
		rows = rows[len(rows)-5:]
	}
	for i, row := range rows {
		write(canvas, style.settingsDetail, area.Min.X+28, area.Min.Y+54+i*43, row.text, ink)
	}
	if reminder.prompt {
		centeredButton(canvas, style.ui, reminderDismiss, text("Dispensar lembrete", "Dismiss reminder", "Descartar recordatorio"), false)
		primaryButton(canvas, style.ui, reminderContinue, text("Continuar lendo", "Continue reading", "Seguir leyendo"), false)
	} else {
		reminder.keys.paint(canvas, style, text("Espaço", "Space", "Espacio"), pressed)
		save := text("Salvar no Reader", "Save on Reader", "Guardar en Reader")
		if strings.TrimSpace(reminder.text) == "" {
			save = text("Apagar lembrete", "Delete reminder", "Borrar recordatorio")
		}
		primaryButton(canvas, style.action, keyboardSubmit, save, pressed == keyboardSubmit)
		footer(canvas, style, r.labels.cancel, pressed == footerArea)
	}
	return canvas
}

func (r *reader) touchReminder(ctx context.Context, point image.Point) error {
	form := &r.readingReminder
	if form.prompt {
		if point.In(reminderDismiss) {
			if err := os.Remove(r.reminderPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
				form.failed = true
				return r.show(ctx, false)
			}
		} else if !point.In(reminderContinue) {
			return nil
		}
		r.settings = settingsClosed
		return r.show(ctx, false)
	}
	switch {
	case point.In(footerArea):
		r.settings = settingsJump
		return r.show(ctx, false)
	case point.In(keyboardSubmit):
		value := strings.TrimSpace(form.text)
		var err error
		switch {
		case value == "":
			err = os.Remove(r.reminderPath())
			if errors.Is(err, os.ErrNotExist) {
				err = nil
			}
		default:
			err = writeAtomic(r.data, r.reminderPath(), func(file *os.File) error {
				return json.NewEncoder(file).Encode(value)
			})
		}
		if err != nil {
			form.failed = true
			return r.show(ctx, false)
		}
		r.settings = settingsClosed
		return r.show(ctx, false)
	case form.keys.edit(point, &form.text, reminderMaxLength):
		return r.redrawArea(ctx, image.Rect(margin, 292, right, 1316))
	default:
		return nil
	}
}
