package main

import (
	"context"
	"fmt"
	"image"
	"image/draw"

	resize "golang.org/x/image/draw"
)

const (
	shelfCoverWidth      = 480
	shelfCoverHeight     = 720
	shelfGap             = 32
	shelfSlotWidth       = (right - margin - 2*shelfGap) / 3
	shelfSlotCoverWidth  = 250
	shelfCoverInset      = (shelfSlotWidth - shelfSlotCoverWidth) / 2
	shelfSlotCoverHeight = 355
)

type shelfFeedback uint8

const (
	shelfReady shelfFeedback = iota
	shelfOpening
	shelfPreviousPressed
	shelfNextPressed
	shelfExit
	shelfSettingsPressed
	shelfHomePressed
)

var (
	shelfRead         = image.Rect(width/2-315, 1280, width/2+315, 1384)
	shelfPanelCover   = image.Rect((width-shelfCoverWidth)/2, 208, (width+shelfCoverWidth)/2, 208+shelfCoverHeight)
	shelfSettings     = image.Rect(right-96, deviceHeaderCenterY-39, right, deviceHeaderCenterY+39)
	shelfSearchButton = shelfSettings.Sub(image.Pt(116, 0))
	shelfBrowse       = image.Rect(width/2-315, 1394, width/2+315, 1497)
	shelfHome         = image.Rect(margin, 187, margin+294, 269)
	shelfClear        = image.Rect(right-275, 181, right, 268)
)

func shelfSlot(index int) image.Rectangle {
	x := margin + (index%3)*(shelfSlotWidth+shelfGap)
	y := 278 + (index/3)*548
	return image.Rect(x, y, x+shelfSlotWidth, y+528)
}

func shelfSlotCover(area image.Rectangle) image.Rectangle {
	topLeft := area.Min.Add(image.Pt(shelfCoverInset, 18))
	return image.Rectangle{Min: topLeft, Max: topLeft.Add(image.Pt(shelfSlotCoverWidth, shelfSlotCoverHeight))}
}

func shelfText(labels words, pt, en, es string) string {
	switch labels.resumeTitle {
	case translations["pt"].resumeTitle:
		return pt
	case translations["es"].resumeTitle:
		return es
	default:
		return en
	}
}

func paintShelf(style *typography, labels words, shelf *shelf, notice string, manual bool, feedback shelfFeedback, openingIndex ...int) *image.Gray {
	canvas := blank()
	paintMark(canvas, style)
	title := labels.library
	active := shelf.activeBook()
	detail := shelf.continueView && active >= 0
	if detail {
		title = shelfText(labels, "Início", "Home", "Inicio")
	}
	headerRight := shelfSearchButton.Min.X - 26
	write(canvas, style.ui, headerRight-measure(style.ui, title), deviceHeaderLabelY, title, ink)
	settingsShade := plainAction(canvas, shelfSettings, feedback == shelfSettingsPressed)
	gearInset := image.Pt((shelfSettings.Dx()-settingsGearSize)/2, (shelfSettings.Dy()-settingsGearSize)/2)
	paintSettingsGear(canvas, shelfSettings.Min.Add(gearInset), settingsShade)
	center := image.Pt(shelfSearchButton.Min.X+42, deviceHeaderCenterY-6)
	for y := -19; y <= 19; y++ {
		for x := -19; x <= 19; x++ {
			if d := x*x + y*y; d >= 14*14 && d <= 19*19 {
				canvas.SetGray(center.X+x, center.Y+y, ink)
			}
		}
	}
	for i := 11; i < 28; i++ {
		rect(canvas, image.Rect(center.X+i, center.Y+i, center.X+i+6, center.Y+i+6), ink)
	}
	rect(canvas, image.Rect(margin, deviceHeaderRuleY, right, deviceHeaderRuleY+2), rule)
	if manual {
		paintFooter(canvas, style, exitFooterArea, labels.exit, feedback == shelfExit)
	}
	if detail {
		paintShelfPanel(canvas, style, labels, shelf.books[active], shelf.routeNames(shelf.books[active]), feedback == shelfOpening && len(openingIndex) > 0 && openingIndex[0] == active)
		text := shelfText(labels, "Ver biblioteca", "View library", "Ver biblioteca")
		write(canvas, style.action, (width-measure(style.action, text))/2, 1460, text, ink)
	} else {
		if active >= 0 {
			label := shelfText(labels, "Início", "Home", "Inicio")
			shade := lightButtons.paint(canvas, shelfHome, buttonPressState(feedback == shelfHomePressed))
			x := shelfHome.Min.X + (shelfHome.Dx()-measure(style.action, label)-43)/2
			arrow(canvas, x, shelfHome.Min.Y+(shelfHome.Dy()-21)/2, true, shade, 3)
			write(canvas, style.action, x+43, centeredBaseline(style.action, shelfHome), label, shade)
		}
		if shelf.query != "" {
			left := margin
			if active >= 0 {
				left = shelfHome.Max.X + 24
			}
			write(canvas, style.ui, left, 240, ellipsis(style.ui, shelf.query, shelfClear.Min.X-left-24), ink)
			text := shelfText(labels, "Limpar busca", "Clear search", "Borrar búsqueda")
			write(canvas, style.ui, shelfClear.Max.X-measure(style.ui, text), 240, text, ink)
		}
		if len(shelf.books) == 0 {
			write(canvas, style.detail, margin, 340, labels.emptyShelf, ink)
		} else if shelf.pageCount() == 0 {
			write(canvas, style.detail, margin, 340, shelfText(labels, "Nenhum livro encontrado", "No books found", "No se encontraron libros"), ink)
		}
		for slot, index := range shelf.visibleBooks() {
			opening := feedback == shelfOpening && len(openingIndex) > 0 && openingIndex[0] == index
			paintShelfSlot(canvas, style, labels, shelf.books[index], shelfSlot(slot), opening)
		}
		if shelf.pageCount() > 1 {
			paintShelfNavigation(canvas, style, labels, shelf, feedback)
		}
	}
	if notice != "" {
		left := margin
		if manual {
			left = exitFooterArea.Max.X + 24
		}
		paintSettingsText(canvas, style, notice, left, footerTop+55, right-left)
	}
	return canvas
}

