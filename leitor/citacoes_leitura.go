package main

import (
	"context"
	"slices"
	"unicode/utf8"
)

func (r *reader) canSyncReadingCitation() bool {
	if !r.highlightDraft.existing || !r.canSyncReadingNote() {
		return false
	}
	text := selectionText(r.book, r.highlightDraft.value)
	return text != "" && utf8.RuneCountInString(text) <= highlightMaxChars
}

func (r *reader) hasReadingCitation() bool {
	return slices.ContainsFunc(r.notes, r.highlightDraft.value.isActiveCitation)
}

func (selected readingHighlight) isActiveCitation(note readingNote) bool {
	return note.Citation && !note.Deleted && note.Range == selected && note.Sync != nil
}

func (r *reader) saveReadingCitation(ctx context.Context) error {
	if !r.canSyncReadingCitation() || r.hasReadingCitation() {
		return nil
	}
	if err := r.storeReadingCitation(); err != nil {
		r.settingsNotice = r.pairingText("Não foi possível salvar a citação.", "Could not save the quote.", "No se pudo guardar la cita.")
		return r.show(ctx, false)
	}
	r.stageReadingAnnotations()
	r.settingsNotice = r.pairingText("Citação salva para sincronizar.", "Quote saved for sync.", "Cita guardada para sincronizar.")
	return r.show(ctx, false)
}

func (r *reader) storeReadingCitation() error {
	selected := r.highlightDraft.value
	destination, err := r.currentAnnotationSync(selected.Start)
	if err != nil {
		return err
	}
	notes, err := loadReadingNotes(r.data, r.book)
	if err != nil {
		return err
	}
	for _, note := range notes {
		if selected.isActiveCitation(note) {
			r.notes = notes
			return nil
		}
	}
	quote := readingNote{Range: selected, Text: selectionText(r.book, selected), Sync: destination, Citation: true}
	notes, err = changeReadingNote(notes, r.book, quote, false)
	if err != nil {
		return err
	}
	if err := storeReadingNotes(r.data, r.book, notes); err != nil {
		return err
	}
	r.notes = notes
	return nil
}

func (r *reader) removeReadingCitation(selected readingHighlight) error {
	if !slices.ContainsFunc(r.notes, selected.isActiveCitation) {
		return nil
	}
	notes, err := loadReadingNotes(r.data, r.book)
	if err != nil {
		return err
	}
	changed := false
	for _, note := range notes {
		if !selected.isActiveCitation(note) {
			continue
		}
		if !r.canChangeReadingNote(note) {
			return errDeviceStateChanged
		}
		notes, err = changeReadingNote(notes, r.book, note, true)
		if err != nil {
			return err
		}
		changed = true
	}
	if !changed {
		return nil
	}
	if err := storeReadingNotes(r.data, r.book, notes); err != nil {
		return err
	}
	r.notes = notes
	if r.integrationSync != nil {
		r.stageReadingAnnotations()
	}
	return nil
}
