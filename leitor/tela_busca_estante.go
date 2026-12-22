package main

import (
	"context"
	"image"
	"strings"
	"unicode/utf8"
)

func (r *reader) shelfSearchCanvas() *image.Gray {
	canvas, style := blank(), r.style
	title := r.pairingText("Buscar", "Search", "Buscar")
	paintSettingsHeader(canvas, style, title)
	write(canvas, style.settingsDetail, margin, 320, r.pairingText("Título ou autor", "Title or author", "Título o autor"), muted)
	r.paintShelfSearchInput(canvas)
	write(canvas, style.settingsDetail, margin, 501, r.pairingText("A busca ignora acentos e maiúsculas.", "Search ignores accents and capitalization.", "La búsqueda ignora acentos y mayúsculas."), muted)
	r.searchKeyboard.paint(canvas, style, r.wifiJoinWords().space, image.Rectangle{})
	paintIconAction(canvas, style, keyboardSubmit, r.pairingText("Buscar por título ou autor", "Search by title or author", "Buscar por título o autor"), iconSearch, false)
	if len(r.shelf.books) > 0 {
		centeredButton(canvas, style.ui, libraryContentSubmit, r.pairingText("Buscar no texto dos livros", "Search inside books", "Buscar en el texto de los libros"), false)
	}
	destination := r.labels.library
	if r.shelf.continueView && r.shelf.activeBook() >= 0 {
		destination = r.labels.home
	}
	footer(canvas, style, destination, false)
	return canvas
}

func (r *reader) paintShelfSearchInput(canvas *image.Gray) {
	r.paintSearchInput(canvas, *r.shelfSearch)
}

func (r *reader) paintSearchInput(canvas *image.Gray, text string) {
	roundedAction(canvas, keyboardInput, 8, ink)
	roundedAction(canvas, keyboardInput.Inset(3), 5, white)
	paintShelfSearchIcon(canvas, image.Pt(112, 396))
	for measure(r.style.action, text) > right-192 {
		_, size := utf8.DecodeRuneInString(text)
		text = text[size:]
	}
	paintInputValue(canvas, r.style, text, 160)
}

func (r *reader) redrawSearchKeyboard(ctx context.Context) error {
	if panel, ok := r.panel.(regionDisplay); ok && r.refreshes < partialRefreshLimit {
		canvas := image.NewGray(keyboardArea)
		rect(canvas, keyboardArea, white)
		r.searchKeyboard.paint(canvas, r.style, r.wifiJoinWords().space, image.Rectangle{})
		return r.presentRegion(ctx, panel, canvas, keyboardArea)
	}
	return r.showShelf(ctx, shelfReady, false)
}

func (r *reader) touchShelfSearch(ctx context.Context, point image.Point) error {
	query, s := r.shelfSearch, r.shelf
	key, char := r.searchKeyboard.keyAt(point)
	switch {
	case point.In(footerArea):
		r.shelfSearch = nil
	case point.In(libraryContentSubmit) && len(s.books) > 0:
		if term := strings.Join(strings.Fields(*query), " "); term != "" {
			r.shelfSearch = nil
			return r.startLibraryContentSearch(ctx, term)
		}
		return nil
	case point.In(keyboardSubmit):
		if s.query == "" {
			s.pageBeforeSearch = s.page
		}
		s.query = strings.Join(strings.Fields(*query), " ")
		s.page = 0
		if s.query == "" {
			s.page = min(s.pageBeforeSearch, max(0, s.pageCount()-1))
		}
		s.continueView, r.shelfSearch = false, nil
	case key == keyErase:
		_, size := utf8.DecodeLastRuneInString(*query)
		*query = (*query)[:len(*query)-size]
	case key == keyShift:
		r.searchKeyboard.upper = !r.searchKeyboard.upper
		return r.redrawSearchKeyboard(ctx)
	case key == keySymbols:
		r.searchKeyboard.symbols = !r.searchKeyboard.symbols
		return r.redrawSearchKeyboard(ctx)
	default:
		if key == keySpace {
			char = ' '
		}
		if char == 0 || len(*query) >= 100 {
			return nil
		}
		*query += string(char)
	}
	if r.shelfSearch != nil {
		if panel, ok := r.panel.(regionDisplay); ok && r.refreshes < partialRefreshLimit {
			canvas := image.NewGray(keyboardInput)
			rect(canvas, keyboardInput, white)
			r.paintShelfSearchInput(canvas)
			return r.presentRegion(ctx, panel, canvas, keyboardInput)
		}
	}
	r.notice = ""
	return r.showShelf(ctx, shelfReady, false)
}
