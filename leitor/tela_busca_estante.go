package main

import (
	"context"
	"image"
	"strings"
	"unicode/utf8"
)

var (
	shelfSearchInput  = image.Rect(margin, 218, right, 329)
	shelfSearchCancel = image.Rect(right-230, 85, right, 168)
	shelfSearchSubmit = image.Rect(right-308, 1100, right, 1207)
	shelfSearchErase  = image.Rect(right-255, 330, right, 428)
	shelfSearchSpace  = image.Rect(margin, 1100, right-336, 1207)
)

func shelfSearchKeys(visit func(string, image.Rectangle)) {
	for row, keys := range []string{"1234567890", "qwertyuiop", "asdfghjkl", "zxcvbnm"} {
		const cellWidth = 108
		start := (width - len(keys)*cellWidth) / 2
		y := 542 + row*133
		for index, key := range keys {
			x := start + index*cellWidth
			visit(string(key), image.Rect(x+3, y, x+cellWidth-3, y+110))
		}
	}
}

func (r *reader) shelfSearchCanvas() *image.Gray {
	canvas := blank()
	style := r.style
	label := func(pt, en, es string) string { return shelfText(r.labels, pt, en, es) }
	write(canvas, style.action, margin, 137, label("Buscar por título ou autor", "Search by title or author", "Buscar por título o autor"), ink)
	paintKey := func(text string, area image.Rectangle) {
		shade := lightButtons.paint(canvas, area, buttonReady)
		write(canvas, style.ui, (area.Min.X+area.Max.X-measure(style.ui, text))/2, (area.Min.Y+area.Max.Y)/2+13, text, shade)
	}
	paintKey(label("Cancelar", "Cancel", "Cancelar"), shelfSearchCancel)
	paintKey(label("Apagar", "Delete", "Borrar"), shelfSearchErase)
	paintKey(label("Espaço", "Space", "Espacio"), shelfSearchSpace)
	paintKey(label("Buscar", "Search", "Buscar"), shelfSearchSubmit)
	r.paintShelfSearchInput(canvas)
	shelfSearchKeys(paintKey)
	return canvas
}

func (r *reader) paintShelfSearchInput(canvas *image.Gray) {
	style := r.style
	rect(canvas, shelfSearchInput, ink)
	rect(canvas, shelfSearchInput.Inset(3), white)
	query := *r.shelfSearch
	for measure(style.action, query+"|") > shelfSearchInput.Dx()-56 {
		_, size := utf8.DecodeRuneInString(query)
		query = query[size:]
	}
	write(canvas, style.action, margin+26, 289, query+"|", ink)
}

func (r *reader) touchShelfSearch(ctx context.Context, point image.Point) error {
	query, s := r.shelfSearch, r.shelf
	switch {
	case point.In(shelfSearchCancel):
		r.shelfSearch = nil
	case point.In(shelfSearchSubmit):
		if s.query == "" {
			s.pageBeforeSearch = s.page
		}
		s.query = strings.Join(strings.Fields(*query), " ")
		s.page = 0
		if s.query == "" {
			s.page = min(s.pageBeforeSearch, max(0, s.pageCount()-1))
		}
		s.continueView, r.shelfSearch = false, nil
	case point.In(shelfSearchErase):
		_, size := utf8.DecodeLastRuneInString(*query)
		*query = (*query)[:len(*query)-size]
	default:
		key := ""
		if point.In(shelfSearchSpace) {
			key = " "
		}
		shelfSearchKeys(func(value string, area image.Rectangle) {
			if point.In(area) {
				key = value
			}
		})
		if key == "" || len(*query) >= 100 {
			return nil
		}
		*query += key
	}
	if r.shelfSearch != nil {
		if panel, ok := r.panel.(regionDisplay); ok {
			canvas := image.NewGray(shelfSearchInput)
			r.paintShelfSearchInput(canvas)
			return panel.showRegion(ctx, r.displayFrame(canvas), shelfSearchInput)
		}
	}
	r.notice = ""
	return r.showShelf(ctx, shelfReady, false)
}