func paintShelfPanel(canvas *image.Gray, style *typography, labels words, book shelfBook, route string, opening bool) {
	paintShelfCover(canvas, style, book.title, book.panelCover, shelfPanelCover)
	for i, line := range clippedLines(style.shelfHeading, book.title, right-margin) {
		write(canvas, style.shelfHeading, (width-measure(style.shelfHeading, line))/2, 1004+i*63, line, ink)
	}
	author := ellipsis(style.detail, book.author, right-margin)
	write(canvas, style.detail, (width-measure(style.detail, author))/2, 1142, author, muted)
	if route != "" {
		line := ellipsis(style.ui, fmt.Sprintf(labels.shelfRoute, route), right-margin)
		write(canvas, style.ui, (width-measure(style.ui, line))/2, 1194, line, muted)
	}
	position := fmt.Sprintf(labels.shelfPosition, book.savedPage+1, book.pages)
	progress := fmt.Sprintf("%s · %d%%", position, book.progress.percent())
	write(canvas, style.ui, (width-measure(style.ui, progress))/2, 1238, progress, ink)
	state, label := buttonReady, labels.resumeTitle
	if opening {
		state, label = buttonPressed, labels.shelfOpening
	}
	shade := lightButtons.paintPrimary(canvas, shelfRead, state)
	write(canvas, style.action, (width-measure(style.action, label))/2, 1348, label, shade)
}

func paintShelfSlot(canvas *image.Gray, style *typography, labels words, book shelfBook, area image.Rectangle, opening bool) {
	rect(canvas, area, rule)
	rect(canvas, area.Inset(2), white)
	paintShelfCover(canvas, style, book.title, book.slotCover, shelfSlotCover(area))
	x := area.Min.X + 17
	if opening {
		rect(canvas, image.Rect(area.Min.X, area.Max.Y-138, area.Max.X, area.Max.Y), ink)
		write(canvas, style.shelfTitle, x, area.Max.Y-62, labels.shelfOpening, white)
		return
	}
	for i, line := range clippedLines(style.shelfTitle, book.title, area.Dx()-34) {
		write(canvas, style.shelfTitle, x, area.Min.Y+415+i*43, line, ink)
	}
	write(canvas, style.ui, x, area.Min.Y+506, ellipsis(style.ui, book.author, area.Dx()-34), muted)
}

