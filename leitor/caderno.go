package main

import (
	"context"
	"fmt"
	"image"
	"sort"
	"strings"
)

type notebookEntry struct {
	at      anchor
	chapter int
	label   string
	text    string
}

func (r *reader) notebookLabel() string {
	return r.pairingText("Caderno", "Notebook", "Cuaderno")
}

func (r *reader) openNotebook(ctx context.Context) error {
	r.retryPairedAnnotationAdoption()
	r.loadNotebook(r.annotationViewerAccount())
	r.settings = settingsNotebook
	return r.show(ctx, true)
}

func (r *reader) loadNotebook(account string) {
	r.notebookAccount, r.notebook, r.notebookScreen = account, r.notebookEntries(account), 0
}

func (r *reader) notebookEntries(account string) []notebookEntry {
	chapters := make(map[string]int, len(r.book.chapters))
	for index, section := range r.book.chapters {
		chapters[section.href] = index
	}
	var items []notebookEntry
	appendEntry := func(mark readingHighlight, label, value string) {
		if !mark.validFor(r.book) {
			return
		}
		if value == "" {
			value = selectionText(r.book, mark)
		}
		items = append(items, notebookEntry{mark.Start, chapters[mark.Start.Chapter], label, strings.Join(strings.Fields(value), " ")})
	}
	for _, mark := range r.highlights {
		if !mark.visibleFor(account) {
			continue
		}
		appendEntry(mark, r.pairingText("Grifo", "Highlight", "Subrayado"), "")
	}
	for _, note := range r.notes {
		if !note.visibleFor(account) {
			continue
		}
		label := r.pairingText("Nota", "Note", "Nota")
		if note.Citation {
			label = r.pairingText("Citação", "Quote", "Cita")
		}
		appendEntry(note.Range, label, note.Text)
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.chapter != b.chapter {
			return a.chapter < b.chapter
		}
		if a.at.Paragraph != b.at.Paragraph {
			return a.at.Paragraph < b.at.Paragraph
		}
		return a.at.Byte < b.at.Byte
	})
	return items
}

func (r *reader) notebookScreens(items int) int {
	return max(1, (items+r.chaptersPerPage()-1)/r.chaptersPerPage())
}

func (r *reader) notebookCanvas(pressed image.Rectangle) *image.Gray {
	canvas, style := blank(), r.listTypography()
	paintSettingsHeader(canvas, style, r.notebookLabel())
	// A conta mudou com o Caderno aberto: a pintura já sai filtrada. Quem
	// troca a lista é o toque, que repinta a tela inteira mesmo quando esta
	// pintura atualizou só uma parte dela.
	items, screen := r.notebook, r.notebookScreen
	if account := r.annotationViewerAccount(); account != r.notebookAccount {
		items, screen = r.notebookEntries(account), 0
	}
	if len(items) == 0 {
		write(canvas, style.ui, margin, 296, r.pairingText("Seus grifos, notas e citações aparecem aqui.", "Your highlights, notes and quotes appear here.", "Aquí aparecen tus subrayados, notas y citas."), ink)
	}
	start := screen * r.chaptersPerPage()
	for i, item := range items[start:min(start+r.chaptersPerPage(), len(items))] {
		paintSettingsEntry(canvas, style, r.chapterListRow(i), item.label, item.text, iconReading, pressed)
	}
	footer(canvas, style, jumpLabel(r.labels), pressed == footerArea)
	if pages := r.notebookScreens(len(items)); pages > 1 {
		write(canvas, style.settingsDetail, 445, 1552, fmt.Sprintf("%d/%d", screen+1, pages), muted)
		if screen > 0 {
			centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, pressed == chaptersPrevious)
		}
		if screen+1 < pages {
			centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, pressed == chaptersNext)
		}
	}
	return canvas
}

func (r *reader) touchNotebook(ctx context.Context, point image.Point) error {
	switch {
	case point.In(footerArea):
		r.settings = settingsJump
		return r.show(ctx, true)
	}
	if account := r.annotationViewerAccount(); account != r.notebookAccount {
		// O toque mirou uma lista que não vale mais.
		r.loadNotebook(account)
		return r.show(ctx, true)
	}
	switch {
	case point.In(chaptersPrevious) && r.notebookScreen > 0:
		r.notebookScreen--
		return r.show(ctx, false)
	case point.In(chaptersNext) && r.notebookScreen+1 < r.notebookScreens(len(r.notebook)):
		r.notebookScreen++
		return r.show(ctx, false)
	}
	start := r.notebookScreen * r.chaptersPerPage()
	for i, item := range r.notebook[start:min(start+r.chaptersPerPage(), len(r.notebook))] {
		if point.In(r.chapterListRow(i)) {
			if page := findPageInChapter(r.pages, item.chapter, item.at); page >= 0 {
				return r.jumpToReadingAnchor(ctx, page, item.at)
			}
			break
		}
	}
	return nil
}
