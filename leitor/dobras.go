package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"maps"
	"os"
	"path/filepath"
	"slices"
)

const (
	foldFile   = "dobras.json"
	foldSize   = 58
	foldShadow = 5
)

var (
	foldArea      = image.Rect(width-foldSize-foldShadow, 0, width, foldSize+foldShadow)
	foldTouchArea = image.Rect(width-96, 0, width, 96)
)

func loadFolds(data string) map[string][]anchor {
	all := make(map[string][]anchor)
	file, err := os.Open(filepath.Join(data, foldFile))
	if err != nil {
		return all
	}
	defer file.Close()
	if json.NewDecoder(file).Decode(&all) != nil {
		return nil
	}
	return all
}

func (r *reader) hasCurrentFold() int {
	if r.book == nil {
		return -1
	}
	return slices.IndexFunc(r.folds[r.book.key], func(at anchor) bool {
		return findPage(r.pages, r.book.chapters, at) == r.current
	})
}

func (r *reader) paintFold(canvas *image.Gray) {
	left := width - foldSize
	if r.hasCurrentFold() < 0 {
		for y := range foldSize {
			x := left + y
			canvas.SetGray(x, y, rule)
		}
		return
	}

	// A ponta fica levantada sobre a página, com sombra mais forte junto ao papel.
	for offset := range foldShadow {
		shade := color.Gray{Y: uint8(200 + offset*11)}
		x := left - offset - 1
		y := foldSize + offset
		rect(canvas, image.Rect(x, 6+offset, x+1, y), shade)
		rect(canvas, image.Rect(x, y, width-5-offset, y+1), shade)
	}
	for y := range foldSize {
		crease := left + y
		// O verso fica entre a dobra diagonal e a ponta refletida para dentro.
		reverse := color.Gray{Y: uint8(250 - 38*y/(foldSize-1))}
		rect(canvas, image.Rect(left, y, crease, y+1), reverse)
		rect(canvas, image.Rect(crease+1, y, width, y+1), color.Gray{Y: 240})
		canvas.SetGray(crease, y, color.Gray{Y: 169})
	}
}

func (r *reader) toggleFold(ctx context.Context) error {
	if r.book == nil || len(r.pages) == 0 {
		return nil
	}
	folds := slices.Clone(r.folds[r.book.key])
	if index := r.hasCurrentFold(); index >= 0 {
		folds = slices.Delete(folds, index, index+1)
	} else {
		folds = append(folds, r.activeAnchor())
	}
	next := maps.Clone(r.folds)
	if next == nil {
		next = make(map[string][]anchor)
	}
	if len(folds) == 0 {
		delete(next, r.book.key)
	} else {
		next[r.book.key] = folds
	}
	err := writeAtomic(r.data, filepath.Join(r.data, foldFile), func(file *os.File) error {
		return json.NewEncoder(file).Encode(next)
	})
	if err != nil {
		r.notice = r.labels.saveFailed
		return r.show(ctx, false)
	}
	r.folds = next
	return r.redrawArea(ctx, foldArea)
}

type visibleFold struct {
	page int
	at   anchor
}

func (r *reader) visibleFolds() []visibleFold {
	var values []visibleFold
	for _, entry := range r.folds[r.book.key] {
		if page := findPage(r.pages, r.book.chapters, entry); page >= 0 {
			values = append(values, visibleFold{page, entry})
		}
	}
	return values
}

func (r *reader) foldsCanvas(pressed image.Rectangle) *image.Gray {
	canvas := blank()
	style := r.listTypography()
	paintSettingsHeader(canvas, style, r.pairingText("Dobras", "Bookmarks", "Marcadores"))
	items := r.visibleFolds()
	if len(items) == 0 {
		write(canvas, style.detail, margin, 344, r.pairingText("Nenhuma dobra neste livro.", "No bookmarks in this book.", "Este libro no tiene marcadores."), ink)
	}
	start := r.foldsScreen * r.chaptersPerPage()
	for i := start; i < min(start+r.chaptersPerPage(), len(items)); i++ {
		item := items[i]
		page := r.pages[item.page]
		title := r.book.chapters[page.chapter].title
		if title == "" {
			title = fmt.Sprintf(r.labels.chapter, page.chapter+1)
		}
		progress, _ := r.book.progressForAnchor(item.at)
		paintSettingsEntry(canvas, style, r.chapterListRow(i-start), title, fmt.Sprintf("%d%%", progress.percent()), iconCover, pressed)
	}
	footer(canvas, style, jumpLabel(r.labels), pressed == footerArea)
	if r.foldsScreen > 0 {
		centeredButton(canvas, style.ui, chaptersPrevious, r.labels.previousPage, false)
	}
	if start+r.chaptersPerPage() < len(items) {
		centeredButton(canvas, style.ui, chaptersNext, r.labels.nextPage, false)
	}
	return canvas
}

func (r *reader) touchFolds(ctx context.Context, point image.Point) error {
	items := r.visibleFolds()
	start := r.foldsScreen * r.chaptersPerPage()
	switch {
	case point.In(footerArea):
		r.settings = settingsJump
		return r.show(ctx, true)
	case point.In(chaptersPrevious) && r.foldsScreen > 0:
		r.foldsScreen--
		return r.show(ctx, false)
	case point.In(chaptersNext) && start+r.chaptersPerPage() < len(items):
		r.foldsScreen++
		return r.show(ctx, false)
	}
	for i := start; i < min(start+r.chaptersPerPage(), len(items)); i++ {
		if point.In(r.chapterListRow(i - start)) {
			item := items[i]
			r.readingAnchorPending = r.readingAnchorPending || r.activeAnchor() != item.at
			r.current, r.viewAnchor = item.page, item.at
			r.settings = settingsClosed
			return r.showAndSave(ctx, true)
		}
	}
	return nil
}