func paintShelfNavigation(canvas *image.Gray, style *typography, labels words, shelf *shelf, feedback shelfFeedback) {
	pages := shelf.pageCount()
	paintPageStatus(canvas, style, fmt.Sprintf(shelfText(labels, "Tela %d de %d", "Screen %d of %d", "Pantalla %d de %d"), shelf.page+1, pages), muted)
	paintNavigationButton(canvas, style, pageBack, labels.previousPage, true, shelf.page > 0, feedback == shelfPreviousPressed)
	paintNavigationButton(canvas, style, pageNext, labels.nextPage, false, shelf.page+1 < pages, feedback == shelfNextPressed)
}

func fitShelfCover(art *image.Gray, size image.Point) *image.Gray {
	if art == nil {
		return nil
	}
	source := art.Bounds().Size()
	if source.X*size.Y > source.Y*size.X {
		size.Y = max(1, size.X*source.Y/source.X)
	} else {
		size.X = max(1, size.Y*source.X/source.Y)
	}
	fitted := image.NewGray(image.Rectangle{Max: size})
	resize.CatmullRom.Scale(fitted, fitted.Bounds(), art, art.Bounds(), draw.Src, nil)
	return fitted
}

func paintShelfCover(canvas *image.Gray, style *typography, title string, art *image.Gray, bounds image.Rectangle) {
	center := (bounds.Min.X + bounds.Max.X) / 2
	fallbackWidth := min(bounds.Dx(), bounds.Dy()*2/3)
	fallbackHeight := fallbackWidth * 3 / 2
	frame := image.Rect(center-fallbackWidth/2, bounds.Max.Y-fallbackHeight, center-fallbackWidth/2+fallbackWidth, bounds.Max.Y)
	if art != nil {
		size := art.Bounds().Size()
		frame = image.Rect(center-size.X/2, bounds.Max.Y-size.Y, center-size.X/2+size.X, bounds.Max.Y)
	}
	rect(canvas, frame.Inset(-2), ink)
	if art != nil {
		draw.Draw(canvas, frame, art, art.Bounds().Min, draw.Src)
		return
	}
	rect(canvas, frame, white)
	rect(canvas, image.Rect(frame.Min.X+13, frame.Min.Y, frame.Min.X+17, frame.Max.Y), rule)
	rect(canvas, image.Rect(frame.Min.X+25, frame.Min.Y+48, frame.Max.X-15, frame.Min.Y+51), ink)
	if frame.Dx() < 225 {
		y := (frame.Min.Y + frame.Max.Y) / 2
		paintSettingsIcon(canvas, image.Rect(center-34, y-34, center+34, y+34), iconReading, ink)
		return
	}
	for i, line := range clippedLines(style.ui, title, frame.Dx()-40) {
		write(canvas, style.ui, frame.Min.X+25, frame.Min.Y+109+i*43, line, ink)
	}
}

func (r *reader) touchShelf(ctx context.Context, point image.Point) error {
	if r.shelfSearch != nil {
		return r.touchShelfSearch(ctx, point)
	}
	s := r.shelf
	switch {
	case point.In(shelfSettings):
		r.cancelBookOpen()
		if err := r.confirmButton(ctx, r.shelfCanvas(shelfSettingsPressed)); err != nil {
			return err
		}
		r.openSettings(ctx)
		return r.show(ctx, false)
	case point.In(shelfSearchButton):
		r.cancelBookOpen()
		query := s.query
		r.shelfSearch = &query
		return r.showShelf(ctx, shelfReady, false)
	}
	active := s.activeBook()
	if s.continueView && active >= 0 {
		switch {
		case point.In(shelfRead) || point.In(shelfPanelCover):
			return r.openShelfBook(ctx, active)
		case point.In(shelfBrowse):
			return r.navigateShelf(ctx, 1)
		}
		return nil
	}
	switch {
	case point.In(shelfHome) && active >= 0:
		r.cancelBookOpen()
		if err := r.confirmButton(ctx, r.shelfCanvas(shelfHomePressed)); err != nil {
			return err
		}
		s.continueView = true
	case point.In(shelfClear) && s.query != "":
		s.query = ""
		s.page = min(s.pageBeforeSearch, max(0, s.pageCount()-1))
	case point.In(pageBack):
		return r.navigateShelf(ctx, -1)
	case point.In(pageNext):
		return r.navigateShelf(ctx, 1)
	default:
		for slot, index := range s.visibleBooks() {
			if point.In(shelfSlot(slot)) {
				return r.openShelfBook(ctx, index)
			}
		}
		return nil
	}
	r.notice = ""
	return r.showShelf(ctx, shelfReady, false)
}
